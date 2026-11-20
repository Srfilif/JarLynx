package crypto

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
)

var (
	ErrInvalidKeySize     = errors.New("invalid key size: must be 32 bytes (256 bits)")
	ErrInvalidNonceSize   = errors.New("invalid nonce size: must be 12 bytes (96 bits)")
	ErrCiphertextTooShort = errors.New("ciphertext too short")
	ErrDecryptionFailed   = errors.New("decryption failed: authentication tag mismatch")
	ErrEncryptionFailed   = errors.New("encryption failed")
)

const (
	KeySize   = 32 // 256 bits
	NonceSize = 12 // 96 bits for GCM
	TagSize   = 16 // GCM authentication tag
)

// VersionedCiphertext represents an encrypted payload with version info
type VersionedCiphertext struct {
	Version     byte   // Format version
	KeyVersion  string // Key identifier for rotation
	Nonce       []byte // 12 bytes
	Ciphertext  []byte // Encrypted data + auth tag
}

// Encrypt encrypts plaintext using AES-256-GCM with a random nonce
func Encrypt(key []byte, plaintext []byte) ([]byte, error) {
	if len(key) != KeySize {
		return nil, ErrInvalidKeySize
	}

	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrEncryptionFailed, err)
	}

	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrEncryptionFailed, err)
	}

	nonce := make([]byte, NonceSize)
	if _, err := rand.Read(nonce); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrEncryptionFailed, err)
	}

	ciphertext := gcm.Seal(nil, nonce, plaintext, nil)

	// Format: version(1) | key_version_len(1) | key_version | nonce(12) | ciphertext
	// For simplicity, we'll use a fixed key version "v1" for now
	keyVersion := "v1"
	kvBytes := []byte(keyVersion)

	result := make([]byte, 1+1+len(kvBytes)+NonceSize+len(ciphertext))
	result[0] = 1 // version
	result[1] = byte(len(kvBytes))
	copy(result[2:], kvBytes)
	copy(result[2+len(kvBytes):], nonce)
	copy(result[2+len(kvBytes)+NonceSize:], ciphertext)

	return result, nil
}

// Decrypt decrypts ciphertext using AES-256-GCM
func Decrypt(key []byte, data []byte) ([]byte, error) {
	if len(key) != KeySize {
		return nil, ErrInvalidKeySize
	}

	if len(data) < 1+1+12+TagSize { // min: version + kv_len(0) + nonce + tag
		return nil, ErrCiphertextTooShort
	}

	version := data[0]
	if version != 1 {
		return nil, fmt.Errorf("unsupported ciphertext version: %d", version)
	}

	kvLen := int(data[1])
	if len(data) < 2+kvLen+NonceSize+TagSize {
		return nil, ErrCiphertextTooShort
	}

	keyVersion := string(data[2 : 2+kvLen])
	_ = keyVersion // Used for key rotation in future

	nonceStart := 2 + kvLen
	nonce := data[nonceStart : nonceStart+NonceSize]
	ciphertext := data[nonceStart+NonceSize:]

	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrDecryptionFailed, err)
	}

	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrDecryptionFailed, err)
	}

	plaintext, err := gcm.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		return nil, ErrDecryptionFailed
	}

	return plaintext, nil
}

// EncryptWithKeyVersion encrypts with explicit key version
func EncryptWithKeyVersion(key []byte, keyVersion string, plaintext []byte) ([]byte, error) {
	if len(key) != KeySize {
		return nil, ErrInvalidKeySize
	}

	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrEncryptionFailed, err)
	}

	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrEncryptionFailed, err)
	}

	nonce := make([]byte, NonceSize)
	if _, err := rand.Read(nonce); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrEncryptionFailed, err)
	}

	ciphertext := gcm.Seal(nil, nonce, plaintext, nil)

	kvBytes := []byte(keyVersion)
	if len(kvBytes) > 255 {
		return nil, errors.New("key version too long")
	}

	result := make([]byte, 1+1+len(kvBytes)+NonceSize+len(ciphertext))
	result[0] = 1 // version
	result[1] = byte(len(kvBytes))
	copy(result[2:], kvBytes)
	copy(result[2+len(kvBytes):], nonce)
	copy(result[2+len(kvBytes)+NonceSize:], ciphertext)

	return result, nil
}

// DecryptWithKeyVersion decrypts and returns key version used
func DecryptWithKeyVersion(key []byte, data []byte) (plaintext []byte, keyVersion string, err error) {
	if len(key) != KeySize {
		return nil, "", ErrInvalidKeySize
	}

	if len(data) < 2+NonceSize+TagSize {
		return nil, "", ErrCiphertextTooShort
	}

	version := data[0]
	if version != 1 {
		return nil, "", fmt.Errorf("unsupported ciphertext version: %d", version)
	}

	kvLen := int(data[1])
	if len(data) < 2+kvLen+NonceSize+TagSize {
		return nil, "", ErrCiphertextTooShort
	}

	keyVersion = string(data[2 : 2+kvLen])

	nonceStart := 2 + kvLen
	nonce := data[nonceStart : nonceStart+NonceSize]
	ciphertext := data[nonceStart+NonceSize:]

	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, "", fmt.Errorf("%w: %v", ErrDecryptionFailed, err)
	}

	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, "", fmt.Errorf("%w: %v", ErrDecryptionFailed, err)
	}

	plaintext, err = gcm.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		return nil, "", ErrDecryptionFailed
	}

	return plaintext, keyVersion, nil
}

// GenerateKey generates a random 32-byte key
func GenerateKey() ([]byte, error) {
	key := make([]byte, KeySize)
	if _, err := rand.Read(key); err != nil {
		return nil, err
	}
	return key, nil
}

// GenerateNonce generates a random 12-byte nonce
func GenerateNonce() ([]byte, error) {
	nonce := make([]byte, NonceSize)
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	return nonce, nil
}

// EncodeBase64 encodes bytes to base64 (URL-safe, no padding)
func EncodeBase64(data []byte) string {
	return base64.RawURLEncoding.EncodeToString(data)
}

// DecodeBase64 decodes base64 (URL-safe, no padding) to bytes
func DecodeBase64(s string) ([]byte, error) {
	return base64.RawURLEncoding.DecodeString(s)
}

// EncodeBase64Std encodes bytes to standard base64
func EncodeBase64Std(data []byte) string {
	return base64.StdEncoding.EncodeToString(data)
}

// DecodeBase64Std decodes standard base64 to bytes
func DecodeBase64Std(s string) ([]byte, error) {
	return base64.StdEncoding.DecodeString(s)
}