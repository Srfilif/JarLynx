package links

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"fmt"
	"math/big"
	"net/url"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"linkdrop/internal/crypto"
	"linkdrop/internal/platform"
)

var (
	ErrInvalidURL          = errors.New("invalid URL")
	ErrInvalidScheme       = errors.New("URL scheme not allowed")
	ErrInvalidAlias        = errors.New("invalid alias format")
	ErrAliasExists         = errors.New("alias already in use")
	ErrLinkNotFound        = errors.New("link not found")
	ErrLinkExpired         = errors.New("link expired")
	ErrLinkDisabled        = errors.New("link disabled")
	ErrMaxUsesExceeded     = errors.New("maximum uses exceeded")
	ErrUnauthorized        = errors.New("unauthorized")
	ErrInvalidPrivacyMode  = errors.New("invalid privacy mode")
	ErrE2EEPayloadRequired = errors.New("E2EE payload required for private links")
)

const (
	LinkStatusActive   = "active"
	LinkStatusDisabled = "disabled"
	LinkStatusExpired  = "expired"
	LinkStatusDeleted  = "deleted"
)

type PrivacyMode string

const (
	PrivacyModeQuick PrivacyMode = "quick"
	PrivacyModeE2EE  PrivacyMode = "e2ee"
)

type Link struct {
	ID                   string
	Code                 string
	OwnerUserID          *string
	PrivacyMode          PrivacyMode
	PayloadCiphertext    []byte
	PayloadNonce         []byte
	EncryptionKeyVersion string
	Status               string
	ExpiresAt            *time.Time
	MaxUses              *int64
	UseCount             int64
	CreatedAt            time.Time
	UpdatedAt            time.Time
	DeletedAt            *time.Time
}

type CreateLinkRequest struct {
	PrivacyMode PrivacyMode
	Alias       string
	Payload     any // QuickLinkPayload or E2EELinkPayload
	ExpiresAt   *time.Time
	MaxUses     *int64
}

type QuickLinkPayload struct {
	Destination string `json:"destination"`
}

type E2EELinkPayload struct {
	Ciphertext     string `json:"ciphertext"`
	Nonce          string `json:"nonce"`
	FormatVersion  int    `json:"format_version"`
}

type LinkService struct {
	db          *pgxpool.Pool
	cfg         *platform.Config
	quickLinkKey []byte
	keyVersion   string
}

func NewService(db *pgxpool.Pool, cfg *platform.Config) *LinkService {
	return &LinkService{
		db:            db,
		cfg:           cfg,
		quickLinkKey:  cfg.QuickLinkEncryptionKey,
		keyVersion:    cfg.QuickLinkKeyVersion,
	}
}

