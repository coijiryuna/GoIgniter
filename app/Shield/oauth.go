package shield

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/coreos/go-oidc/v3/oidc"
	"goigniter/system"
	"golang.org/x/crypto/bcrypt"
	"golang.org/x/oauth2"
)

type oauthState struct {
	State    string `json:"state"`
	Nonce    string `json:"nonce"`
	Verifier string `json:"verifier"`
}

func (service *Service) BeginOAuth(providerName string, writer http.ResponseWriter, request *http.Request) (string, error) {
	providerConfig, err := service.oauthProvider(providerName)
	if err != nil {
		return "", err
	}
	ctx := request.Context()
	provider, err := oidc.NewProvider(ctx, providerConfig.IssuerURL)
	if err != nil {
		return "", fmt.Errorf("discover OIDC provider: %w", err)
	}
	oauthConfig := oauth2.Config{
		ClientID:     providerConfig.ClientID,
		ClientSecret: providerConfig.ClientSecret,
		Endpoint:     provider.Endpoint(),
		RedirectURL:  providerConfig.RedirectURL,
		Scopes:       []string{oidc.ScopeOpenID, "email", "profile"},
	}
	state, err := generateRandomString(32)
	if err != nil {
		return "", err
	}
	nonce, err := generateRandomString(32)
	if err != nil {
		return "", err
	}
	verifier := oauth2.GenerateVerifier()
	stateData, err := json.Marshal(oauthState{State: state, Nonce: nonce, Verifier: verifier})
	if err != nil {
		return "", err
	}
	if err := system.DefaultServerSessions().Set(writer, request, oauthSessionKey(providerName), string(stateData)); err != nil {
		return "", err
	}
	return oauthConfig.AuthCodeURL(
		state,
		oauth2.S256ChallengeOption(verifier),
		oauth2.SetAuthURLParam("nonce", nonce),
	), nil
}

func (service *Service) OAuthCallback(providerName string, writer http.ResponseWriter, request *http.Request) (User, error) {
	providerConfig, err := service.oauthProvider(providerName)
	if err != nil {
		return User{}, err
	}
	sessions := system.DefaultServerSessions()
	stateValue, exists, err := sessions.Get(request, oauthSessionKey(providerName))
	if err != nil {
		return User{}, err
	}
	if !exists || stateValue == "" {
		return User{}, ErrInvalidToken
	}
	if err := sessions.Set(writer, request, oauthSessionKey(providerName), ""); err != nil {
		return User{}, err
	}
	var saved oauthState
	if err := json.Unmarshal([]byte(stateValue), &saved); err != nil ||
		!constantTimeEqual(saved.State, request.URL.Query().Get("state")) ||
		saved.State == "" || saved.Nonce == "" || saved.Verifier == "" {
		return User{}, ErrInvalidToken
	}
	if providerError := request.URL.Query().Get("error"); providerError != "" {
		return User{}, fmt.Errorf("OAuth provider returned an error")
	}

	ctx := request.Context()
	provider, err := oidc.NewProvider(ctx, providerConfig.IssuerURL)
	if err != nil {
		return User{}, fmt.Errorf("discover OIDC provider: %w", err)
	}
	oauthConfig := oauth2.Config{
		ClientID:     providerConfig.ClientID,
		ClientSecret: providerConfig.ClientSecret,
		Endpoint:     provider.Endpoint(),
		RedirectURL:  providerConfig.RedirectURL,
		Scopes:       []string{oidc.ScopeOpenID, "email", "profile"},
	}
	token, err := oauthConfig.Exchange(ctx, request.URL.Query().Get("code"), oauth2.VerifierOption(saved.Verifier))
	if err != nil {
		return User{}, fmt.Errorf("exchange OAuth authorization code: %w", err)
	}
	rawIDToken, ok := token.Extra("id_token").(string)
	if !ok || rawIDToken == "" {
		return User{}, errors.New("OIDC response is missing an ID token")
	}
	verifier := provider.Verifier(&oidc.Config{ClientID: providerConfig.ClientID})
	idToken, err := verifier.Verify(ctx, rawIDToken)
	if err != nil {
		return User{}, fmt.Errorf("verify OIDC ID token: %w", err)
	}
	if !constantTimeEqual(idToken.Nonce, saved.Nonce) {
		return User{}, ErrInvalidToken
	}
	var claims struct {
		Subject       string `json:"sub"`
		Email         string `json:"email"`
		EmailVerified bool   `json:"email_verified"`
		Name          string `json:"name"`
	}
	if err := idToken.Claims(&claims); err != nil {
		return User{}, fmt.Errorf("read OIDC identity claims: %w", err)
	}
	if claims.Subject == "" || !claims.EmailVerified {
		return User{}, errors.New("OIDC account must provide a verified email address")
	}
	return service.findOrCreateOAuthUser(providerName, claims.Subject, claims.Email, claims.Name)
}

