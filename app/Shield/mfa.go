package shield

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base32"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	"goigniter/system"
)

const recoveryCodeCount = 10

func (service *Service) BeginMFAEnrollment(userID int64, email, currentCode string) (string, string, error) {
	if !service.Config.MFAEnabled || len(service.Config.MFAEncryptionKey) != 32 {
		return "", "", errors.New("MFA is not enabled or its encryption key is unavailable")
	}
	if userID < 1 {
		return "", "", errors.New("authenticated user is required")
	}
	secretBytes := make([]byte, 20)
	if _, err := rand.Read(secretBytes); err != nil {
		return "", "", err
	}
	secret := base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(secretBytes)
	encrypted, err := service.encryptMFASecret(userID, secretBytes)
	if err != nil {
		return "", "", err
	}
	db, err := service.database()
	if err != nil {
		return "", "", err
	}
	rows, err := db.Table("auth_user_mfa").Where("user_id", userID).Limit(1).Get()
	if err != nil {
		return "", "", err
	}
	if len(rows) > 0 && rowBool(rows[0]["enabled"]) {
		valid, err := service.VerifyMFA(userID, currentCode)
		if err != nil {
			return "", "", err
		}
		if !valid {
			return "", "", errors.New("current authenticator code is required to replace MFA")
		}
	}
	if len(rows) == 0 {
		_, err = db.Table("auth_user_mfa").Insert(map[string]any{
			"user_id":                   userID,
			"secret_ciphertext":         encrypted,
			"pending_secret_ciphertext": encrypted,
			"enabled":                   false,
		})
	} else {
		_, err = db.Table("auth_user_mfa").Where("user_id", userID).UpdateWhere(map[string]any{
			"pending_secret_ciphertext": encrypted,
			"updated_at":                time.Now(),
		})
	}
	if err != nil {
		return "", "", err
	}
	account := url.QueryEscape(email)
	issuer := "GoIgniter"
	otpURL := "otpauth://totp/" + url.QueryEscape(issuer+":"+email) +
		"?secret=" + secret + "&issuer=" + url.QueryEscape(issuer) +
		"&algorithm=SHA1&digits=6&period=30&account=" + account
	return secret, otpURL, nil
}

