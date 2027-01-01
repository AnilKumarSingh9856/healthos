package domain

import (
	"errors"
	"time"

	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/shared/audit"
	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/shared/identifier"
	"github.com/google/uuid"
)

var ErrInvalidIdentity = errors.New("invalid identity")

type AccountStatus string

const (
	AccountPending   AccountStatus = "pending"
	AccountActive    AccountStatus = "active"
	AccountSuspended AccountStatus = "suspended"
	AccountClosed    AccountStatus = "closed"
)

type User struct {
	ID             uuid.UUID
	PublicID       string
	Status         AccountStatus
	DisplayName    *string
	ProfileVersion int64
	audit.Timestamps
}

func NewUser(publicID string, now time.Time) (User, error) {
	if err := identifier.ValidatePublicID(publicID, identifier.UserPrefix); err != nil {
		return User{}, ErrInvalidIdentity
	}
	id, err := identifier.NewUUIDv7()
	if err != nil {
		return User{}, err
	}
	return User{
		ID:             id,
		PublicID:       publicID,
		Status:         AccountActive,
		ProfileVersion: 1,
		Timestamps:     audit.NewTimestamps(now),
	}, nil
}

// ValidUserID accepts both legacy UUIDv4 and newly issued UUIDv7 account keys.
func ValidUserID(id uuid.UUID) bool {
	return id.Variant() == uuid.RFC4122 && (id.Version() == 4 || id.Version() == 7)
}
