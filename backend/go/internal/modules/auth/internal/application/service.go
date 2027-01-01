package application

import (
	"context"
	"net/netip"
	"strings"
	"time"

	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/shared/apperror"
	"github.com/google/uuid"
)

type Store interface {
	Reserve(context.Context, Challenge, Policy) (time.Time, error)
	Pending(context.Context, [32]byte) (string, error)
	Activate(context.Context, string, [32]byte, string) error
	Credential(context.Context, string) (Credential, error)
	AccountCredential(context.Context, uuid.UUID) (string, int64, error)
	VerifiedCredential(context.Context, string) (uuid.UUID, error)
	ReserveRecovery(context.Context, RecoveryChallenge, RecoveryPolicy) (time.Time, error)
	PendingRecovery(context.Context, [32]byte) (uuid.UUID, error)
	ResetRecovery(context.Context, uuid.UUID, [32]byte, string) error
	TakeRecoveryIP(context.Context, RecoveryEndpoint, netip.Addr) (bool, error)
	CleanupRecovery(context.Context) (int64, int64, error)
}

type RecoveryPolicy struct {
	Lifetime, Cooldown time.Duration
	PerHour            int
}

type RecoveryEndpoint string

const (
	RecoveryForgotEndpoint RecoveryEndpoint = "forgot"
	RecoveryResetEndpoint  RecoveryEndpoint = "reset"
)

type Credential struct {
	UserID            uuid.UUID
	PasswordHash      string
	CredentialVersion int64
}

type RecoveryChallenge struct {
	ID     uuid.UUID
	UserID uuid.UUID
	Digest [32]byte
}

type Account struct {
	UserID            uuid.UUID
	PublicID          string
	Email             string
	CredentialVersion int64
}

type Passwords interface {
	Hash(context.Context, string) (string, error)
	Verify(context.Context, string, string) error
}

type Accounts interface {
	ActivePublicID(context.Context, uuid.UUID) (string, error)
}

type Issuer interface {
	Issue(uuid.UUID, int64) (string, error)
}

type Service struct {
	Store            Store
	Delivery         Delivery
	Policy           Policy
	RecoveryDelivery RecoveryDelivery
	RecoveryPolicy   RecoveryPolicy
	Passwords        Passwords
	Accounts         Accounts
	Tokens           Issuer
}

func Normalize(email string) string { return strings.ToLower(strings.TrimSpace(email)) }

func (s Service) Login(ctx context.Context, email, p string) (string, error) {
	credential, err := s.Store.Credential(ctx, Normalize(email))
	if err != nil {
		return "", err
	}
	if err = s.Passwords.Verify(ctx, p, credential.PasswordHash); err != nil {
		return "", err
	}
	if _, err = s.Accounts.ActivePublicID(ctx, credential.UserID); err != nil {
		return "", err
	}
	return s.Tokens.Issue(credential.UserID, credential.CredentialVersion)
}

func (s Service) Authenticate(ctx context.Context, id uuid.UUID, credentialVersion int64) (Account, error) {
	email, currentVersion, err := s.Store.AccountCredential(ctx, id)
	if err != nil {
		return Account{}, err
	}
	if credentialVersion <= 0 || currentVersion != credentialVersion {
		return Account{}, apperror.ErrUnauthenticated
	}
	public, err := s.Accounts.ActivePublicID(ctx, id)
	if err != nil {
		return Account{}, err
	}
	return Account{
		UserID:            id,
		PublicID:          public,
		Email:             email,
		CredentialVersion: currentVersion,
	}, nil
}
