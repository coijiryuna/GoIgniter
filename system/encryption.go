package system

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"io"
)

// EncryptionService provides AES encryption/decryption.
type EncryptionService struct {
	key []byte
}

// NewEncryptionService creates a new encryption service with a 32-byte key.
func NewEncryptionService(key string) (*EncryptionService, error) {
	keyBytes := []byte(key)
	if len(keyBytes) != 32 {
		return nil, fmt.Errorf("encryption key must be 32 bytes, got %d", len(keyBytes))
	}
	return &EncryptionService{key: keyBytes}, nil
}

// Encrypt encrypts plaintext using AES-GCM.
func (e *EncryptionService) Encrypt(plaintext string) (string, error) {
	block, err := aes.NewCipher(e.key)
	if err != nil {
		return "", err
	}

	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}

	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", err
	}

	ciphertext := gcm.Seal(nonce, nonce, []byte(plaintext), nil)
	return base64.StdEncoding.EncodeToString(ciphertext), nil
}

// Decrypt decrypts ciphertext using AES-GCM.
func (e *EncryptionService) Decrypt(ciphertext string) (string, error) {
	data, err := base64.StdEncoding.DecodeString(ciphertext)
	if err != nil {
		return "", err
	}

	block, err := aes.NewCipher(e.key)
	if err != nil {
		return "", err
	}

	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}

	nonceSize := gcm.NonceSize()
	if len(data) < nonceSize {
		return "", fmt.Errorf("ciphertext too short")
	}

	nonce, ciphertextBytes := data[:nonceSize], data[nonceSize:]
	plaintext, err := gcm.Open(nil, nonce, ciphertextBytes, nil)
	if err != nil {
		return "", err
	}

	return string(plaintext), nil
}

// DefaultEncryptionService is the global instance.
var DefaultEncryptionService *EncryptionService

// InitDefaultEncryptionService initializes the default encryption service.
func InitDefaultEncryptionService(key string) error {
	svc, err := NewEncryptionService(key)
	if err != nil {
		return err
	}
	DefaultEncryptionService = svc
	return nil
}

// Encrypt is a convenience function.
func Encrypt(plaintext string) (string, error) {
	if DefaultEncryptionService == nil {
		return "", fmt.Errorf("default encryption service not initialized")
	}
	return DefaultEncryptionService.Encrypt(plaintext)
}

// Decrypt is a convenience function.
func Decrypt(ciphertext string) (string, error) {
	if DefaultEncryptionService == nil {
		return "", fmt.Errorf("default encryption service not initialized")
	}
	return DefaultEncryptionService.Decrypt(ciphertext)
}