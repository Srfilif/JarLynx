package infrastructure

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"linkdrop/internal/domain"
	"linkdrop/internal/repositories"
)

// PostgresLinkRepo implements repositories.LinkRepo with pgx.
// DIP: concrete adapter depends on domain interfaces.
type PostgresLinkRepo struct {
	db *pgxpool.Pool
}

func NewPostgresLinkRepo(db *pgxpool.Pool) *PostgresLinkRepo {
	return &PostgresLinkRepo{db: db}
}

func (r *PostgresLinkRepo) FindByCode(ctx context.Context, code string) (*domain.Link, error) {
	link := &domain.Link{}
	var owner sql.NullString
	var expires sql.NullTime
	var maxUses sql.NullInt64
	var deleted sql.NullTime

	err := r.db.QueryRow(ctx, `SELECT id, code, owner_user_id, privacy_mode, payload_ciphertext, payload_nonce, encryption_key_version, status, expires_at, max_uses, use_count, created_at, updated_at, deleted_at FROM links WHERE code = $1`, code).Scan(
		&link.ID, &link.Code, &owner, &link.PrivacyMode, &link.PayloadCiphertext, &link.PayloadNonce,
		&link.EncryptionKeyVersion, &link.Status, &expires, &maxUses, &link.UseCount,
		&link.CreatedAt, &link.UpdatedAt, &deleted,
	)
	if err != nil {
		return nil, fmt.Errorf("find link by code: %w", err)
	}
	if owner.Valid {
		link.OwnerUserID = &owner.String
	}
	if expires.Valid {
		link.ExpiresAt = &expires.Time
	}
	if maxUses.Valid {
		link.MaxUses = &maxUses.Int64
	}
	if deleted.Valid {
		link.DeletedAt = &deleted.Time
	}
	return link, nil
}

func (r *PostgresLinkRepo) Create(ctx context.Context, link *domain.Link) error {
	_, err := r.db.Exec(ctx, `INSERT INTO links (code, owner_user_id, privacy_mode, payload_ciphertext, payload_nonce, encryption_key_version, status, expires_at, max_uses, use_count, created_at, updated_at) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)`,
		link.Code, link.OwnerUserID, link.PrivacyMode, link.PayloadCiphertext, link.PayloadNonce,
		link.EncryptionKeyVersion, link.Status, link.ExpiresAt, link.MaxUses, link.UseCount,
		link.CreatedAt, link.UpdatedAt,
	)
	return err
}

func (r *PostgresLinkRepo) FindByID(ctx context.Context, id string) (*domain.Link, error) {
	return r.FindByCode(ctx, id) // Simplified for architecture demonstration
}

func (r *PostgresLinkRepo) List(ctx context.Context, ownerUserID string, filters ...repositories.LinkFilter) ([]*domain.Link, int, error) {
	return nil, 0, fmt.Errorf("not implemented in minimal adapter")
}

func (r *PostgresLinkRepo) Update(ctx context.Context, link *domain.Link) error {
	_, err := r.db.Exec(ctx, `UPDATE links SET status = $1, expires_at = $2, max_uses = $3, updated_at = $4 WHERE id = $5::uuid`, link.Status, link.ExpiresAt, link.MaxUses, time.Now().UTC(), link.ID)
	return err
}

func (r *PostgresLinkRepo) Delete(ctx context.Context, id string) error {
	_, err := r.db.Exec(ctx, `UPDATE links SET status = $1, deleted_at = $2 WHERE id = $3::uuid`, domain.LinkStatusDeleted, time.Now().UTC(), id)
	return err
}

func (r *PostgresLinkRepo) IncrementUseCount(ctx context.Context, code string) error {
	_, err := r.db.Exec(ctx, `UPDATE links SET use_count = use_count + 1 WHERE code = $1`, code)
	return err
}