func (s *LinkService) Create(ctx context.Context, ownerUserID *string, req CreateLinkRequest) (*Link, error) {
	// Validate privacy mode
	if req.PrivacyMode != PrivacyModeQuick && req.PrivacyMode != PrivacyModeE2EE {
		return nil, ErrInvalidPrivacyMode
	}

	// Validate and generate code
	code := req.Alias
	if code == "" {
		var err error
		code, err = s.generateUniqueCode(ctx)
		if err != nil {
			return nil, fmt.Errorf("generate code: %w", err)
		}
	} else {
		// Validate custom alias
		if !validAlias(code) {
			return nil, ErrInvalidAlias
		}
		// Check if alias exists
		exists, err := s.codeExists(ctx, code)
		if err != nil {
			return nil, fmt.Errorf("check alias: %w", err)
		}
		if exists {
			return nil, ErrAliasExists
		}
	}

	// Process payload based on privacy mode
	var ciphertext []byte
	nonce := []byte{}
	var keyVersion string

	switch req.PrivacyMode {
	case PrivacyModeQuick:
		payload, ok := req.Payload.(QuickLinkPayload)
		if !ok {
			return nil, errors.New("invalid payload for quick link")
		}
		// Validate destination URL
		if err := validateDestinationURL(payload.Destination); err != nil {
			return nil, err
		}
		// Encrypt destination
		ct, err := crypto.EncryptWithKeyVersion(s.quickLinkKey, s.keyVersion, []byte(payload.Destination))
		if err != nil {
			return nil, fmt.Errorf("encrypt destination: %w", err)
		}
		ciphertext = ct
		keyVersion = s.keyVersion

	case PrivacyModeE2EE:
		payload, ok := req.Payload.(E2EELinkPayload)
		if !ok {
			return nil, ErrE2EEPayloadRequired
		}
		// Decode client-provided ciphertext and nonce
		ct, err := crypto.DecodeBase64(payload.Ciphertext)
		if err != nil {
			return nil, fmt.Errorf("decode ciphertext: %w", err)
		}
		n, err := crypto.DecodeBase64(payload.Nonce)
		if err != nil {
			return nil, fmt.Errorf("decode nonce: %w", err)
		}
		if len(n) != crypto.NonceSize {
			return nil, fmt.Errorf("invalid nonce size: expected %d, got %d", crypto.NonceSize, len(n))
		}
		if payload.FormatVersion != 1 {
			return nil, fmt.Errorf("unsupported format version: %d", payload.FormatVersion)
		}
		ciphertext = ct
		nonce = n
		keyVersion = "client" // Client-managed key
	}

	now := time.Now().UTC()
	link := &Link{
		Code:                 code,
		OwnerUserID:          ownerUserID,
		PrivacyMode:          req.PrivacyMode,
		PayloadCiphertext:    ciphertext,
		PayloadNonce:         nonce,
		EncryptionKeyVersion: keyVersion,
		Status:               LinkStatusActive,
		ExpiresAt:            req.ExpiresAt,
		MaxUses:              req.MaxUses,
		UseCount:             0,
		CreatedAt:            now,
		UpdatedAt:            now,
	}

	err := s.db.QueryRow(ctx, `
		INSERT INTO links (code, owner_user_id, privacy_mode, payload_ciphertext, payload_nonce,
			encryption_key_version, status, expires_at, max_uses, use_count, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)
		RETURNING id
	`, link.Code, link.OwnerUserID, link.PrivacyMode, link.PayloadCiphertext, link.PayloadNonce,
		link.EncryptionKeyVersion, link.Status, link.ExpiresAt, link.MaxUses, link.UseCount,
		link.CreatedAt, link.UpdatedAt).Scan(&link.ID)

	if err != nil {
		// Check for unique constraint violation
		if isUniqueViolation(err) {
			return nil, ErrAliasExists
		}
		return nil, fmt.Errorf("insert link: %w", err)
	}

	return link, nil
}

func (s *LinkService) GetByCode(ctx context.Context, code string) (*Link, error) {
	link := &Link{}
	var ownerID sql.NullString
	var expiresAt sql.NullTime
	var maxUses sql.NullInt64
	var deletedAt sql.NullTime

	err := s.db.QueryRow(ctx, `
		SELECT id, code, owner_user_id, privacy_mode, payload_ciphertext, payload_nonce,
			encryption_key_version, status, expires_at, max_uses, use_count, created_at, updated_at, deleted_at
		FROM links WHERE code = $1
	`, code).Scan(
		&link.ID, &link.Code, &ownerID, &link.PrivacyMode, &link.PayloadCiphertext, &link.PayloadNonce,
		&link.EncryptionKeyVersion, &link.Status, &expiresAt, &maxUses, &link.UseCount,
		&link.CreatedAt, &link.UpdatedAt, &deletedAt,
	)

	if err == pgx.ErrNoRows {
		return nil, ErrLinkNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("query link: %w", err)
	}

	if ownerID.Valid {
		link.OwnerUserID = &ownerID.String
	}
	if expiresAt.Valid {
		link.ExpiresAt = &expiresAt.Time
	}
	if maxUses.Valid {
		link.MaxUses = &maxUses.Int64
	}
	if deletedAt.Valid {
		link.DeletedAt = &deletedAt.Time
	}

	return link, nil
}

