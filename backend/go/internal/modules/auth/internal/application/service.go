package application

import (
	"context"
	"strings"

	"github.com/google/uuid"
)

type Store interface {
	Reserve(context.Context, Challenge, Policy) (bool, error)
	Pending(context.Context, [32]byte) (string, error)
	Activate(context.Context, string, [32]byte, string) error
	Credential(context.Context, string) (uuid.UUID, string, error)
	Email(context.Context, uuid.UUID) (string, error)
}

type Passwords interface {
	Hash(context.Context, string) (string, error)
	Verify(context.Context, string, string) error
}

type Accounts interface {
	ActivePublicID(context.Context, uuid.UUID) (string, error)
}

type Issuer interface {
	Issue(uuid.UUID) (string, error)
}

type Service struct {
	Store     Store
	Delivery  Delivery
	Policy    Policy
	Passwords Passwords
	Accounts  Accounts
	Tokens    Issuer
}

func Normalize(email string) string { return strings.ToLower(strings.TrimSpace(email)) }

func (s Service) Login(ctx context.Context, email, p string) (string, error) {
	id, hash, err := s.Store.Credential(ctx, Normalize(email))
	if err != nil {
		return "", err
	}
	if err = s.Passwords.Verify(ctx, p, hash); err != nil {
		return "", err
	}
	if _, err = s.Accounts.ActivePublicID(ctx, id); err != nil {
		return "", err
	}
	return s.Tokens.Issue(id)
}

func (s Service) Me(ctx context.Context, id uuid.UUID) (string, string, error) {
	public, err := s.Accounts.ActivePublicID(ctx, id)
	if err != nil {
		return "", "", err
	}
	email, err := s.Store.Email(ctx, id)
	return public, email, err
}