func (service *Service) findOrCreateOAuthUser(providerName, subject, email, name string) (User, error) {
	providerName = strings.ToLower(strings.TrimSpace(providerName))
	subject = strings.TrimSpace(subject)
	if subject == "" || len(subject) > 320 {
		return User{}, errors.New("OIDC subject is invalid")
	}
	email, err := normalizeEmail(email)
	if err != nil {
		return User{}, err
	}
	db, err := service.database()
	if err != nil {
		return User{}, err
	}
	identityType := "oauth_" + providerName
	identityRows, err := db.Table("auth_identities").
		Where("type", identityType).
		Where("name", subject).
		Limit(1).
		Get()
	if err != nil {
		return User{}, err
	}
	if len(identityRows) != 0 {
		userID, err := rowInt64(identityRows[0]["user_id"])
		if err != nil {
			return User{}, err
		}
		return service.userByID(userID)
	}

	var user User
	passwordHash := ""
	err = db.Transaction(context.Background(), func(tx *system.Tx) error {
		users, err := tx.Table("users").Where("email", email).Limit(1).Get()
		if err != nil {
			return err
		}
		if len(users) != 0 {
			user, err = userFromRow(users[0])
			if err != nil {
				return err
			}
			passwordHash = rowString(users[0]["password"])
		} else {
			name = normalizeDisplayName(name, email)
			randomPassword, err := generateRandomString(48)
			if err != nil {
				return err
			}
			generatedHash, err := bcryptHashPassword(randomPassword)
			if err != nil {
				return err
			}
			userID, err := tx.Table("users").InsertGetID(map[string]any{
				"name":     name,
				"email":    email,
				"password": generatedHash,
			}, "id")
			if err != nil {
				return err
			}
			passwordHash = generatedHash
			user = User{ID: userID, Name: name, Email: email}
			if err := addUserToDefaultGroup(tx, userID); err != nil {
				return err
			}
		}
		emailIdentity, err := tx.Table("auth_identities").
			Where("type", emailPasswordIdentity).
			Where("name", email).
			Limit(1).
			Get()
		if err != nil {
			return err
		}
		if len(emailIdentity) == 0 {
			if err := insertEmailIdentity(tx.Table("auth_identities"), user.ID, email, passwordHash, true); err != nil {
				return err
			}
		} else if _, err := tx.Table("auth_identities").
			Where("type", emailPasswordIdentity).
			Where("name", email).
			UpdateWhere(map[string]any{"email_verified": true}); err != nil {
			return err
		}
		_, err = tx.Table("auth_identities").Insert(map[string]any{
			"type":           identityType,
			"name":           subject,
			"user_id":        user.ID,
			"email_verified": true,
		})
		if err == nil {
			user.EmailVerified = true
		}
		return err
	})
	return user, err
}

func normalizeDisplayName(name, fallback string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		name = fallback
	}
	runes := []rune(name)
	if len(runes) > 255 {
		name = string(runes[:255])
	}
	return name
}

func (service *Service) userByID(userID int64) (User, error) {
	db, err := service.database()
	if err != nil {
		return User{}, err
	}
	rows, err := db.Table("users").Where("id", userID).Limit(1).Get()
	if err != nil {
		return User{}, err
	}
	if len(rows) == 0 {
		return User{}, ErrInvalidToken
	}
	user, err := userFromRow(rows[0])
	if err != nil {
		return User{}, err
	}
	identities, err := db.Table("auth_identities").
		Where("user_id", userID).
		Where("type", emailPasswordIdentity).
		Where("name", user.Email).
		Limit(1).
		Get()
	if err != nil {
		return User{}, err
	}
	user.EmailVerified = len(identities) > 0 && rowBool(identities[0]["email_verified"])
	return user, nil
}

func (service *Service) GetUserByID(userID int64) (User, error) {
	return service.userByID(userID)
}

func (service *Service) oauthProvider(name string) (OAuthProviderConfig, error) {
	name = strings.ToLower(strings.TrimSpace(name))
	var provider OAuthProviderConfig
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "google":
		provider = service.Config.Google
	case "oidc":
		provider = service.Config.OIDC
	default:
		return OAuthProviderConfig{}, fmt.Errorf("unsupported OAuth provider %q", name)
	}
	if !provider.Enabled() || provider.IssuerURL == "" || provider.RedirectURL == "" {
		return OAuthProviderConfig{}, fmt.Errorf("OAuth provider %q is not configured", name)
	}
	return provider, nil
}

func oauthSessionKey(provider string) string {
	return "shield_oauth_" + strings.ToLower(provider)
}

func generateRandomString(size int) (string, error) {
	value := make([]byte, size)
	if _, err := rand.Read(value); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(value), nil
}

func bcryptHashPassword(password string) (string, error) {
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return "", err
	}
	return string(hash), nil
}
