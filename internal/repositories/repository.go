package repositories

import (
	"context"
	"time"

	"linkdrop/internal/domain"
)

// UserRepo interface — Dependency Inversion (SOLID-D): application depends on abstraction.
type UserRepo interface {
	Create(ctx context.Context, user *domain.User) error
	FindByEmail(ctx context.Context, emailNormalized string) (*domain.User, error)
	FindByID(ctx context.Context, id string) (*domain.User, error)
	Update(ctx context.Context, user *domain.User) error
	VerifyEmail(ctx context.Context, userID string) error
}

// SessionRepo interface.
type SessionRepo interface {
	Create(ctx context.Context, session *domain.Session) error
	FindByTokenHash(ctx context.Context, tokenHash []byte) (*domain.Session, error)
	UpdateLastSeen(ctx context.Context, sessionID string) error
	Revoke(ctx context.Context, sessionID string) error
	RevokeAllForUser(ctx context.Context, userID string) error
	Delete(ctx context.Context, sessionID string) error
}

// LinkRepo interface.
type LinkRepo interface {
	Create(ctx context.Context, link *domain.Link) error
	FindByCode(ctx context.Context, code string) (*domain.Link, error)
	FindByID(ctx context.Context, id string) (*domain.Link, error)
	List(ctx context.Context, ownerUserID string, filters ...LinkFilter) ([]*domain.Link, int, error)
	Update(ctx context.Context, link *domain.Link) error
	Delete(ctx context.Context, id string) error
	IncrementUseCount(ctx context.Context, code string) error
}

// LinkFilter is a query option for the repository — open for extension (SOLID-O).
type LinkFilter struct {
	Status       string
	PrivacyMode  string
	Page         int
	PerPage      int
}

// LinkEventRepo for analytics.
type LinkEventRepo interface {
	Record(ctx context.Context, eventType, linkID string) error
}

// LinkDailyStatsRepo for aggregated counts.
type LinkDailyStatsRepo interface {
	Increment(ctx context.Context, linkID string) error
	Get(ctx context.Context, linkID string, from time.Time) (map[string]int64, error)
}

// AbuseReportRepo.
type AbuseReportRepo interface {
	Create(ctx context.Context, category, linkCode, reporterContact, description string) error
}
