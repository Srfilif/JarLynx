package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"net/mail"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/argon2"
)

var (
	ErrInvalidEmail       = errors.New("invalid email address")
	ErrInvalidPassword    = errors.New("password must be at least 12 characters")
	ErrEmailExists        = errors.New("email already registered")
	ErrUserNotFound       = errors.New("user not found")
	ErrInvalidCredentials = errors.New("invalid credentials")
	ErrEmailNotVerified   = errors.New("email not verified")
	ErrTokenExpired       = errors.New("token expired or invalid")
	ErrTokenUsed          = errors.New("token already used")
)

// Argon2id parameters (OWASP recommended as of 2024)
const (
	argon2Time    = 3
	argon2Memory  = 64 * 1024 // 64 MB
	argon2Threads = 4
	argon2KeyLen  = 32
	saltSize      = 16
)

type User struct {
	ID              string
	Email           string
	EmailNormalized string
	PasswordHash    string
	EmailVerifiedAt *time.Time
	Status          string
	CreatedAt       time.Time
	UpdatedAt       time.Time
}

type UserService struct {
	db  *pgxpool.Pool
	cfg *Config
}

type Config struct {
	AppBaseURL    string
	SMTPHost      string
	SMTPPort      int
	SMTPUsername  string
	SMTPPassword  string
	SMTPFrom      string
	SMTPTLS       bool
	TokenExpiry   time.Duration
	RateLimitAuth int
}

func NewUserService(db *pgxpool.Pool, cfg *Config) *UserService {
	return &UserService{db: db, cfg: cfg}
}

func (s *UserService) Register(ctx context.Context, email, password string) (*User, error) {
	// Validate email
	email = strings.TrimSpace(strings.ToLower(email))
	if _, err := mail.ParseAddress(email); err != nil {
		return nil, ErrInvalidEmail
	}

	// Validate password
	if len(password) < 12 {
		return nil, ErrInvalidPassword
	}

	// Check if email exists
	var exists bool
	err := s.db.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM users WHERE email_normalized = $1)", email).Scan(&exists)
	if err != nil {
		return nil, fmt.Errorf("check email exists: %w", err)
	}
	if exists {
		return nil, ErrEmailExists
	}

	// Hash password
	hash, err := hashPassword(password)
	if err != nil {
		return nil, fmt.Errorf("hash password: %w", err)
	}

	// Create user
	now := time.Now().UTC()
	user := &User{
		Email:           email,
		EmailNormalized: email,
		PasswordHash:    hash,
		Status:          "active",
		CreatedAt:       now,
		UpdatedAt:       now,
	}

	err = s.db.QueryRow(ctx, `
		INSERT INTO users (email_normalized, password_hash, status, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id
	`, user.EmailNormalized, user.PasswordHash, user.Status, user.CreatedAt, user.UpdatedAt).Scan(&user.ID)

	if err != nil {
		return nil, fmt.Errorf("insert user: %w", err)
	}

	// Send verification email (async in production)
	go s.sendVerificationEmail(user)

	return user, nil
}

func (s *UserService) Login(ctx context.Context, email, password string) (*User, error) {
	email = strings.TrimSpace(strings.ToLower(email))

	user, err := s.getUserByEmail(ctx, email)
	if err != nil {
		return nil, ErrInvalidCredentials
	}

	if !verifyPassword(password, user.PasswordHash) {
		return nil, ErrInvalidCredentials
	}

	if user.Status != "active" {
		return nil, errors.New("account disabled")
	}

	return user, nil
}

func (s *UserService) VerifyEmail(ctx context.Context, token string) error {
	// Find and validate token
	var userID string
	var expiresAt time.Time
	err := s.db.QueryRow(ctx, `
		SELECT user_id, expires_at FROM email_verification_tokens
		WHERE token_hash = $1::bytea AND used_at IS NULL
	`, hashToken(token)).Scan(&userID, &expiresAt)

	if err == pgx.ErrNoRows {
		return ErrTokenExpired
	}
	if err != nil {
		return fmt.Errorf("query token: %w", err)
	}

	if time.Now().UTC().After(expiresAt) {
		return ErrTokenExpired
	}

	// Mark token as used
	_, err = s.db.Exec(ctx, `
		UPDATE email_verification_tokens SET used_at = NOW() WHERE token_hash = $1::bytea
	`, hashToken(token))
	if err != nil {
		return fmt.Errorf("mark token used: %w", err)
	}

	// Update user
	_, err = s.db.Exec(ctx, `
		UPDATE users SET email_verified_at = NOW(), updated_at = NOW() WHERE id = $1::uuid
	`, userID)
	if err != nil {
		return fmt.Errorf("update user: %w", err)
	}

	return nil
}

func (s *UserService) ForgotPassword(ctx context.Context, email string) error {
	email = strings.TrimSpace(strings.ToLower(email))

	user, err := s.getUserByEmail(ctx, email)
	if err != nil {
		// Don't reveal if email exists
		return nil
	}

	// Generate reset token
	token, err := generateToken()
	if err != nil {
		return fmt.Errorf("generate token: %w", err)
	}

	expiresAt := time.Now().UTC().Add(s.cfg.TokenExpiry)
	_, err = s.db.Exec(ctx, `
		INSERT INTO password_reset_tokens (user_id, token_hash, expires_at)
		VALUES ($1, $2, $3)
	`, user.ID, hashToken(token), expiresAt)
	if err != nil {
		return fmt.Errorf("insert reset token: %w", err)
	}

	// Send reset email (async)
	go s.sendPasswordResetEmail(user, token)

	return nil
}