func (service *Service) ConfirmMFAEnrollment(userID int64, code string) ([]string, error) {
	secret, pendingCiphertext, err := service.pendingMFASecret(userID)
	if err != nil {
		return nil, err
	}
	lastTOTPStep, valid := matchingTOTPStep(secret, code, time.Now(), -1)
	if !valid {
		return nil, errors.New("invalid authenticator code")
	}
	db, err := service.database()
	if err != nil {
		return nil, err
	}
	recoveryCodes := make([]string, recoveryCodeCount)
	hashedCodes := make([]string, recoveryCodeCount)
	for index := range recoveryCodes {
		recoveryCodes[index], err = generateRecoveryCode()
		if err != nil {
			return nil, err
		}
		hashedCodes[index] = hashToken(recoveryCodes[index])
	}
	err = db.Transaction(context.Background(), func(tx *system.Tx) error {
		affected, err := tx.Table("auth_user_mfa").
			Where("user_id", userID).
			Where("pending_secret_ciphertext", pendingCiphertext).
			UpdateWhere(map[string]any{
				"secret_ciphertext":         pendingCiphertext,
				"pending_secret_ciphertext": nil,
				"enabled":                   true,
				"last_totp_step":            lastTOTPStep,
				"updated_at":                time.Now(),
			})
		if err != nil {
			return err
		}
		if affected != 1 {
			return errors.New("MFA enrollment is not pending")
		}
		if _, err := tx.Table("auth_mfa_recovery_codes").
			Where("user_id", userID).
			WhereNull("used_at").
			UpdateWhere(map[string]any{"used_at": time.Now()}); err != nil {
			return err
		}
		for _, codeHash := range hashedCodes {
			if _, err := tx.Table("auth_mfa_recovery_codes").Insert(map[string]any{
				"code_hash": codeHash,
				"user_id":   userID,
			}); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return recoveryCodes, nil
}

func (service *Service) VerifyMFA(userID int64, code string) (bool, error) {
	if userID < 1 || strings.TrimSpace(code) == "" {
		return false, nil
	}
	db, err := service.database()
	if err != nil {
		return false, err
	}
	rows, err := db.Table("auth_user_mfa").
		Where("user_id", userID).
		Where("enabled", true).
		Limit(1).
		Get()
	if err != nil {
		return false, err
	}
	if len(rows) == 0 {
		return false, errors.New("MFA is not enrolled")
	}
	secret, err := service.decryptMFASecret(userID, rowString(rows[0]["secret_ciphertext"]))
	if err != nil {
		return false, err
	}
	lastStep, err := rowInt64(rows[0]["last_totp_step"])
	if err != nil {
		return false, err
	}
	if step, ok := matchingTOTPStep(secret, code, time.Now(), lastStep); ok {
		affected, err := db.Table("auth_user_mfa").
			Where("user_id", userID).
			Where("last_totp_step", lastStep).
			UpdateWhere(map[string]any{
				"last_totp_step": step,
				"updated_at":     time.Now(),
			})
		if err != nil {
			return false, err
		}
		return affected == 1, nil
	}
	affected, err := db.Table("auth_mfa_recovery_codes").
		Where("user_id", userID).
		Where("code_hash", hashRecoveryCode(code)).
		WhereNull("used_at").
		UpdateWhere(map[string]any{"used_at": time.Now()})
	return affected == 1, err
}

func (service *Service) DisableMFA(userID int64, code string) error {
	valid, err := service.VerifyMFA(userID, code)
	if err != nil {
		return err
	}
	if !valid {
		return errors.New("invalid authenticator or recovery code")
	}
	db, err := service.database()
	if err != nil {
		return err
	}
	return db.Transaction(context.Background(), func(tx *system.Tx) error {
		if _, err := tx.Table("auth_user_mfa").
			Where("user_id", userID).
			UpdateWhere(map[string]any{
				"enabled":                   false,
				"pending_secret_ciphertext": nil,
				"updated_at":                time.Now(),
			}); err != nil {
			return err
		}
		_, err := tx.Table("auth_mfa_recovery_codes").
			Where("user_id", userID).
			WhereNull("used_at").
			UpdateWhere(map[string]any{"used_at": time.Now()})
		return err
	})
}

func (service *Service) pendingMFASecret(userID int64) (string, string, error) {
	if !service.Config.MFAEnabled || len(service.Config.MFAEncryptionKey) != 32 {
		return "", "", errors.New("MFA is not enabled or its encryption key is unavailable")
	}
	db, err := service.database()
	if err != nil {
		return "", "", err
	}
	rows, err := db.Table("auth_user_mfa").Where("user_id", userID).Limit(1).Get()
	if err != nil {
		return "", "", err
	}
	if len(rows) == 0 || rowString(rows[0]["pending_secret_ciphertext"]) == "" {
		return "", "", errors.New("MFA enrollment is not pending")
	}
	ciphertext := rowString(rows[0]["pending_secret_ciphertext"])
	secret, err := service.decryptMFASecret(userID, ciphertext)
	if err != nil {
		return "", "", err
	}
	return secret, ciphertext, nil
}

func (service *Service) decryptMFASecret(userID int64, encoded string) (string, error) {
	ciphertext, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return "", fmt.Errorf("decode encrypted MFA secret: %w", err)
	}
	block, err := aes.NewCipher(service.Config.MFAEncryptionKey)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	if len(ciphertext) < gcm.NonceSize() {
		return "", errors.New("encrypted MFA secret is invalid")
	}
	nonce, encrypted := ciphertext[:gcm.NonceSize()], ciphertext[gcm.NonceSize():]
	secret, err := gcm.Open(nil, nonce, encrypted, []byte(strconv.FormatInt(userID, 10)))
	if err != nil {
		return "", fmt.Errorf("decrypt MFA secret: %w", err)
	}
	return base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(secret), nil
}

func (service *Service) encryptMFASecret(userID int64, secret []byte) (string, error) {
	block, err := aes.NewCipher(service.Config.MFAEncryptionKey)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}
	ciphertext := gcm.Seal(nonce, nonce, secret, []byte(strconv.FormatInt(userID, 10)))
	return base64.StdEncoding.EncodeToString(ciphertext), nil
}

func VerifyTOTP(secret, code string, now time.Time) bool {
	_, ok := matchingTOTPStep(secret, code, now, -1)
	return ok
}

func matchingTOTPStep(secret, code string, now time.Time, lastStep int64) (int64, bool) {
	if len(code) != 6 {
		return 0, false
	}
	for _, digit := range code {
		if digit < '0' || digit > '9' {
			return 0, false
		}
	}
	secretBytes, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(strings.ToUpper(strings.TrimSpace(secret)))
	if err != nil || len(secretBytes) == 0 {
		return 0, false
	}
	currentStep := now.Unix() / 30
	matchedStep := int64(-1)
	for offset := int64(-1); offset <= 1; offset++ {
		step := currentStep + offset
		expected := totpCode(secretBytes, step)
		if step > lastStep && subtle.ConstantTimeCompare([]byte(expected), []byte(code)) == 1 && step > matchedStep {
			matchedStep = step
		}
	}
	return matchedStep, matchedStep >= 0
}

func totpCode(secret []byte, step int64) string {
	var counter [8]byte
	binary.BigEndian.PutUint64(counter[:], uint64(step))
	mac := hmac.New(sha1.New, secret)
	_, _ = mac.Write(counter[:])
	sum := mac.Sum(nil)
	offset := sum[len(sum)-1] & 0x0f
	value := (binary.BigEndian.Uint32(sum[offset:offset+4]) & 0x7fffffff) % 1_000_000
	return fmt.Sprintf("%06d", value)
}

func generateRecoveryCode() (string, error) {
	random := make([]byte, 10)
	if _, err := rand.Read(random); err != nil {
		return "", err
	}
	return strings.ToUpper(base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(random)), nil
}

func hashRecoveryCode(code string) string {
	sum := sha256.Sum256([]byte(strings.ToUpper(strings.TrimSpace(code))))
	return hex.EncodeToString(sum[:])
}
