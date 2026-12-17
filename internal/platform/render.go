package platform

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"net/http"
)

func RenderError(w http.ResponseWriter, r *http.Request, status int, code, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"error":      code,
		"message":    message,
		"request_id": r.Context().Value(RequestIDKey),
	})
}

func RenderSuccess(w http.ResponseWriter, r *http.Request, status int, data any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(data)
}

func SetCSRFCookie(w http.ResponseWriter) (string, error) {
	// Secure random token; HttpOnly=false so JS can submit it (double-submit)
	tokenBytes := make([]byte, 32)
	_, err := rand.Read(tokenBytes)
	if err != nil {
		return "", err
	}
	token := base64.RawURLEncoding.EncodeToString(tokenBytes)
	cookie := &http.Cookie{
		Name:     "csrf_token",
		Value:    token,
		Path:     "/",
		HttpOnly: false,
		Secure:   true,
		SameSite: http.SameSiteStrictMode,
		MaxAge:   86400,
	}
	http.SetCookie(w, cookie)
	return token, nil
}

func GetCSRFToken(r *http.Request) string {
	// Check header first
	token := r.Header.Get("X-CSRF-Token")
	if token != "" {
		return token
	}
	// Check cookie
	if cookie, err := r.Cookie("csrf_token"); err == nil {
		return cookie.Value
	}
	return ""
}