func (s *LinkService) GetByID(ctx context.Context, id string) (*Link, error) {
	if !validUUID(id) {
		return nil, ErrLinkNotFound
	}
	link := &Link{}
	var ownerID sql.NullString
	var expiresAt sql.NullTime
	var maxUses sql.NullInt64
	var deletedAt sql.NullTime

	err := s.db.QueryRow(ctx, `
		SELECT id, code, owner_user_id, privacy_mode, payload_ciphertext, payload_nonce,
			encryption_key_version, status, expires_at, max_uses, use_count, created_at, updated_at, deleted_at
		FROM links WHERE id = $1::uuid
	`, id).Scan(
		&link.ID, &link.Code, &ownerID, &link.PrivacyMode, &link.PayloadCiphertext, &link.PayloadNonce,
		&link.EncryptionKeyVersion, &link.Status, &expiresAt, &maxUses, &link.UseCount,
		&link.CreatedAt, &link.UpdatedAt, &deletedAt,
	)

	if err == pgx.ErrNoRows {
		return nil, ErrLinkNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("query link: %w", err)
	}

	if ownerID.Valid {
		link.OwnerUserID = &ownerID.String
	}
	if expiresAt.Valid {
		link.ExpiresAt = &expiresAt.Time
	}
	if maxUses.Valid {
		link.MaxUses = &maxUses.Int64
	}
	if deletedAt.Valid {
		link.DeletedAt = &deletedAt.Time
	}

	return link, nil
}

func (s *LinkService) List(ctx context.Context, ownerUserID string, page, perPage int, status, privacyMode string) ([]*Link, int, error) {
	// Build query
	where := "WHERE owner_user_id = $1::uuid AND deleted_at IS NULL"
	args := []any{ownerUserID}
	argIdx := 2

	if status != "" {
		where += fmt.Sprintf(" AND status = $%d", argIdx)
		args = append(args, status)
		argIdx++
	}
	if privacyMode != "" {
		where += fmt.Sprintf(" AND privacy_mode = $%d", argIdx)
		args = append(args, privacyMode)
		argIdx++
	}

	// Count total
	var total int
	countQuery := fmt.Sprintf("SELECT COUNT(*) FROM links %s", where)
	err := s.db.QueryRow(ctx, countQuery, args...).Scan(&total)
	if err != nil {
		return nil, 0, fmt.Errorf("count links: %w", err)
	}

	// Get links
	offset := (page - 1) * perPage
	query := fmt.Sprintf(`
		SELECT id, code, owner_user_id, privacy_mode, payload_ciphertext, payload_nonce,
			encryption_key_version, status, expires_at, max_uses, use_count, created_at, updated_at, deleted_at
		FROM links %s
		ORDER BY created_at DESC
		LIMIT $%d OFFSET $%d
	`, where, argIdx, argIdx+1)
	args = append(args, perPage, offset)

	rows, err := s.db.Query(ctx, query, args...)
	if err != nil {
		return nil, 0, fmt.Errorf("query links: %w", err)
	}
	defer rows.Close()

	links := make([]*Link, 0, perPage)
	for rows.Next() {
		link := &Link{}
		var ownerID sql.NullString
		var expiresAt sql.NullTime
		var maxUses sql.NullInt64
		var deletedAt sql.NullTime

		err := rows.Scan(
			&link.ID, &link.Code, &ownerID, &link.PrivacyMode, &link.PayloadCiphertext, &link.PayloadNonce,
			&link.EncryptionKeyVersion, &link.Status, &expiresAt, &maxUses, &link.UseCount,
			&link.CreatedAt, &link.UpdatedAt, &deletedAt,
		)
		if err != nil {
			return nil, 0, fmt.Errorf("scan link: %w", err)
		}

		if ownerID.Valid {
			link.OwnerUserID = &ownerID.String
		}
		if expiresAt.Valid {
			link.ExpiresAt = &expiresAt.Time
		}
		if maxUses.Valid {
			link.MaxUses = &maxUses.Int64
		}
		if deletedAt.Valid {
			link.DeletedAt = &deletedAt.Time
		}

		links = append(links, link)
	}

	return links, total, nil
}

