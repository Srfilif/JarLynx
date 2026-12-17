package auth

import (
	"encoding/base64"
	"fmt"
	"strings"
	"testing"

	"golang.org/x/crypto/argon2"
)

func TestHashAndVerifyPassword(t *testing.T) {
	const password = "correct horse battery staple"

	hash, err := hashPassword(password)
	if err != nil {
		t.Fatalf("hashPassword: %v", err)
	}
	if !strings.HasPrefix(hash, "$argon2id$v=19$m=65536,t=3,p=4$") {
		t.Errorf("formato inesperado: %s", hash)
	}
	if !verifyPassword(password, hash) {
		t.Error("verifyPassword rechaza la contraseña correcta")
	}
	if verifyPassword("wrong password", hash) {
		t.Error("verifyPassword acepta una contraseña incorrecta")
	}
}

// Un hash creado con parámetros antiguos debe seguir verificando: los
// parámetros se leen del propio hash, no de las constantes actuales.
func TestVerifyPasswordWithLegacyParams(t *testing.T) {
	const password = "legacy-password-123"
	salt := []byte("0123456789abcdef")
	legacy := argon2.IDKey([]byte(password), salt, 1, 8192, 1, 32)
	hash := fmt.Sprintf("$argon2id$v=19$m=8192,t=1,p=1$%s$%s",
		base64.RawStdEncoding.EncodeToString(salt),
		base64.RawStdEncoding.EncodeToString(legacy))

	if !verifyPassword(password, hash) {
		t.Error("verifyPassword rechaza un hash con parámetros antiguos")
	}
}

func TestVerifyPasswordRejectsMalformedHashes(t *testing.T) {
	cases := map[string]string{
		"vacío":              "",
		"sin estructura":     "not-a-hash",
		"algoritmo distinto": "$argon2i$v=19$m=65536,t=3,p=4$c2FsdA$aGFzaA",
		"parámetros enormes": "$argon2id$v=19$m=999999999,t=3,p=4$c2FsdA$aGFzaA",
		"parámetros cero":    "$argon2id$v=19$m=0,t=0,p=0$c2FsdA$aGFzaA",
		"salt inválido":      "$argon2id$v=19$m=65536,t=3,p=4$!!!$aGFzaA",
		"hash inválido":      "$argon2id$v=19$m=65536,t=3,p=4$c2FsdA$!!!",
	}
	for name, hash := range cases {
		t.Run(name, func(t *testing.T) {
			if verifyPassword("whatever-password", hash) {
				t.Errorf("verifyPassword aceptó el hash %q", name)
			}
		})
	}
}

func TestHashToken(t *testing.T) {
	a := hashToken("token-de-prueba")
	b := hashToken("token-de-prueba")
	c := hashToken("otro-token")

	if len(a) != 32 {
		t.Errorf("hashToken debe devolver 32 bytes, devolvió %d", len(a))
	}
	if string(a) != string(b) {
		t.Error("hashToken no es determinista")
	}
	if string(a) == string(c) {
		t.Error("hashToken de tokens distintos debe diferir")
	}
	// El hash nunca debe ser reversible al token ni contenerlo.
	if strings.Contains(string(a), "token-de-prueba") {
		t.Error("el hash no debe contener el token en claro")
	}
}

func TestGenerateToken(t *testing.T) {
	a, err := generateToken()
	if err != nil {
		t.Fatalf("generateToken: %v", err)
	}
	b, err := generateToken()
	if err != nil {
		t.Fatalf("generateToken: %v", err)
	}
	if len(a) != 43 { // 32 bytes en base64url sin padding
		t.Errorf("longitud inesperada: %d", len(a))
	}
	if a == b {
		t.Error("dos tokens generados no deben coincidir")
	}
}
