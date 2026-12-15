package application

import (
	"context"
	"time"

	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/domains/identity/domain"
	"github.com/google/uuid"
)

type IdentityRepository interface {
	ResolveOrCreate(context.Context, domain.UserIdentity, time.Time) (domain.User, domain.UserIdentity, error)
	User(context.Context, uuid.UUID) (domain.User, error)
	UpdateUserStatus(context.Context, domain.User, int64, time.Time) (domain.User, error)
	RevokeIdentity(context.Context, uuid.UUID, uuid.UUID, time.Time) error
	SyncPhone(context.Context, uuid.UUID, uuid.UUID, domain.PhoneObservation) error
	Contacts(context.Context, uuid.UUID) ([]domain.UserContact, error)
}

type ProfileRepository interface {
	Profile(context.Context, uuid.UUID) (domain.UserProfile, error)
	UpdateProfile(context.Context, domain.UserProfile) (domain.UserProfile, error)
	UpdateEditableProfile(context.Context, uuid.UUID, ProfilePatch, time.Time) (domain.UserProfile, error)
}

type ProfilePatch struct {
	DisplayName     *string
	GivenName       *string
	MiddleName      NullableStringPatch
	FamilyName      NullableStringPatch
	PreferredName   NullableStringPatch
	Locale          *string
	Timezone        *string
	ExpectedVersion *int64
}

// NullableStringPatch distinguishes omission from an explicit JSON null.
type NullableStringPatch struct {
	Set   bool
	Value *string
}

type SessionRepository interface {
	CreateSession(context.Context, domain.ApplicationSession, [32]byte) error
	SessionByDigest(context.Context, [32]byte, time.Time) (domain.ApplicationSession, error)
	Sessions(context.Context, uuid.UUID, time.Time) ([]domain.ApplicationSession, error)
	RevokeSession(context.Context, uuid.UUID, uuid.UUID, time.Time) (bool, error)
	RevokeByDigest(context.Context, [32]byte, time.Time) error
	RevokeAllSessions(context.Context, uuid.UUID, time.Time) error
	RevokeProviderSession(context.Context, [32]byte, time.Time) error
}

type LoginTransaction struct {
	ID          string
	StateDigest [32]byte
	Nonce       string
	Verifier    string
	ReturnTo    string
	ExpiresAt   time.Time
}

type LoginTransactionRepository interface {
	CreateLoginTransaction(context.Context, LoginTransaction) error
	ConsumeLoginTransaction(context.Context, string, time.Time) (LoginTransaction, bool, error)
}

type VerifiedIdentity struct {
	Issuer        string
	Subject       string
	Email         string
	EmailVerified bool
	DisplayName   string
	GivenName     string
	FamilyName    string
	Phone         *domain.PhoneObservation
	ProviderSID   string
}
