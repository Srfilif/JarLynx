package infrastructure

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"

	"linkdrop/internal/domain"
)

// PostgresUserRepo implements repositories.UserRepo with pgx.
// Dependency Inversion: infrastructure depends on domain interfaces, not vice-versa.
type PostgresUserRepo struct {
	db *pgxpool.Pool
}

func NewPostgresUserRepo(db *pgxpool.Pool) *PostgresUserRepo {
	return &PostgresUserRepo{db: db}
}

func (r *PostgresUserRepo) Create(ctx context.Context, user *domain.User) error {
	_, err := r.db.Exec(ctx, `
		INSERT INTO users (email_normalized, password_hash, status, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5) RETURNING id
	`, user.EmailNormalized, user.PasswordHash, user.Status, user.CreatedAt, user.UpdatedAt)
	return err
}

func (r *PostgresUserRepo) FindByEmail(ctx context.Context, emailNormalized string) (*domain.User, error) {
	user := &domain.User{}
	var verified sql.NullTime
	err := r.db.QueryRow(ctx, `SELECT id, email_normalized, password_hash, email_verified_at, status, created_at, updated_at FROM users WHERE email_normalized = $1`, emailNormalized).
		Scan(&user.ID, &user.EmailNormalized, &user.PasswordHash, &verified, &user.Status, &user.CreatedAt, &user.UpdatedAt)
	if err != nil {
		return nil, fmt.Errorf("find user by email: %w", err)
	}
	if verified.Valid {
		user.EmailVerifiedAt = &verified.Time
	}
	return user, nil
}

func (r *PostgresUserRepo) FindByID(ctx context.Context, id string) (*domain.User, error) {
	user := &domain.User{}
	var verified sql.NullTime
	err := r.db.QueryRow(ctx, `SELECT id, email_normalized, password_hash, email_verified_at, status, created_at, updated_at FROM users WHERE id = $1::uuid`, id).
		Scan(&user.ID, &user.EmailNormalized, &user.PasswordHash, &verified, &user.Status, &user.CreatedAt, &user.UpdatedAt)
	if err != nil {
		return nil, fmt.Errorf("find user by id: %w", err)
	}
	if verified.Valid {
		user.EmailVerifiedAt = &verified.Time
	}
	return user, nil
}

func (r *PostgresUserRepo) Update(ctx context.Context, user *domain.User) error {
	_, err := r.db.Exec(ctx, `UPDATE users SET email_verified_at = $1, status = $2, updated_at = $3 WHERE id = $4::uuid`, user.EmailVerifiedAt, user.Status, user.UpdatedAt, user.ID)
	return err
}

func (r *PostgresUserRepo) VerifyEmail(ctx context.Context, userID string) error {
	_, err := r.db.Exec(ctx, `UPDATE users SET email_verified_at = NOW() WHERE id = $1::uuid`, userID)
	return err
}