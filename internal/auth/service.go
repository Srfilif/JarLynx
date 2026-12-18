package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"net/mail"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/argon2"

	"jarlynx/internal/platform"
)

var (
	ErrInvalidEmail           = errors.New("invalid email address")
	ErrInvalidPassword        = errors.New("password must be at least 12 characters")
	ErrEmailExists            = errors.New("email already registered")
	ErrUserNotFound           = errors.New("user not found")
	ErrInvalidCredentials     = errors.New("invalid credentials")
	ErrInvalidCurrentPassword = errors.New("current password incorrect")
	ErrAccountDisabled        = errors.New("account disabled")
	ErrTokenExpired           = errors.New("token expired or invalid")
	ErrTokenUsed              = errors.New("token already used")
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
	Role            string
	Status          string
	CreatedAt       time.Time
	UpdatedAt       time.Time
}

type UserService struct {
	db     *pgxpool.Pool
	cfg    *Config
	mailer platform.Mailer
}

type Config struct {
	AppBaseURL    string
	SMTPHost      string
	SMTPPort      int
	SMTPUsername  string
	SMTPPassword  string
	SMTPFrom      string
	SMTPTLS       bool
	AdminEmail    string
	TokenExpiry   time.Duration
	RateLimitAuth int
}

func NewUserService(db *pgxpool.Pool, cfg *Config, mailer platform.Mailer) *UserService {
	if mailer == nil {
		mailer = platform.LogMailer{}
	}
	return &UserService{db: db, cfg: cfg, mailer: mailer}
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

	// Create user. El email de bootstrap (ADMIN_EMAIL) nace como admin.
	now := time.Now().UTC()
	role := "user"
	if s.cfg.AdminEmail != "" && email == s.cfg.AdminEmail {
		role = "admin"
	}
	user := &User{
		Email:           email,
		EmailNormalized: email,
		PasswordHash:    hash,
		Role:            role,
		Status:          "active",
		CreatedAt:       now,
		UpdatedAt:       now,
	}

	err = s.db.QueryRow(ctx, `
		INSERT INTO users (email_normalized, password_hash, role, status, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING id
	`, user.EmailNormalized, user.PasswordHash, user.Role, user.Status, user.CreatedAt, user.UpdatedAt).Scan(&user.ID)

	if err != nil {
		if platform.IsUniqueViolation(err) {
			return nil, ErrEmailExists
		}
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
		return nil, ErrAccountDisabled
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

// CreateAbuseReport guarda un reporte de abuso. El código del enlace se
// resuelve a su ID si existe; si no, link_id queda NULL (el reporte se
// conserva igualmente para revisión manual). Devuelve el ID del reporte.
func (s *UserService) CreateAbuseReport(ctx context.Context, category, linkCode, reporterContact, description string) (string, error) {
	var linkID *string
	var id string
	err := s.db.QueryRow(ctx, `SELECT id::text FROM links WHERE code = $1`, linkCode).Scan(&id)
	if err == nil {
		linkID = &id
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return "", fmt.Errorf("resolve reported link: %w", err)
	}

	var reportID string
	err = s.db.QueryRow(ctx, `
		INSERT INTO abuse_reports (link_id, category, reporter_contact, description, status)
		VALUES ($1, $2, $3, $4, 'received')
		RETURNING id
	`, linkID, category, reporterContact, description).Scan(&reportID)
	if err != nil {
		return "", fmt.Errorf("insert abuse report: %w", err)
	}
	return reportID, nil
}

func (s *UserService) getUserByEmail(ctx context.Context, email string) (*User, error) {
	user := &User{}
	err := s.db.QueryRow(ctx, `
		SELECT id, email_normalized, password_hash, email_verified_at, role, status, created_at, updated_at
		FROM users WHERE email_normalized = $1
	`, email).Scan(
		&user.ID, &user.EmailNormalized, &user.PasswordHash,
		&user.EmailVerifiedAt, &user.Role, &user.Status, &user.CreatedAt, &user.UpdatedAt,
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
		SELECT id, email_normalized, password_hash, email_verified_at, role, status, created_at, updated_at
		FROM users WHERE id = $1::uuid
	`, id).Scan(
		&user.ID, &user.EmailNormalized, &user.PasswordHash,
		&user.EmailVerifiedAt, &user.Role, &user.Status, &user.CreatedAt, &user.UpdatedAt,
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
		slog.Error("store verification token", "user_id", user.ID, "error", err)
		return
	}

	link := strings.TrimSuffix(s.cfg.AppBaseURL, "/") + "/verify-email?token=" + token
	body := "Welcome to JarLynx! Confirm your email address by opening this link:\n\n" +
		link + "\n\nIf you did not create this account, ignore this email.\n"
	if err := s.mailer.Send(context.Background(), user.Email, "Verify your JarLynx email", body); err != nil {
		slog.Error("send verification email", "user_id", user.ID, "error", err)
	}
}

func (s *UserService) sendPasswordResetEmail(user *User, token string) {
	link := strings.TrimSuffix(s.cfg.AppBaseURL, "/") + "/reset-password?token=" + token
	body := "We received a request to reset your JarLynx password. Open this link to choose a new one:\n\n" +
		link + "\n\nIf you did not request this, ignore this email: your password will not change.\n"
	if err := s.mailer.Send(context.Background(), user.Email, "Reset your JarLynx password", body); err != nil {
		slog.Error("send password reset email", "user_id", user.ID, "error", err)
	}
}

// ChangePassword cambia la contraseña de un usuario autenticado verificando
// la actual. Revoca todas las demás sesiones; la sesión indicada por
// currentToken se conserva.
func (s *UserService) ChangePassword(ctx context.Context, userID, currentToken, currentPassword, newPassword string) error {
	if len(newPassword) < 12 {
		return ErrInvalidPassword
	}

	user, err := s.getUserByID(ctx, userID)
	if err != nil {
		return err
	}
	if !verifyPassword(currentPassword, user.PasswordHash) {
		return ErrInvalidCurrentPassword
	}

	hash, err := hashPassword(newPassword)
	if err != nil {
		return fmt.Errorf("hash password: %w", err)
	}

	tx, err := s.db.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback(ctx)

	if _, err := tx.Exec(ctx, `
		UPDATE users SET password_hash = $1, updated_at = NOW() WHERE id = $2::uuid
	`, hash, userID); err != nil {
		return fmt.Errorf("update password: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		UPDATE sessions SET revoked_at = NOW()
		WHERE user_id = $1::uuid AND revoked_at IS NULL AND token_hash <> $2::bytea
	`, userID, hashToken(currentToken)); err != nil {
		return fmt.Errorf("revoke other sessions: %w", err)
	}
	return tx.Commit(ctx)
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
	// Los parámetros se leen del propio hash para que hashes antiguos
	// sigan verificando si cambian las constantes actuales.
	parts := strings.Split(hash, "$")
	if len(parts) != 6 || parts[1] != "argon2id" {
		return false
	}

	params := parseArgon2Params(parts[3])
	if params == nil {
		return false
	}

	salt, err := base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil {
		return false
	}
	expectedHash, err := base64.RawStdEncoding.DecodeString(parts[5])
	if err != nil || len(expectedHash) == 0 {
		return false
	}

	computedHash := argon2.IDKey([]byte(password), salt, params.time, params.memory, params.threads, uint32(len(expectedHash)))
	return subtle.ConstantTimeCompare(computedHash, expectedHash) == 1
}

type argon2Params struct {
	memory  uint32
	time    uint32
	threads uint8
}

// parseArgon2Params parsea "m=65536,t=3,p=4". Devuelve nil si es inválido
// o si los valores salen de rangos razonables (un hash manipulado no debe
// poder forzar consumo extremo de CPU/memoria al verificar).
func parseArgon2Params(s string) *argon2Params {
	const (
		maxMemory  = 1024 * 1024 // 1 GiB techo
		maxTime    = 10
		maxThreads = 16
	)
	p := &argon2Params{}
	for _, kv := range strings.Split(s, ",") {
		key, val, found := strings.Cut(kv, "=")
		if !found {
			return nil
		}
		n, err := strconv.ParseUint(val, 10, 32)
		if err != nil {
			return nil
		}
		switch key {
		case "m":
			if n == 0 || n > maxMemory {
				return nil
			}
			p.memory = uint32(n)
		case "t":
			if n == 0 || n > maxTime {
				return nil
			}
			p.time = uint32(n)
		case "p":
			if n == 0 || n > maxThreads {
				return nil
			}
			p.threads = uint8(n)
		default:
			return nil
		}
	}
	if p.memory == 0 || p.time == 0 || p.threads == 0 {
		return nil
	}
	return p
}

func generateToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

// hashToken devuelve el SHA-256 del token como bytes crudos, listos para
// guardarse en columnas BYTEA (token_hash) sin codificaciones intermedias.
func hashToken(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}
