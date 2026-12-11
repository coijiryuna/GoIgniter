package shield

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/mail"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"goigniter/system"
	"golang.org/x/crypto/bcrypt"
)

var (
	ErrInvalidCredentials = errors.New("invalid email or password")
	ErrInvalidToken       = errors.New("invalid or expired authentication token")
	ErrEmailUnavailable   = errors.New("email delivery is not configured")
	ErrMFARequired        = errors.New("multi-factor authentication is required")
)

const (
	emailPasswordIdentity = "email_password"
	emailVerifyPurpose    = "email_verify"
	passwordResetPurpose  = "password_reset"
)

var permissionNamePattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:-]{0,127}$`)

type Service struct {
	DB     *system.DB
	Config Config
	Mailer Mailer
	ctx    context.Context
}

type User struct {
	ID            int64
	Name          string
	Email         string
	EmailVerified bool
}

type AccessToken struct {
	Value     string
	ExpiresAt time.Time
}

type Group struct {
	Name        string
	Description string
}

type Permission struct {
	Name        string
	Description string
}

func NewService(config Config, db *system.DB) *Service {
	return &Service{Config: config, DB: db}
}

// WithContext returns a request-scoped service handle without mutating shared configuration.
func (service *Service) WithContext(ctx context.Context) *Service {
	if service == nil {
		return nil
	}
	scoped := *service
	scoped.ctx = ctx
	return &scoped
}

func (service *Service) database() (*system.DB, error) {
	if service.DB != nil {
		return service.DB.WithContext(service.ctx), nil
	}
	return system.DefaultDBContext(service.ctx)
}

func (service *Service) Register(name, email, password string) (User, string, error) {
	name = strings.TrimSpace(name)
	email, err := normalizeEmail(email)
	if err != nil {
		return User{}, "", err
	}
	if name == "" || len(name) > 255 {
		return User{}, "", errors.New("name must be between 1 and 255 characters")
	}
	if len(password) < 12 || len(password) > 72 {
		return User{}, "", errors.New("password must be between 12 and 72 bytes")
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return User{}, "", err
	}
	token, tokenHash, err := generateOpaqueToken()
	if err != nil {
		return User{}, "", err
	}

	db, err := service.database()
	if err != nil {
		return User{}, "", err
	}
	var user User
	err = db.Transaction(context.Background(), func(tx *system.Tx) error {
		userID, err := tx.Table("users").InsertGetID(map[string]any{
			"name":     name,
			"email":    email,
			"password": string(hash),
		}, "id")
		if err != nil {
			return err
		}
		user = User{ID: userID, Name: name, Email: email}
		if err := insertEmailIdentity(tx.Table("auth_identities"), userID, email, string(hash), false); err != nil {
			return err
		}
		if err := addUserToDefaultGroup(tx, userID); err != nil {
			return err
		}
		_, err = tx.Table("auth_tokens").Insert(map[string]any{
			"token_hash": tokenHash,
			"user_id":    userID,
			"purpose":    emailVerifyPurpose,
			"expires_at": time.Now().Add(service.emailVerificationTTL()),
		})
		return err
	})
	if err != nil {
		return User{}, "", err
	}
	return user, token, nil
}

func (service *Service) AuthenticatePassword(email, password string) (User, bool, error) {
	email, err := normalizeEmail(email)
	if err != nil || password == "" || len(password) > 72 {
		return User{}, false, ErrInvalidCredentials
	}
	db, err := service.database()
	if err != nil {
		return User{}, false, err
	}
	rows, err := db.Table("users").Where("email", email).Limit(1).Get()
	if err != nil {
		return User{}, false, err
	}
	if len(rows) == 0 {
		return User{}, false, ErrInvalidCredentials
	}
	user, err := userFromRow(rows[0])
	if err != nil {
		return User{}, false, err
	}
	identityRows, err := db.Table("auth_identities").
		Where("type", emailPasswordIdentity).
		Where("name", email).
		Limit(1).
		Get()
	if err != nil {
		return User{}, false, err
	}
	hash, verified := rowString(rows[0]["password"]), false
	if len(identityRows) != 0 {
		hash = rowString(identityRows[0]["secret"])
		verified = rowBool(identityRows[0]["email_verified"])
	}
	if bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) != nil {
		return User{}, false, ErrInvalidCredentials
	}
	if len(identityRows) == 0 {
		if err := insertEmailIdentity(db.Table("auth_identities"), user.ID, email, hash, false); err != nil {
			return User{}, false, err
		}
	}
	user.EmailVerified = verified
	mfaEnabled, err := service.mfaEnabled(user.ID)
	if err != nil {
		return User{}, false, err
	}
	return user, mfaEnabled, nil
}

func (service *Service) mfaEnabled(userID int64) (bool, error) {
	db, err := service.database()
	if err != nil {
		return false, err
	}
	rows, err := db.Table("auth_user_mfa").Where("user_id", userID).Where("enabled", true).Limit(1).Get()
	return len(rows) > 0, err
}

func (service *Service) IsMFAEnabled(userID int64) (bool, error) {
	return service.mfaEnabled(userID)
}

func (service *Service) IssueEmailVerification(email string) (User, string, error) {
	return service.issueEmailToken(email, emailVerifyPurpose, service.emailVerificationTTL())
}

func (service *Service) IssuePasswordReset(email string) (User, string, error) {
	return service.issueEmailToken(email, passwordResetPurpose, service.passwordResetTTL())
}

func (service *Service) issueEmailToken(email, purpose string, ttl time.Duration) (User, string, error) {
	email, err := normalizeEmail(email)
	if err != nil {
		return User{}, "", err
	}
	db, err := service.database()
	if err != nil {
		return User{}, "", err
	}
	rows, err := db.Table("users").Where("email", email).Limit(1).Get()
	if err != nil {
		return User{}, "", err
	}
	if len(rows) == 0 {
		return User{}, "", ErrInvalidCredentials
	}
	user, err := userFromRow(rows[0])
	if err != nil {
		return User{}, "", err
	}
	if purpose == emailVerifyPurpose {
		identities, err := db.Table("auth_identities").
			Where("type", emailPasswordIdentity).Where("name", email).Limit(1).Get()
		if err != nil {
			return User{}, "", err
		}
		if len(identities) == 0 {
			if err := insertEmailIdentity(db.Table("auth_identities"), user.ID, email, rowString(rows[0]["password"]), false); err != nil {
				return User{}, "", err
			}
		} else {
			user.EmailVerified = rowBool(identities[0]["email_verified"])
			if user.EmailVerified {
				return user, "", nil
			}
		}
	}
	token, tokenHash, err := generateOpaqueToken()
	if err != nil {
		return User{}, "", err
	}
	if _, err := db.Table("auth_tokens").Insert(map[string]any{
		"token_hash": tokenHash,
		"user_id":    user.ID,
		"purpose":    purpose,
		"expires_at": time.Now().Add(ttl),
	}); err != nil {
		return User{}, "", err
	}
	return user, token, nil
}

func (service *Service) VerifyEmail(token string) error {
	db, err := service.database()
	if err != nil {
		return err
	}
	return db.Transaction(context.Background(), func(tx *system.Tx) error {
		userID, err := consumeTokenTx(tx, token, emailVerifyPurpose)
		if err != nil {
			return err
		}
		userRows, err := tx.Table("users").Where("id", userID).Limit(1).Get()
		if err != nil {
			return err
		}
		if len(userRows) == 0 {
			return ErrInvalidToken
		}
		email := rowString(userRows[0]["email"])
		rows, err := tx.Table("auth_identities").
			Where("type", emailPasswordIdentity).
			Where("name", email).
			Limit(1).
			Get()
		if err != nil {
			return err
		}
		if len(rows) == 0 {
			return ErrInvalidToken
		}
		_, err = tx.Table("auth_identities").
			Where("type", emailPasswordIdentity).
			Where("name", email).
			UpdateWhere(map[string]any{"email_verified": true})
		return err
	})
}

func (service *Service) ResetPassword(token, password string) error {
	if len(password) < 12 || len(password) > 72 {
		return errors.New("password must be between 12 and 72 bytes")
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	db, err := service.database()
	if err != nil {
		return err
	}
	return db.Transaction(context.Background(), func(tx *system.Tx) error {
		userID, err := consumeTokenTx(tx, token, passwordResetPurpose)
		if err != nil {
			return err
		}
		if _, err := tx.Table("users").Update(userID, "id", map[string]any{
			"password":   string(hash),
			"updated_at": time.Now(),
		}); err != nil {
			return err
		}
		rows, err := tx.Table("users").Where("id", userID).Limit(1).Get()
		if err != nil {
			return err
		}
		if len(rows) == 0 {
			return ErrInvalidToken
		}
		email := rowString(rows[0]["email"])
		identityRows, err := tx.Table("auth_identities").
			Where("type", emailPasswordIdentity).
			Where("name", email).
			Limit(1).
			Get()
		if err != nil {
			return err
		}
		if len(identityRows) == 0 {
			if err := insertEmailIdentity(tx.Table("auth_identities"), userID, email, string(hash), false); err != nil {
				return err
			}
		} else if _, err := tx.Table("auth_identities").
			Where("type", emailPasswordIdentity).
			Where("name", email).
			UpdateWhere(map[string]any{"secret": string(hash)}); err != nil {
			return err
		}
		_, err = tx.Table("auth_access_tokens").
			Where("user_id", userID).
			WhereNull("revoked_at").
			UpdateWhere(map[string]any{"revoked_at": time.Now()})
		return err
	})
}

func consumeTokenTx(tx *system.Tx, token, purpose string) (int64, error) {
	if len(token) < 32 || len(token) > 128 {
		return 0, ErrInvalidToken
	}
	tokenHash := hashToken(token)
	rows, err := tx.Table("auth_tokens").
		Where("token_hash", tokenHash).
		Where("purpose", purpose).
		WhereNull("used_at").
		Limit(1).
		Get()
	if err != nil {
		return 0, err
	}
	if len(rows) == 0 {
		return 0, ErrInvalidToken
	}
	expiresAt, ok := rowTime(rows[0]["expires_at"])
	if !ok || !expiresAt.After(time.Now()) {
		return 0, ErrInvalidToken
	}
	userID, err := rowInt64(rows[0]["user_id"])
	if err != nil {
		return 0, err
	}
	affected, err := tx.Table("auth_tokens").
		Where("token_hash", tokenHash).
		Where("purpose", purpose).
		WhereNull("used_at").
		UpdateWhere(map[string]any{"used_at": time.Now()})
	if err != nil {
		return 0, err
	}
	if affected != 1 {
		return 0, ErrInvalidToken
	}
	return userID, nil
}

func (service *Service) CreateAccessToken(userID int64, name string, scopes []string) (AccessToken, error) {
	name = strings.TrimSpace(name)
	if userID < 1 || name == "" || len(name) > 100 {
		return AccessToken{}, errors.New("access token user and name are required")
	}
	normalizedScopes := make([]string, 0, len(scopes))
	seen := make(map[string]struct{}, len(scopes))
	for _, scope := range scopes {
		scope = strings.TrimSpace(scope)
		if !permissionNamePattern.MatchString(scope) {
			return AccessToken{}, fmt.Errorf("invalid access token scope %q", scope)
		}
		if _, exists := seen[scope]; exists {
			continue
		}
		seen[scope] = struct{}{}
		normalizedScopes = append(normalizedScopes, scope)
	}
	if len(normalizedScopes) == 0 {
		return AccessToken{}, errors.New("at least one access token scope is required")
	}
	token, tokenHash, err := generateOpaqueToken()
	if err != nil {
		return AccessToken{}, err
	}
	expiresAt := time.Now().Add(service.accessTokenTTL())
	encodedScopes, err := json.Marshal(normalizedScopes)
	if err != nil {
		return AccessToken{}, err
	}
	db, err := service.database()
	if err != nil {
		return AccessToken{}, err
	}
	if _, err := db.Table("auth_access_tokens").Insert(map[string]any{
		"token_hash": tokenHash,
		"user_id":    userID,
		"name":       name,
		"scopes":     string(encodedScopes),
		"expires_at": expiresAt,
	}); err != nil {
		return AccessToken{}, err
	}
	return AccessToken{Value: token, ExpiresAt: expiresAt}, nil
}

func (service *Service) AuthenticateAccessToken(token string) (User, []string, error) {
	if len(token) < 32 || len(token) > 128 {
		return User{}, nil, ErrInvalidToken
	}
	db, err := service.database()
	if err != nil {
		return User{}, nil, err
	}
	tokenHash := hashToken(token)
	rows, err := db.Table("auth_access_tokens").
		Where("token_hash", tokenHash).
		WhereNull("revoked_at").
		Limit(1).
		Get()
	if err != nil {
		return User{}, nil, err
	}
	if len(rows) == 0 {
		return User{}, nil, ErrInvalidToken
	}
	expiresAt, ok := rowTime(rows[0]["expires_at"])
	if !ok || !expiresAt.After(time.Now()) {
		return User{}, nil, ErrInvalidToken
	}
	userID, err := rowInt64(rows[0]["user_id"])
	if err != nil {
		return User{}, nil, err
	}
	users, err := db.Table("users").Where("id", userID).Limit(1).Get()
	if err != nil {
		return User{}, nil, err
	}
	if len(users) == 0 {
		return User{}, nil, ErrInvalidToken
	}
	user, err := userFromRow(users[0])
	if err != nil {
		return User{}, nil, err
	}
	scopes := make([]string, 0)
	if err := json.Unmarshal([]byte(rowString(rows[0]["scopes"])), &scopes); err != nil {
		return User{}, nil, fmt.Errorf("decode access token scopes: %w", err)
	}
	if _, err := db.Table("auth_access_tokens").
		Where("token_hash", tokenHash).
		WhereNull("revoked_at").
		UpdateWhere(map[string]any{"last_used_at": time.Now()}); err != nil {
		return User{}, nil, err
	}
	return user, scopes, nil
}

func (service *Service) RevokeAccessToken(userID int64, token string) error {
	db, err := service.database()
	if err != nil {
		return err
	}
	affected, err := db.Table("auth_access_tokens").
		Where("token_hash", hashToken(token)).
		Where("user_id", userID).
		WhereNull("revoked_at").
		UpdateWhere(map[string]any{"revoked_at": time.Now()})
	if err != nil {
		return err
	}
	if affected == 0 {
		return ErrInvalidToken
	}
	return nil
}

func (service *Service) AddUserToGroup(userID int64, groupName string) error {
	db, err := service.database()
	if err != nil {
		return err
	}
	groupRows, err := db.Table("groups").Where("name", strings.TrimSpace(groupName)).Limit(1).Get()
	if err != nil {
		return err
	}
	if len(groupRows) == 0 {
		return fmt.Errorf("group %q does not exist", groupName)
	}
	groupID, err := rowInt64(groupRows[0]["id"])
	if err != nil {
		return err
	}
	existing, err := db.Table("user_groups").
		Where("user_id", userID).
		Where("group_id", groupID).
		Limit(1).
		Get()
	if err != nil || len(existing) != 0 {
		return err
	}
	_, err = db.Table("user_groups").Insert(map[string]any{"user_id": userID, "group_id": groupID})
	return err
}

func (service *Service) RemoveUserFromGroup(userID int64, groupName string) error {
	db, err := service.database()
	if err != nil {
		return err
	}
	groups, err := db.Table("groups").Where("name", strings.TrimSpace(groupName)).Limit(1).Get()
	if err != nil {
		return err
	}
	if len(groups) == 0 {
		return fmt.Errorf("group %q does not exist", groupName)
	}
	groupID, err := rowInt64(groups[0]["id"])
	if err != nil {
		return err
	}
	_, err = db.Table("user_groups").
		Where("user_id", userID).
		Where("group_id", groupID).
		DeleteWhere()
	return err
}

func (service *Service) CreateGroup(name, description string) error {
	name = strings.TrimSpace(name)
	if !permissionNamePattern.MatchString(name) || len(description) > 255 {
		return errors.New("invalid group name or description")
	}
	db, err := service.database()
	if err != nil {
		return err
	}
	_, err = db.Table("groups").Insert(map[string]any{"name": name, "description": description})
	return err
}

func (service *Service) CreatePermission(name, description string) error {
	name = strings.TrimSpace(name)
	if !permissionNamePattern.MatchString(name) || len(description) > 255 {
		return errors.New("invalid permission name or description")
	}
	db, err := service.database()
	if err != nil {
		return err
	}
	_, err = db.Table("permissions").Insert(map[string]any{"name": name, "description": description})
	return err
}

func (service *Service) ListGroups() ([]Group, error) {
	db, err := service.database()
	if err != nil {
		return nil, err
	}
	rows, err := db.Table("groups").Select("name", "description").OrderBy("name").Get()
	if err != nil {
		return nil, err
	}
	groups := make([]Group, 0, len(rows))
	for _, row := range rows {
		groups = append(groups, Group{Name: rowString(row["name"]), Description: rowString(row["description"])})
	}
	return groups, nil
}

func (service *Service) ListPermissions() ([]Permission, error) {
	db, err := service.database()
	if err != nil {
		return nil, err
	}
	rows, err := db.Table("permissions").Select("name", "description").OrderBy("name").Get()
	if err != nil {
		return nil, err
	}
	permissions := make([]Permission, 0, len(rows))
	for _, row := range rows {
		permissions = append(permissions, Permission{Name: rowString(row["name"]), Description: rowString(row["description"])})
	}
	return permissions, nil
}

func (service *Service) UserGroups(userID int64) ([]string, error) {
	if userID < 1 {
		return nil, errors.New("user ID must be positive")
	}
	db, err := service.database()
	if err != nil {
		return nil, err
	}
	rows, err := db.Table("user_groups").
		Join("groups", "user_groups.group_id", "=", "groups.id").
		Select("groups.name").
		Where("user_groups.user_id", userID).
		OrderBy("groups.name").
		Get()
	if err != nil {
		return nil, err
	}
	groups := make([]string, 0, len(rows))
	for _, row := range rows {
		groups = append(groups, rowString(row["name"]))
	}
	return groups, nil
}

func (service *Service) UserPermissions(userID int64) ([]string, error) {
	if userID < 1 {
		return nil, errors.New("user ID must be positive")
	}
	db, err := service.database()
	if err != nil {
		return nil, err
	}
	direct, err := db.Table("user_permissions").
		Join("permissions", "user_permissions.permission_id", "=", "permissions.id").
		Select("permissions.name").
		Where("user_permissions.user_id", userID).
		Get()
	if err != nil {
		return nil, err
	}
	inherited, err := db.Table("user_groups").
		Join("group_permissions", "user_groups.group_id", "=", "group_permissions.group_id").
		Join("permissions", "group_permissions.permission_id", "=", "permissions.id").
		Select("permissions.name").
		Where("user_groups.user_id", userID).
		Get()
	if err != nil {
		return nil, err
	}
	names := make(map[string]struct{}, len(direct)+len(inherited))
	for _, rows := range [][]map[string]any{direct, inherited} {
		for _, row := range rows {
			names[rowString(row["name"])] = struct{}{}
		}
	}
	permissions := make([]string, 0, len(names))
	for name := range names {
		permissions = append(permissions, name)
	}
	sort.Strings(permissions)
	return permissions, nil
}

func (service *Service) GrantPermissionToUser(userID int64, permission string) error {
	db, err := service.database()
	if err != nil {
		return err
	}
	permissionID, err := findPermissionID(db, permission)
	if err != nil {
		return err
	}
	existing, err := db.Table("user_permissions").
		Where("user_id", userID).
		Where("permission_id", permissionID).
		Limit(1).
		Get()
	if err != nil || len(existing) != 0 {
		return err
	}
	_, err = db.Table("user_permissions").Insert(map[string]any{"user_id": userID, "permission_id": permissionID})
	return err
}

func (service *Service) RevokePermissionFromUser(userID int64, permission string) error {
	db, err := service.database()
	if err != nil {
		return err
	}
	permissionID, err := findPermissionID(db, permission)
	if err != nil {
		return err
	}
	_, err = db.Table("user_permissions").
		Where("user_id", userID).
		Where("permission_id", permissionID).
		DeleteWhere()
	return err
}

func (service *Service) GrantPermissionToGroup(groupName, permission string) error {
	db, err := service.database()
	if err != nil {
		return err
	}
	groupRows, err := db.Table("groups").Where("name", strings.TrimSpace(groupName)).Limit(1).Get()
	if err != nil {
		return err
	}
	if len(groupRows) == 0 {
		return fmt.Errorf("group %q does not exist", groupName)
	}
	groupID, err := rowInt64(groupRows[0]["id"])
	if err != nil {
		return err
	}
	permissionID, err := findPermissionID(db, permission)
	if err != nil {
		return err
	}
	existing, err := db.Table("group_permissions").
		Where("group_id", groupID).
		Where("permission_id", permissionID).
		Limit(1).
		Get()
	if err != nil || len(existing) != 0 {
		return err
	}
	_, err = db.Table("group_permissions").Insert(map[string]any{"group_id": groupID, "permission_id": permissionID})
	return err
}

func (service *Service) RevokePermissionFromGroup(groupName, permission string) error {
	db, err := service.database()
	if err != nil {
		return err
	}
	groups, err := db.Table("groups").Where("name", strings.TrimSpace(groupName)).Limit(1).Get()
	if err != nil {
		return err
	}
	if len(groups) == 0 {
		return fmt.Errorf("group %q does not exist", groupName)
	}
	groupID, err := rowInt64(groups[0]["id"])
	if err != nil {
		return err
	}
	permissionID, err := findPermissionID(db, permission)
	if err != nil {
		return err
	}
	_, err = db.Table("group_permissions").
		Where("group_id", groupID).
		Where("permission_id", permissionID).
		DeleteWhere()
	return err
}

func (service *Service) HasPermission(userID int64, permission string) (bool, error) {
	if !permissionNamePattern.MatchString(permission) {
		return false, fmt.Errorf("invalid permission name %q", permission)
	}
	db, err := service.database()
	if err != nil {
		return false, err
	}
	direct, err := db.Table("user_permissions").
		Join("permissions", "user_permissions.permission_id", "=", "permissions.id").
		Where("user_permissions.user_id", userID).
		Where("permissions.name", permission).
		Limit(1).
		Get()
	if err != nil || len(direct) != 0 {
		return len(direct) != 0, err
	}
	groupRows, err := db.Table("user_groups").
		Join("group_permissions", "user_groups.group_id", "=", "group_permissions.group_id").
		Join("permissions", "group_permissions.permission_id", "=", "permissions.id").
		Where("user_groups.user_id", userID).
		Where("permissions.name", permission).
		Limit(1).
		Get()
	return len(groupRows) != 0, err
}

func (service *Service) HasGroup(userID int64, groupName string) (bool, error) {
	groupName = strings.TrimSpace(groupName)
	if userID < 1 || groupName == "" {
		return false, errors.New("user ID and group name are required")
	}
	db, err := service.database()
	if err != nil {
		return false, err
	}
	rows, err := db.Table("user_groups").
		Join("groups", "user_groups.group_id", "=", "groups.id").
		Where("user_groups.user_id", userID).
		Where("groups.name", groupName).
		Limit(1).
		Get()
	return len(rows) != 0, err
}

func addUserToDefaultGroup(tx *system.Tx, userID int64) error {
	groups, err := tx.Table("groups").Where("name", "user").Limit(1).Get()
	if err != nil {
		return err
	}
	if len(groups) == 0 {
		return errors.New("default user group is missing; run migrations before registration")
	}
	groupID, err := rowInt64(groups[0]["id"])
	if err != nil {
		return err
	}
	_, err = tx.Table("user_groups").Insert(map[string]any{"user_id": userID, "group_id": groupID})
	return err
}

func insertEmailIdentity(query *system.QueryBuilder, userID int64, email, hash string, verified bool) error {
	_, err := query.Insert(map[string]any{
		"type":           emailPasswordIdentity,
		"name":           email,
		"user_id":        userID,
		"secret":         hash,
		"email_verified": verified,
	})
	return err
}

func findPermissionID(db *system.DB, permission string) (int64, error) {
	if !permissionNamePattern.MatchString(permission) {
		return 0, fmt.Errorf("invalid permission name %q", permission)
	}
	rows, err := db.Table("permissions").Where("name", permission).Limit(1).Get()
	if err != nil {
		return 0, err
	}
	if len(rows) == 0 {
		return 0, fmt.Errorf("permission %q does not exist", permission)
	}
	return rowInt64(rows[0]["id"])
}

func userFromRow(row map[string]any) (User, error) {
	id, err := rowInt64(row["id"])
	if err != nil {
		return User{}, err
	}
	return User{
		ID:    id,
		Name:  rowString(row["name"]),
		Email: rowString(row["email"]),
	}, nil
}

func normalizeEmail(email string) (string, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	address, err := mail.ParseAddress(email)
	if err != nil || address.Address != email || strings.ContainsAny(email, "\r\n") || len(email) > 255 {
		return "", errors.New("a valid email address is required")
	}
	return email, nil
}

func generateOpaqueToken() (string, string, error) {
	secret := make([]byte, 32)
	if _, err := rand.Read(secret); err != nil {
		return "", "", err
	}
	token := base64.RawURLEncoding.EncodeToString(secret)
	return token, hashToken(token), nil
}

func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func (service *Service) emailVerificationTTL() time.Duration {
	if service.Config.EmailVerificationTTL > 0 {
		return service.Config.EmailVerificationTTL
	}
	return 24 * time.Hour
}

func (service *Service) passwordResetTTL() time.Duration {
	if service.Config.PasswordResetTTL > 0 {
		return service.Config.PasswordResetTTL
	}
	return time.Hour
}

func (service *Service) accessTokenTTL() time.Duration {
	if service.Config.AccessTokenTTL > 0 {
		return service.Config.AccessTokenTTL
	}
	return 30 * 24 * time.Hour
}

func rowString(value any) string {
	switch typed := value.(type) {
	case nil:
		return ""
	case string:
		return typed
	case []byte:
		return string(typed)
	default:
		return fmt.Sprint(value)
	}
}

func rowInt64(value any) (int64, error) {
	switch typed := value.(type) {
	case int64:
		return typed, nil
	case int:
		return int64(typed), nil
	case int32:
		return int64(typed), nil
	case uint64:
		if typed > uint64(^uint64(0)>>1) {
			return 0, errors.New("database integer exceeds int64")
		}
		return int64(typed), nil
	case []byte:
		return strconv.ParseInt(string(typed), 10, 64)
	case string:
		return strconv.ParseInt(typed, 10, 64)
	default:
		return 0, fmt.Errorf("unsupported database integer value %T", value)
	}
}

func rowBool(value any) bool {
	switch typed := value.(type) {
	case bool:
		return typed
	case int64:
		return typed != 0
	case int:
		return typed != 0
	case []byte:
		return string(typed) == "1" || string(typed) == "true"
	case string:
		return typed == "1" || strings.EqualFold(typed, "true")
	default:
		return false
	}
}

func rowTime(value any) (time.Time, bool) {
	switch typed := value.(type) {
	case time.Time:
		return typed, true
	case []byte:
		return parseDatabaseTime(string(typed))
	case string:
		return parseDatabaseTime(typed)
	default:
		return time.Time{}, false
	}
}

func parseDatabaseTime(value string) (time.Time, bool) {
	for _, layout := range []string{
		time.RFC3339Nano,
		"2006-01-02 15:04:05.999999999Z07:00",
		"2006-01-02 15:04:05.999999",
		"2006-01-02 15:04:05",
	} {
		if parsed, err := time.Parse(layout, value); err == nil {
			return parsed, true
		}
	}
	return time.Time{}, false
}

func constantTimeEqual(left, right string) bool {
	return subtle.ConstantTimeCompare([]byte(left), []byte(right)) == 1
}