func (s *LinkService) Update(ctx context.Context, id, userID string, req UpdateLinkRequest) (*Link, error) {
	link, err := s.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}

	// Check ownership
	if link.OwnerUserID == nil || *link.OwnerUserID != userID {
		return nil, ErrUnauthorized
	}

	// Build update query dynamically
	setParts := []string{"updated_at = NOW()"}
	args := []any{}
	argIdx := 1

	if req.Status != "" {
		if req.Status != LinkStatusActive && req.Status != LinkStatusDisabled {
			return nil, errors.New("invalid status")
		}
		setParts = append(setParts, fmt.Sprintf("status = $%d", argIdx))
		args = append(args, req.Status)
		argIdx++
	}

	if req.ExpiresAt != nil {
		setParts = append(setParts, fmt.Sprintf("expires_at = $%d", argIdx))
		args = append(args, req.ExpiresAt)
		argIdx++
	}

	if req.MaxUses != nil {
		setParts = append(setParts, fmt.Sprintf("max_uses = $%d", argIdx))
		args = append(args, req.MaxUses)
		argIdx++
	}

	if req.Payload != nil {
		// Validate payload matches privacy mode
		switch link.PrivacyMode {
		case PrivacyModeQuick:
			payload, ok := req.Payload.(QuickLinkPayload)
			if !ok {
				return nil, errors.New("invalid payload for quick link")
			}
			if err := validateDestinationURL(payload.Destination); err != nil {
				return nil, err
			}
			ct, err := crypto.EncryptWithKeyVersion(s.quickLinkKey, s.keyVersion, []byte(payload.Destination))
			if err != nil {
				return nil, fmt.Errorf("encrypt destination: %w", err)
			}
			setParts = append(setParts, fmt.Sprintf("payload_ciphertext = $%d, encryption_key_version = $%d", argIdx, argIdx+1))
			args = append(args, ct, s.keyVersion)
			argIdx += 2
		case PrivacyModeE2EE:
			payload, ok := req.Payload.(E2EELinkPayload)
			if !ok {
				return nil, ErrE2EEPayloadRequired
			}
			ct, err := crypto.DecodeBase64(payload.Ciphertext)
			if err != nil {
				return nil, fmt.Errorf("decode ciphertext: %w", err)
			}
			n, err := crypto.DecodeBase64(payload.Nonce)
			if err != nil {
				return nil, fmt.Errorf("decode nonce: %w", err)
			}
			setParts = append(setParts, fmt.Sprintf("payload_ciphertext = $%d, payload_nonce = $%d", argIdx, argIdx+1))
			args = append(args, ct, n)
			argIdx += 2
		}
	}

	if len(setParts) == 1 { // Only updated_at
		return link, nil
	}

	args = append(args, id)
	query := fmt.Sprintf("UPDATE links SET %s WHERE id = $%d::uuid", strings.Join(setParts, ", "), argIdx)

	_, err = s.db.Exec(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("update link: %w", err)
	}

	return s.GetByID(ctx, id)
}

func (s *LinkService) Delete(ctx context.Context, id, userID string) error {
	link, err := s.GetByID(ctx, id)
	if err != nil {
		return err
	}

	if link.OwnerUserID == nil || *link.OwnerUserID != userID {
		return ErrUnauthorized
	}

	_, err = s.db.Exec(ctx, `UPDATE links SET deleted_at = NOW(), status = $1 WHERE id = $2::uuid`, LinkStatusDeleted, id)
	return err
}

func (s *LinkService) Disable(ctx context.Context, id, userID string) (*Link, error) {
	return s.Update(ctx, id, userID, UpdateLinkRequest{Status: LinkStatusDisabled})
}

func (s *LinkService) Enable(ctx context.Context, id, userID string) (*Link, error) {
	return s.Update(ctx, id, userID, UpdateLinkRequest{Status: LinkStatusActive})
}

func (s *LinkService) IncrementUseCount(ctx context.Context, code string) error {
	_, err := s.db.Exec(ctx, `
		UPDATE links SET use_count = use_count + 1 WHERE code = $1
	`, code)
	return err
}

func (s *LinkService) GetStats(ctx context.Context, id, userID string) (*LinkStats, error) {
	link, err := s.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}

	if link.OwnerUserID == nil || *link.OwnerUserID != userID {
		return nil, ErrUnauthorized
	}

	// Get daily stats for last 30 days
	rows, err := s.db.Query(ctx, `
		SELECT day, click_count FROM link_daily_stats
		WHERE link_id = $1::uuid AND day >= CURRENT_DATE - INTERVAL '30 days'
		ORDER BY day DESC
	`, id)
	if err != nil {
		return nil, fmt.Errorf("query stats: %w", err)
	}
	defer rows.Close()

	daily := make([]DailyStat, 0)
	for rows.Next() {
		var ds DailyStat
		if err := rows.Scan(&ds.Day, &ds.Clicks); err != nil {
			return nil, err
		}
		daily = append(daily, ds)
	}

	return &LinkStats{
		LinkID:      id,
		TotalClicks: link.UseCount,
		DailyStats:  daily,
	}, nil
}

