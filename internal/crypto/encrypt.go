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

// Encrypt cifra con AES-256-GCM usando la versión de clave por defecto "v1".
func Encrypt(key []byte, plaintext []byte) ([]byte, error) {
	return EncryptWithKeyVersion(key, "v1", plaintext)
}

// Decrypt descifra datos producidos por Encrypt o EncryptWithKeyVersion.
func Decrypt(key []byte, data []byte) ([]byte, error) {
	plaintext, _, err := DecryptWithKeyVersion(key, data)
	return plaintext, err
}

// EncryptWithKeyVersion cifra incrustando la versión de clave en el formato.
// Formato: version(1) | key_version_len(1) | key_version | nonce(12) | ciphertext+tag
func EncryptWithKeyVersion(key []byte, keyVersion string, plaintext []byte) ([]byte, error) {
	gcm, err := newGCM(key, ErrEncryptionFailed)
	if err != nil {
		return nil, err
	}

	kvBytes := []byte(keyVersion)
	if len(kvBytes) > 255 {
		return nil, errors.New("key version too long")
	}

	nonce := make([]byte, NonceSize)
	if _, err := rand.Read(nonce); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrEncryptionFailed, err)
	}

	ciphertext := gcm.Seal(nil, nonce, plaintext, nil)

	result := make([]byte, 1+1+len(kvBytes)+NonceSize+len(ciphertext))
	result[0] = 1 // version
	result[1] = byte(len(kvBytes))
	copy(result[2:], kvBytes)
	copy(result[2+len(kvBytes):], nonce)
	copy(result[2+len(kvBytes)+NonceSize:], ciphertext)

	return result, nil
}

// DecryptWithKeyVersion descifra y devuelve la versión de clave usada.
func DecryptWithKeyVersion(key []byte, data []byte) (plaintext []byte, keyVersion string, err error) {
	if len(data) < 2+NonceSize+TagSize {
		return nil, "", ErrCiphertextTooShort
	}

	if version := data[0]; version != 1 {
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

	gcm, err := newGCM(key, ErrDecryptionFailed)
	if err != nil {
		return nil, "", err
	}

	plaintext, err = gcm.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		return nil, "", ErrDecryptionFailed
	}

	return plaintext, keyVersion, nil
}

func newGCM(key []byte, errInvalid error) (cipher.AEAD, error) {
	if len(key) != KeySize {
		return nil, ErrInvalidKeySize
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", errInvalid, err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", errInvalid, err)
	}
	return gcm, nil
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
