package auth

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

var (
	ErrInvalidAbuseStatus = errors.New("invalid abuse report status")
	ErrInvalidUserStatus  = errors.New("invalid user status")
	ErrAdminTargetNotFound = errors.New("target not found")
	ErrCannotSuspendSelf  = errors.New("cannot suspend your own account")
)

// AbuseReport es un reporte tal como lo ve la consola de moderación.
type AbuseReport struct {
	ID              string     `json:"id"`
	LinkID          *string    `json:"link_id"`
	LinkCode        *string    `json:"link_code"`
	Category        string     `json:"category"`
	ReporterContact *string    `json:"reporter_contact"`
	Description     *string    `json:"description"`
	Status          string     `json:"status"`
	CreatedAt       time.Time  `json:"created_at"`
	ResolvedAt      *time.Time `json:"resolved_at"`
}

// AdminUser es el resumen de usuario para la consola de administración.
type AdminUser struct {
	ID            string    `json:"id"`
	Email         string    `json:"email"`
	Role          string    `json:"role"`
	Status        string    `json:"status"`
	EmailVerified bool      `json:"email_verified"`
	CreatedAt     time.Time `json:"created_at"`
}

var abuseStatuses = map[string]bool{
	"received": true, "investigating": true, "resolved": true, "dismissed": true,
}

func (s *UserService) ListAbuseReports(ctx context.Context, status string) ([]AbuseReport, error) {
	status = strings.TrimSpace(status)
	var rows pgx.Rows
	var err error
	args := []any{}
	statusFilter := ""
	if status != "" {
		if !abuseStatuses[status] {
			return nil, ErrInvalidAbuseStatus
		}
		statusFilter = "WHERE ar.status = $1"
		args = append(args, status)
	}
	query := `
		SELECT ar.id, ar.link_id, l.code, ar.category, ar.reporter_contact,
			ar.description, ar.status, ar.created_at, ar.resolved_at
		FROM abuse_reports ar
		LEFT JOIN links l ON l.id = ar.link_id
		` + statusFilter + `
		ORDER BY ar.created_at DESC
		LIMIT 200`
	rows, err = s.db.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list abuse reports: %w", err)
	}
	defer rows.Close()

	reports := make([]AbuseReport, 0)
	for rows.Next() {
		var r AbuseReport
		var linkID, linkCode, contact, desc sql.NullString
		var resolvedAt sql.NullTime
		if err := rows.Scan(&r.ID, &linkID, &linkCode, &r.Category, &contact, &desc, &r.Status, &r.CreatedAt, &resolvedAt); err != nil {
			return nil, fmt.Errorf("scan abuse report: %w", err)
		}
		if linkID.Valid {
			r.LinkID = &linkID.String
		}
		if linkCode.Valid {
			r.LinkCode = &linkCode.String
		}
		if contact.Valid {
			r.ReporterContact = &contact.String
		}
		if desc.Valid {
			r.Description = &desc.String
		}
		if resolvedAt.Valid {
			r.ResolvedAt = &resolvedAt.Time
		}
		reports = append(reports, r)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate abuse reports: %w", err)
	}
	return reports, nil
}

func (s *UserService) UpdateAbuseReport(ctx context.Context, id, status string) error {
	if !abuseStatuses[status] {
		return ErrInvalidAbuseStatus
	}
	tag, err := s.db.Exec(ctx, `
		UPDATE abuse_reports
		SET status = $2,
			resolved_at = CASE WHEN $2 = 'resolved' THEN NOW() ELSE resolved_at END
		WHERE id = $1::uuid
	`, id, status)
	if err != nil {
		return fmt.Errorf("update abuse report: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrAdminTargetNotFound
	}
	return nil
}

// AdminDisableLink desactiva un enlace ajeno por moderación (sin chequeo
// de propiedad: es la acción de un administrador).
func (s *UserService) AdminDisableLink(ctx context.Context, linkID string) error {
	if len(linkID) != 36 {
		return ErrAdminTargetNotFound
	}
	tag, err := s.db.Exec(ctx, `
		UPDATE links SET status = 'disabled', updated_at = NOW()
		WHERE id = $1::uuid AND deleted_at IS NULL
	`, linkID)
	if err != nil {
		return fmt.Errorf("disable link: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrAdminTargetNotFound
	}
	return nil
}

func (s *UserService) ListUsers(ctx context.Context) ([]AdminUser, error) {
	rows, err := s.db.Query(ctx, `
		SELECT id, email_normalized, role, status, email_verified_at IS NOT NULL, created_at
		FROM users
		ORDER BY created_at DESC
		LIMIT 200
	`)
	if err != nil {
		return nil, fmt.Errorf("list users: %w", err)
	}
	defer rows.Close()

	users := make([]AdminUser, 0)
	for rows.Next() {
		var u AdminUser
		if err := rows.Scan(&u.ID, &u.Email, &u.Role, &u.Status, &u.EmailVerified, &u.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan user: %w", err)
		}
		users = append(users, u)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate users: %w", err)
	}
	return users, nil
}

// SetUserStatus activa o suspende una cuenta. Al suspender se revocan sus
// sesiones. Un administrador no puede suspenderse a sí mismo.
func (s *UserService) SetUserStatus(ctx context.Context, adminID, targetID, status string) error {
	if status != "active" && status != "suspended" {
		return ErrInvalidUserStatus
	}
	if adminID == targetID && status == "suspended" {
		return ErrCannotSuspendSelf
	}

	tx, err := s.db.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback(ctx)

	tag, err := tx.Exec(ctx, `
		UPDATE users SET status = $2, updated_at = NOW() WHERE id = $1::uuid
	`, targetID, status)
	if err != nil {
		return fmt.Errorf("update user status: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrAdminTargetNotFound
	}
	if status == "suspended" {
		if _, err := tx.Exec(ctx, `
			UPDATE sessions SET revoked_at = NOW()
			WHERE user_id = $1::uuid AND revoked_at IS NULL
		`, targetID); err != nil {
			return fmt.Errorf("revoke user sessions: %w", err)
		}
	}
	return tx.Commit(ctx)
}
