package auth

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	ErrSessionNotFound = errors.New("session not found")
	ErrSessionExpired  = errors.New("session expired")
	ErrSessionRevoked  = errors.New("session revoked")
)

type Session struct {
	ID        string
	UserID    string
	TokenHash string
	CreatedAt time.Time
	ExpiresAt time.Time
	LastSeen  *time.Time
	RevokedAt *time.Time
}

type SessionStore struct {
	db *pgxpool.Pool
}

func NewSessionStore(db *pgxpool.Pool) *SessionStore {
	return &SessionStore{db: db}
}

func (s *SessionStore) Create(ctx context.Context, userID string, ttl time.Duration) (string, *Session, error) {
	// Generate random token
	token := make([]byte, 32)
	if _, err := rand.Read(token); err != nil {
		return "", nil, err
	}
	tokenStr := base64.RawURLEncoding.EncodeToString(token)

	// Hash token for storage
	tokenHash := hashToken(tokenStr)

	now := time.Now().UTC()
	expiresAt := now.Add(ttl)

	session := &Session{
		UserID:    userID,
		TokenHash: tokenHash,
		CreatedAt: now,
		ExpiresAt: expiresAt,
	}

	err := s.db.QueryRow(ctx, `
		INSERT INTO sessions (user_id, token_hash, created_at, expires_at)
		VALUES ($1, $2, $3, $4)
		RETURNING id
	`, session.UserID, session.TokenHash, session.CreatedAt, session.ExpiresAt).Scan(&session.ID)

	if err != nil {
		return "", nil, fmt.Errorf("insert session: %w", err)
	}

	return tokenStr, session, nil
}

func (s *SessionStore) Get(ctx context.Context, tokenStr string) (*Session, error) {
	tokenHash := hashToken(tokenStr)

	session := &Session{}
	var tokenHashBytes []byte
	err := s.db.QueryRow(ctx, `
		SELECT id, user_id, token_hash, created_at, expires_at, last_seen_at, revoked_at
		FROM sessions WHERE token_hash = $1::bytea
	`, tokenHash).Scan(
		&session.ID, &session.UserID, &tokenHashBytes,
		&session.CreatedAt, &session.ExpiresAt, &session.LastSeen, &session.RevokedAt,
	)

	if err == pgx.ErrNoRows {
		return nil, ErrSessionNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("query session: %w", err)
	}
	session.TokenHash = string(tokenHashBytes)

	// Check expiry
	if time.Now().UTC().After(session.ExpiresAt) {
		return nil, ErrSessionExpired
	}

	// Check revocation
	if session.RevokedAt != nil {
		return nil, ErrSessionRevoked
	}

	return session, nil
}

func (s *SessionStore) UpdateLastSeen(ctx context.Context, sessionID string) error {
	_, err := s.db.Exec(ctx, `
		UPDATE sessions SET last_seen_at = NOW() WHERE id = $1::uuid
	`, sessionID)
	return err
}

func (s *SessionStore) Revoke(ctx context.Context, sessionID string) error {
	_, err := s.db.Exec(ctx, `
		UPDATE sessions SET revoked_at = NOW() WHERE id = $1::uuid
	`, sessionID)
	return err
}

func (s *SessionStore) RevokeAllForUser(ctx context.Context, userID string) error {
	_, err := s.db.Exec(ctx, `
		UPDATE sessions SET revoked_at = NOW() WHERE user_id = $1::uuid AND revoked_at IS NULL
	`, userID)
	return err
}

func (s *SessionStore) Delete(ctx context.Context, sessionID string) error {
	_, err := s.db.Exec(ctx, `DELETE FROM sessions WHERE id = $1::uuid`, sessionID)
	return err
}

func (s *SessionStore) CleanupExpired(ctx context.Context) (int64, error) {
	result, err := s.db.Exec(ctx, `DELETE FROM sessions WHERE expires_at < NOW()`)
	if err != nil {
		return 0, err
	}
	return result.RowsAffected(), nil
}

// CookieConfig holds session cookie settings
type CookieConfig struct {
	Name     string
	Domain   string
	Path     string
	MaxAge   int
	Secure   bool
	HTTPOnly bool
	SameSite http.SameSite
}

func DefaultCookieConfig(baseURL string) CookieConfig {
	return CookieConfig{
		Name:     "__Host-linkdrop_session",
		Path:     "/",
		MaxAge:   86400, // 24 hours
		Secure:   true,
		HTTPOnly: true,
		SameSite: http.SameSiteStrictMode,
	}
}

func SetSessionCookie(w http.ResponseWriter, token string, cfg CookieConfig) {
	cookie := &http.Cookie{
		Name:     cfg.Name,
		Value:    token,
		Path:     cfg.Path,
		Domain:   cfg.Domain,
		MaxAge:   cfg.MaxAge,
		Secure:   cfg.Secure,
		HttpOnly: cfg.HTTPOnly,
		SameSite: cfg.SameSite,
	}
	http.SetCookie(w, cookie)
}

func ClearSessionCookie(w http.ResponseWriter, cfg CookieConfig) {
	cookie := &http.Cookie{
		Name:     cfg.Name,
		Value:    "",
		Path:     cfg.Path,
		Domain:   cfg.Domain,
		MaxAge:   -1,
		Secure:   cfg.Secure,
		HttpOnly: cfg.HTTPOnly,
		SameSite: cfg.SameSite,
	}
	http.SetCookie(w, cookie)
}

func GetSessionCookie(r *http.Request, name string) (string, error) {
	cookie, err := r.Cookie(name)
	if err != nil {
		return "", err
	}
	return cookie.Value, nil
}