package domain

import "time"

// User represents a registered user account. Pure domain entity — no DB knowledge.
type User struct {
	ID              string
	EmailNormalized string
	PasswordHash    string
	EmailVerifiedAt *time.Time
	Status          string
	CreatedAt       time.Time
	UpdatedAt       time.Time
}

func NewUser(id, emailNormalized, passwordHash string) *User {
	now := time.Now().UTC()
	return &User{
		ID:              id,
		EmailNormalized: emailNormalized,
		PasswordHash:    passwordHash,
		Status:          "active",
		CreatedAt:       now,
		UpdatedAt:       now,
	}
}

func (u *User) VerifyEmail() {
	u.EmailVerifiedAt = ptrToTimePtr(time.Now().UTC())
}

func (u *User) ChangeStatus(status string) {
	if status != "active" && status != "suspended" && status != "deleted" {
		panic("invalid user status")
	}
	u.Status = status
	u.UpdatedAt = time.Now().UTC()
}

// Link represents a short link. Domain entity — own business rules for state.
type Link struct {
	ID                   string
	Code                 string
	OwnerUserID          *string
	PrivacyMode          string // "quick" | "e2ee"
	PayloadCiphertext    []byte
	PayloadNonce         []byte
	EncryptionKeyVersion string
	Status               string // active, disabled, expired, deleted
	ExpiresAt            *time.Time
	MaxUses              *int64
	UseCount             int64
	CreatedAt            time.Time
	UpdatedAt            time.Time
	DeletedAt            *time.Time
}

const (
	LinkStatusActive   = "active"
	LinkStatusDisabled = "disabled"
	LinkStatusExpired  = "expired"
	LinkStatusDeleted  = "deleted"
)

func (l *Link) IsUsable() bool {
	return l.Status == LinkStatusActive && !isDeleted(l) && notExpired(l) && withinUsesLimit(l)
}

func notExpired(l *Link) bool {
	if l.ExpiresAt == nil {
		return true
	}
	return l.ExpiresAt.After(time.Now().UTC())
}

func withinUsesLimit(l *Link) bool {
	if l.MaxUses == nil {
		return true
	}
	return l.UseCount < *l.MaxUses
}

func isDeleted(l *Link) bool {
	return l.DeletedAt != nil || l.Status == LinkStatusDeleted
}

func (l *Link) Deactivate() {
	if isDeleted(l) {
		return
	}
	l.Status = LinkStatusDisabled
	l.UpdatedAt = time.Now().UTC()
}

func (l *Link) Activate() {
	if isDeleted(l) {
		return
	}
	l.Status = LinkStatusActive
	l.UpdatedAt = time.Now().UTC()
}

func (l *Link) Delete() {
	l.Status = LinkStatusDeleted
	l.DeletedAt = ptrToTimePtr(time.Now().UTC())
}

// Session represents an authentication session token. Domain entity.
type Session struct {
	ID         string
	UserID     string
	TokenHash  []byte
	CreatedAt  time.Time
	ExpiresAt  time.Time
	LastSeenAt *time.Time
	RevokedAt  *time.Time
}

func (s *Session) IsValid() bool {
	if s.RevokedAt != nil {
		return false
	}
	if s.ExpiresAt.Before(time.Now().UTC()) {
		return false
	}
	return true
}

func ptrToTimePtr(t time.Time) *time.Time { return &t }
