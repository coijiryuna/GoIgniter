package config

import (
	"encoding/base64"
	"fmt"
	"net"
	"net/mail"
	"net/url"
	"strings"
	"time"

	"goigniter/app/Shield"
)

func loadShieldConfig(app AppConfig) (shield.Config, error) {
	verificationRequired, err := envBool("auth.email_verification_required", false)
	if err != nil {
		return shield.Config{}, err
	}
	verificationTTL, err := envDurationSeconds("auth.email_verification_ttl_seconds", 24*time.Hour)
	if err != nil {
		return shield.Config{}, err
	}
	resetTTL, err := envDurationSeconds("auth.password_reset_ttl_seconds", time.Hour)
	if err != nil {
		return shield.Config{}, err
	}
	accessTokenTTL, err := envDurationSeconds("auth.access_token_ttl_seconds", 30*24*time.Hour)
	if err != nil {
		return shield.Config{}, err
	}
	mfaEnabled, err := envBool("auth.mfa_enabled", false)
	if err != nil {
		return shield.Config{}, err
	}
	var encryptionKey []byte
	if encodedKey := strings.TrimSpace(envValue("auth.mfa_encryption_key", "")); encodedKey != "" {
		encryptionKey, err = base64.StdEncoding.DecodeString(encodedKey)
		if err != nil || len(encryptionKey) != 32 {
			return shield.Config{}, fmt.Errorf("configuration auth.mfa_encryption_key must be base64 encoding of exactly 32 bytes")
		}
	}
	if mfaEnabled && len(encryptionKey) != 32 {
		return shield.Config{}, fmt.Errorf("configuration auth.mfa_encryption_key is required when MFA is enabled")
	}

	smtpPort, err := envNonNegativeInt("auth.smtp_port", 587)
	if err != nil || smtpPort > 65535 {
		return shield.Config{}, fmt.Errorf("configuration auth.smtp_port must be between 1 and 65535")
	}
	if smtpPort == 0 {
		return shield.Config{}, fmt.Errorf("configuration auth.smtp_port must be between 1 and 65535")
	}
	smtp := shield.SMTPConfig{
		Host:     strings.TrimSpace(envValue("auth.smtp_host", "")),
		Port:     smtpPort,
		Username: envValue("auth.smtp_username", ""),
		Password: envValue("auth.smtp_password", ""),
		From:     strings.TrimSpace(envValue("auth.smtp_from", "")),
	}
	if (smtp.Username == "") != (smtp.Password == "") {
		return shield.Config{}, fmt.Errorf("configuration auth.smtp_username and auth.smtp_password must be set together")
	}
	if smtp.From != "" {
		if _, err := mail.ParseAddress(smtp.From); err != nil || strings.ContainsAny(smtp.From, "\r\n") {
			return shield.Config{}, fmt.Errorf("configuration auth.smtp_from must be a valid email address")
		}
	}

	baseURL := strings.TrimRight(app.BaseURL, "/")
	google, err := loadOAuthProvider("google", "https://accounts.google.com", baseURL+"/auth/oauth/google/callback")
	if err != nil {
		return shield.Config{}, err
	}
	oidc, err := loadOAuthProvider("oidc", "", baseURL+"/auth/oauth/oidc/callback")
	if err != nil {
		return shield.Config{}, err
	}

	return shield.Config{
		BaseURL:                   baseURL,
		EmailVerificationRequired: verificationRequired,
		EmailVerificationTTL:      verificationTTL,
		PasswordResetTTL:          resetTTL,
		AccessTokenTTL:            accessTokenTTL,
		MFAEnabled:                mfaEnabled,
		MFAEncryptionKey:          encryptionKey,
		SMTP:                      smtp,
		Google:                    google,
		OIDC:                      oidc,
	}, nil
}

func loadOAuthProvider(name, defaultIssuer, defaultRedirect string) (shield.OAuthProviderConfig, error) {
	prefix := "auth." + name + "_"
	provider := shield.OAuthProviderConfig{
		IssuerURL:    strings.TrimSpace(envValue(prefix+"issuer", defaultIssuer)),
		ClientID:     strings.TrimSpace(envValue(prefix+"client_id", "")),
		ClientSecret: envValue(prefix+"client_secret", ""),
		RedirectURL:  strings.TrimSpace(envValue(prefix+"redirect_url", defaultRedirect)),
	}
	if (provider.ClientID == "") != (provider.ClientSecret == "") {
		return shield.OAuthProviderConfig{}, fmt.Errorf("configuration %s client ID and secret must be set together", name)
	}
	if !provider.Enabled() {
		return provider, nil
	}
	issuer, err := url.ParseRequestURI(provider.IssuerURL)
	if err != nil || issuer.Scheme != "https" || issuer.Host == "" {
		return shield.OAuthProviderConfig{}, fmt.Errorf("configuration %s issuer must be an absolute HTTPS URL", name)
	}
	redirect, err := url.ParseRequestURI(provider.RedirectURL)
	if err != nil {
		return shield.OAuthProviderConfig{}, fmt.Errorf("configuration %s redirect URL is invalid", name)
	}
	localHTTP := redirect.Scheme == "http" &&
		(redirect.Hostname() == "localhost" ||
			(net.ParseIP(redirect.Hostname()) != nil && net.ParseIP(redirect.Hostname()).IsLoopback()))
	if redirect.Host == "" || (redirect.Scheme != "https" && !localHTTP) {
		return shield.OAuthProviderConfig{}, fmt.Errorf("configuration %s redirect URL must use HTTPS (HTTP is allowed for localhost)", name)
	}
	return provider, nil
}
