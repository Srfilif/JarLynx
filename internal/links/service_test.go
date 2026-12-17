package links

import (
	"errors"
	"testing"

	"linkdrop/internal/crypto"
)

func TestValidateDestinationURL(t *testing.T) {
	tests := []struct {
		name    string
		url     string
		wantErr error // nil = válida
	}{
		{"https válida", "https://example.com/ruta?x=1", nil},
		{"http válida", "http://example.com", nil},
		{"javascript bloqueado", "javascript:alert(1)", ErrInvalidScheme},
		{"data bloqueado", "data:text/html;base64,SGVsbG8=", ErrInvalidScheme},
		{"file bloqueado", "file:///etc/passwd", ErrInvalidScheme},
		{"ftp bloqueado", "ftp://example.com/fichero", ErrInvalidScheme},
		{"sin host", "https:///ruta", ErrInvalidURL},
		{"credenciales embebidas", "https://user:pass@example.com", ErrInvalidURL},
		{"basura", "ht!tp://%", ErrInvalidURL},
		{"vacía", "", ErrInvalidScheme},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := validateDestinationURL(tc.url)
			if tc.wantErr == nil {
				if err != nil {
					t.Errorf("validateDestinationURL(%q) = %v, want nil", tc.url, err)
				}
				return
			}
			if !errors.Is(err, tc.wantErr) {
				t.Errorf("validateDestinationURL(%q) = %v, want %v", tc.url, err, tc.wantErr)
			}
		})
	}
}

func TestValidAlias(t *testing.T) {
	valid := []string{"abc", "mi-enlace", "a_b_C-123", "12345678901234567890123456789012"} // 32 chars
	for _, a := range valid {
		if !validAlias(a) {
			t.Errorf("validAlias(%q) = false, want true", a)
		}
	}

	invalid := []string{"", "ab", "123456789012345678901234567890123", "con espacios", "con/barra", "ñandú", "a.b", "a+b"}
	for _, a := range invalid {
		if validAlias(a) {
			t.Errorf("validAlias(%q) = true, want false", a)
		}
	}
}

func TestValidUUID(t *testing.T) {
	valid := []string{
		"4a400c13-42a6-4a4e-88a9-a75af69a3fb7",
		"4A400C13-42A6-4A4E-88A9-A75AF69A3FB7",
	}
	for _, id := range valid {
		if !validUUID(id) {
			t.Errorf("validUUID(%q) = false, want true", id)
		}
	}

	invalid := []string{
		"",
		"4a400c13-42a6-4a4e-88a9-a75af69a3fb",  // corto
		"4a400c1342a64a4e88a9a75af69a3fb7",     // sin guiones
		"zz00c13-42a6-4a4e-88a9-a75af69a3fb7",  // no hex
		"4a400c13_42a6_4a4e_88a9_a75af69a3fb7", // guiones mal
	}
	for _, id := range invalid {
		if validUUID(id) {
			t.Errorf("validUUID(%q) = true, want false", id)
		}
	}
}

func TestGenerateRandomCode(t *testing.T) {
	code, err := generateRandomCode(10)
	if err != nil {
		t.Fatalf("generateRandomCode: %v", err)
	}
	if len(code) != 10 {
		t.Errorf("longitud = %d, want 10", len(code))
	}
	for _, c := range code {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9') {
			t.Errorf("carácter fuera del alfabeto base62: %q en %q", c, code)
		}
	}

	other, err := generateRandomCode(10)
	if err != nil {
		t.Fatalf("generateRandomCode: %v", err)
	}
	if code == other {
		t.Error("dos códigos aleatorios no deben coincidir")
	}
}

func TestDecodeE2EEPayload(t *testing.T) {
	nonce := make([]byte, crypto.NonceSize)

	t.Run("payload válido", func(t *testing.T) {
		p := E2EELinkPayload{
			Ciphertext:    crypto.EncodeBase64([]byte("ciphertext-de-prueba")),
			Nonce:         crypto.EncodeBase64(nonce),
			FormatVersion: 1,
		}
		ct, n, err := decodeE2EEPayload(p)
		if err != nil {
			t.Fatalf("decodeE2EEPayload: %v", err)
		}
		if string(ct) != "ciphertext-de-prueba" || len(n) != crypto.NonceSize {
			t.Errorf("decodificación incorrecta: ct=%q n=%d bytes", ct, len(n))
		}
	})

	t.Run("nonce de tamaño incorrecto", func(t *testing.T) {
		p := E2EELinkPayload{
			Ciphertext:    crypto.EncodeBase64([]byte("x")),
			Nonce:         crypto.EncodeBase64([]byte("corto")),
			FormatVersion: 1,
		}
		if _, _, err := decodeE2EEPayload(p); err == nil {
			t.Error("debe rechazar un nonce que no mide 12 bytes")
		}
	})

	t.Run("versión de formato no soportada", func(t *testing.T) {
		p := E2EELinkPayload{
			Ciphertext:    crypto.EncodeBase64([]byte("x")),
			Nonce:         crypto.EncodeBase64(nonce),
			FormatVersion: 2,
		}
		if _, _, err := decodeE2EEPayload(p); err == nil {
			t.Error("debe rechazar format_version != 1")
		}
	})

	t.Run("base64 inválido", func(t *testing.T) {
		p := E2EELinkPayload{Ciphertext: "¡no base64!", Nonce: crypto.EncodeBase64(nonce), FormatVersion: 1}
		if _, _, err := decodeE2EEPayload(p); err == nil {
			t.Error("debe rechazar ciphertext no base64url")
		}
	})
}