func (s *UserService) ResetPassword(ctx context.Context, token, password string) error {
	if len(password) < 12 {
		return ErrInvalidPassword
	}

	var userID string
	var expiresAt time.Time
	err := s.db.QueryRow(ctx, `
		SELECT user_id, expires_at FROM password_reset_tokens
		WHERE token_hash = $1::bytea AND used_at IS NULL
	`, hashToken(token)).Scan(&userID, &expiresAt)

	if err == pgx.ErrNoRows {
		return ErrTokenExpired
	}
	if err != nil {
		return fmt.Errorf("query token: %w", err)
	}

	if time.Now().UTC().After(expiresAt) {
		return ErrTokenExpired
	}

	// Hash new password
	hash, err := hashPassword(password)
	if err != nil {
		return fmt.Errorf("hash password: %w", err)
	}

	// Update password and invalidate all sessions
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback(ctx)

	_, err = tx.Exec(ctx, `
		UPDATE users SET password_hash = $1, updated_at = NOW() WHERE id = $2::uuid
	`, hash, userID)
	if err != nil {
		return fmt.Errorf("update password: %w", err)
	}

	_, err = tx.Exec(ctx, `
		UPDATE password_reset_tokens SET used_at = NOW() WHERE token_hash = $1::bytea
	`, hashToken(token))
	if err != nil {
		return fmt.Errorf("mark token used: %w", err)
	}

	// Revoke all sessions for user
	_, err = tx.Exec(ctx, `
		UPDATE sessions SET revoked_at = NOW() WHERE user_id = $1::uuid AND revoked_at IS NULL
	`, userID)
	if err != nil {
		return fmt.Errorf("revoke sessions: %w", err)
	}

	return tx.Commit(ctx)
}

func (s *UserService) GetUser(ctx context.Context, userID string) (*User, error) {
	return s.getUserByID(ctx, userID)
}

func (s *UserService) getUserByEmail(ctx context.Context, email string) (*User, error) {
	user := &User{}
	err := s.db.QueryRow(ctx, `
		SELECT id, email_normalized, password_hash, email_verified_at, status, created_at, updated_at
		FROM users WHERE email_normalized = $1
	`, email).Scan(
		&user.ID, &user.EmailNormalized, &user.PasswordHash,
		&user.EmailVerifiedAt, &user.Status, &user.CreatedAt, &user.UpdatedAt,
	)
	if err == pgx.ErrNoRows {
		return nil, ErrUserNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("query user: %w", err)
	}
	user.Email = user.EmailNormalized
	return user, nil
}

func (s *UserService) getUserByID(ctx context.Context, id string) (*User, error) {
	user := &User{}
	err := s.db.QueryRow(ctx, `
		SELECT id, email_normalized, password_hash, email_verified_at, status, created_at, updated_at
		FROM users WHERE id = $1::uuid
	`, id).Scan(
		&user.ID, &user.EmailNormalized, &user.PasswordHash,
		&user.EmailVerifiedAt, &user.Status, &user.CreatedAt, &user.UpdatedAt,
	)
	if err == pgx.ErrNoRows {
		return nil, ErrUserNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("query user: %w", err)
	}
	user.Email = user.EmailNormalized
	return user, nil
}

func (s *UserService) sendVerificationEmail(user *User) {
	token, _ := generateToken()
	expiresAt := time.Now().UTC().Add(s.cfg.TokenExpiry)

	_, err := s.db.Exec(context.Background(), `
		INSERT INTO email_verification_tokens (user_id, token_hash, expires_at)
		VALUES ($1, $2, $3)
	`, user.ID, hashToken(token), expiresAt)
	if err != nil {
		return
	}

	// TODO: Send actual email via SMTP
	_ = token
}

func (s *UserService) sendPasswordResetEmail(user *User, token string) {
	// TODO: Send actual email via SMTP
	_ = user
	_ = token
}

func hashPassword(password string) (string, error) {
	salt := make([]byte, saltSize)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}

	hash := argon2.IDKey([]byte(password), salt, argon2Time, argon2Memory, argon2Threads, argon2KeyLen)

	// Format: $argon2id$v=19$m=65536,t=3,p=4$salt$hash
	encoded := fmt.Sprintf("$argon2id$v=19$m=%d,t=%d,p=%d$%s$%s",
		argon2Memory, argon2Time, argon2Threads,
		base64.RawStdEncoding.EncodeToString(salt),
		base64.RawStdEncoding.EncodeToString(hash))
	return encoded, nil
}

func verifyPassword(password, hash string) bool {
	// Parse hash: $argon2id$v=19$m=65536,t=3,p=4$salt$hash
	parts := strings.Split(hash, "$")
	if len(parts) != 6 {
		return false
	}

	// Extract salt and hash
	salt, err := base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil {
		return false
	}
	expectedHash, err := base64.RawStdEncoding.DecodeString(parts[5])
	if err != nil {
		return false
	}

	// Compute hash with same parameters
	computedHash := argon2.IDKey([]byte(password), salt, argon2Time, argon2Memory, argon2Threads, uint32(len(expectedHash)))

	// Constant-time comparison
	return subtleConstantTimeCompare(computedHash, expectedHash)
}

func subtleConstantTimeCompare(a, b []byte) bool {
	if len(a) != len(b) {
		return false
	}
	var result byte
	for i := range a {
		result |= a[i] ^ b[i]
	}
	return result == 0
}

func generateToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

func hashToken(token string) string {
	h := sha256.New()
	h.Write([]byte(token))
	return hex.EncodeToString(h.Sum(nil))
}