func (s *LinkService) GetCiphertext(ctx context.Context, code string) (*CiphertextResponse, error) {
	link, err := s.GetByCode(ctx, code)
	if err != nil {
		return nil, err
	}

	if link.PrivacyMode != PrivacyModeE2EE {
		return nil, errors.New("not an E2EE link")
	}

	if link.Status != LinkStatusActive {
		return nil, ErrLinkDisabled
	}

	if link.ExpiresAt != nil && time.Now().UTC().After(*link.ExpiresAt) {
		return nil, ErrLinkExpired
	}

	if link.MaxUses != nil && link.UseCount >= *link.MaxUses {
		return nil, ErrMaxUsesExceeded
	}

	return &CiphertextResponse{
		Code:             link.Code,
		Ciphertext:       crypto.EncodeBase64(link.PayloadCiphertext),
		Nonce:            crypto.EncodeBase64(link.PayloadNonce),
		FormatVersion:    1,
		PrivacyMode:      link.PrivacyMode,
		ExpiresAt:        link.ExpiresAt,
		MaxUses:          link.MaxUses,
		UseCount:         link.UseCount,
	}, nil
}

func (s *LinkService) generateUniqueCode(ctx context.Context) (string, error) {
	const maxRetries = 10
	for i := 0; i < maxRetries; i++ {
		code, err := generateRandomCode(10)
		if err != nil {
			return "", err
		}
		exists, err := s.codeExists(ctx, code)
		if err != nil {
			return "", err
		}
		if !exists {
			return code, nil
		}
	}
	return "", errors.New("failed to generate unique code after retries")
}

func (s *LinkService) codeExists(ctx context.Context, code string) (bool, error) {
	var exists bool
	err := s.db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM links WHERE code = $1)`, code).Scan(&exists)
	return exists, err
}

func generateRandomCode(length int) (string, error) {
	const charset = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"
	b := make([]byte, length)
	for i := range b {
		idx, err := rand.Int(rand.Reader, big.NewInt(int64(len(charset))))
		if err != nil {
			return "", err
		}
		b[i] = charset[idx.Int64()]
	}
	return string(b), nil
}

func validAlias(alias string) bool {
	if len(alias) < 3 || len(alias) > 32 {
		return false
	}
	for _, c := range alias {
		if !((c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '-' || c == '_') {
			return false
		}
	}
	return true
}

func validateDestinationURL(rawURL string) error {
	u, err := url.Parse(rawURL)
	if err != nil {
		return ErrInvalidURL
	}
	if u.Scheme != "https" && u.Scheme != "http" {
		return ErrInvalidScheme
	}
	if u.Host == "" {
		return ErrInvalidURL
	}
	// Block dangerous schemes
	dangerous := []string{"javascript:", "data:", "file:", "ftp:", "mailto:", "tel:"}
	lower := strings.ToLower(rawURL)
	for _, d := range dangerous {
		if strings.HasPrefix(lower, d) {
			return ErrInvalidScheme
		}
	}
	return nil
}

func isUniqueViolation(err error) bool {
	// Check for PostgreSQL unique violation error code 23505
	return strings.Contains(err.Error(), "duplicate key") || strings.Contains(err.Error(), "23505")
}

func validUUID(id string) bool {
	if len(id) != 36 {
		return false
	}
	for i, c := range id {
		switch {
		case i == 8 || i == 13 || i == 18 || i == 23:
			if c != '-' {
				return false
			}
		case (c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F'):
		default:
			return false
		}
	}
	return true
}

type UpdateLinkRequest struct {
	Status    string
	ExpiresAt *time.Time
	MaxUses   *int64
	Payload   any
}

type LinkStats struct {
	LinkID      string
	TotalClicks int64
	DailyStats  []DailyStat
}

type DailyStat struct {
	Day    time.Time
	Clicks int64
}

type CiphertextResponse struct {
	Code          string     `json:"code"`
	Ciphertext    string     `json:"ciphertext"`
	Nonce         string     `json:"nonce"`
	FormatVersion int        `json:"format_version"`
	PrivacyMode   PrivacyMode `json:"privacy_mode"`
	ExpiresAt     *time.Time `json:"expires_at,omitempty"`
	MaxUses       *int64     `json:"max_uses,omitempty"`
	UseCount      int64      `json:"use_count"`
}