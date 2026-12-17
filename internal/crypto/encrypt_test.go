package crypto

import (
	"testing"
)

func TestEncryptDecrypt(t *testing.T) {
	key, err := GenerateKey()
	if err != nil {
		t.Fatalf("GenerateKey failed: %v", err)
	}

	plaintext := []byte("https://example.com/very/long/url/with/query?param=value")

	ciphertext, err := Encrypt(key, plaintext)
	if err != nil {
		t.Fatalf("Encrypt failed: %v", err)
	}

	decrypted, err := Decrypt(key, ciphertext)
	if err != nil {
		t.Fatalf("Decrypt failed: %v", err)
	}

	if string(decrypted) != string(plaintext) {
		t.Errorf("Decrypted text mismatch: got %q, want %q", decrypted, plaintext)
	}
}

func TestEncryptDecryptWithKeyVersion(t *testing.T) {
	key, err := GenerateKey()
	if err != nil {
		t.Fatalf("GenerateKey failed: %v", err)
	}

	plaintext := []byte("test data")
	keyVersion := "v2"

	ciphertext, err := EncryptWithKeyVersion(key, keyVersion, plaintext)
	if err != nil {
		t.Fatalf("EncryptWithKeyVersion failed: %v", err)
	}

	decrypted, kv, err := DecryptWithKeyVersion(key, ciphertext)
	if err != nil {
		t.Fatalf("DecryptWithKeyVersion failed: %v", err)
	}

	if string(decrypted) != string(plaintext) {
		t.Errorf("Decrypted text mismatch: got %q, want %q", decrypted, plaintext)
	}

	if kv != keyVersion {
		t.Errorf("Key version mismatch: got %q, want %q", kv, keyVersion)
	}
}

func TestEncryptWithWrongKeyFails(t *testing.T) {
	key1, _ := GenerateKey()
	key2, _ := GenerateKey()

	plaintext := []byte("test data")
	ciphertext, err := Encrypt(key1, plaintext)
	if err != nil {
		t.Fatalf("Encrypt failed: %v", err)
	}

	_, err = Decrypt(key2, ciphertext)
	if err != ErrDecryptionFailed {
		t.Errorf("Expected ErrDecryptionFailed, got %v", err)
	}
}

func TestEncryptWithModifiedCiphertextFails(t *testing.T) {
	key, _ := GenerateKey()
	plaintext := []byte("test data")
	ciphertext, err := Encrypt(key, plaintext)
	if err != nil {
		t.Fatalf("Encrypt failed: %v", err)
	}

	// Modify ciphertext
	ciphertext[len(ciphertext)-1] ^= 0xFF

	_, err = Decrypt(key, ciphertext)
	if err != ErrDecryptionFailed {
		t.Errorf("Expected ErrDecryptionFailed, got %v", err)
	}
}

func TestEncryptWithShortCiphertextFails(t *testing.T) {
	key, _ := GenerateKey()
	_, err := Decrypt(key, []byte{1, 2, 3})
	if err != ErrCiphertextTooShort {
		t.Errorf("Expected ErrCiphertextTooShort, got %v", err)
	}
}

func TestEncryptWithWrongVersionFails(t *testing.T) {
	key, _ := GenerateKey()
	plaintext := []byte("test data")
	ciphertext, err := Encrypt(key, plaintext)
	if err != nil {
		t.Fatalf("Encrypt failed: %v", err)
	}

	// Modify version byte
	ciphertext[0] = 2

	_, err = Decrypt(key, ciphertext)
	if err == nil {
		t.Error("Expected error for unsupported version, got nil")
	}
}

func TestGenerateKey(t *testing.T) {
	key1, err := GenerateKey()
	if err != nil {
		t.Fatalf("GenerateKey failed: %v", err)
	}

	key2, err := GenerateKey()
	if err != nil {
		t.Fatalf("GenerateKey failed: %v", err)
	}

	if len(key1) != KeySize {
		t.Errorf("Key size mismatch: got %d, want %d", len(key1), KeySize)
	}

	// Keys should be different (extremely high probability)
	if string(key1) == string(key2) {
		t.Error("Generated keys should be unique")
	}
}

func TestGenerateNonce(t *testing.T) {
	nonce1, err := GenerateNonce()
	if err != nil {
		t.Fatalf("GenerateNonce failed: %v", err)
	}

	nonce2, err := GenerateNonce()
	if err != nil {
		t.Fatalf("GenerateNonce failed: %v", err)
	}

	if len(nonce1) != NonceSize {
		t.Errorf("Nonce size mismatch: got %d, want %d", len(nonce1), NonceSize)
	}

	// Nonces should be different
	if string(nonce1) == string(nonce2) {
		t.Error("Generated nonces should be unique")
	}
}

func TestBase64Encoding(t *testing.T) {
	data := []byte("test data for encoding")
	encoded := EncodeBase64(data)
	decoded, err := DecodeBase64(encoded)
	if err != nil {
		t.Fatalf("DecodeBase64 failed: %v", err)
	}

	if string(decoded) != string(data) {
		t.Errorf("Base64 round-trip failed: got %q, want %q", decoded, data)
	}
}

func TestMultipleEncryptionsProduceDifferentCiphertext(t *testing.T) {
	key, _ := GenerateKey()
	plaintext := []byte("same plaintext")

	ciphertext1, err := Encrypt(key, plaintext)
	if err != nil {
		t.Fatalf("Encrypt failed: %v", err)
	}

	ciphertext2, err := Encrypt(key, plaintext)
	if err != nil {
		t.Fatalf("Encrypt failed: %v", err)
	}

	// Ciphertexts should be different due to random nonce
	if string(ciphertext1) == string(ciphertext2) {
		t.Error("Multiple encryptions should produce different ciphertexts (nonce reuse check)")
	}

	// But both should decrypt to same plaintext
	decrypted1, _ := Decrypt(key, ciphertext1)
	decrypted2, _ := Decrypt(key, ciphertext2)

	if string(decrypted1) != string(plaintext) || string(decrypted2) != string(plaintext) {
		t.Error("Decryption failed for one of the ciphertexts")
	}
}
