package application

import (
	"context"
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/shared/apperror"
	"github.com/google/uuid"
)

type Store interface {
	Register(context.Context, string, string) error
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
	Passwords Passwords
	Accounts  Accounts
	Tokens    Issuer
}

func Normalize(email string) string { return strings.ToLower(strings.TrimSpace(email)) }

func (s Service) Register(ctx context.Context, email, p string) error {
	if utf8.RuneCountInString(p) < 15 {
		return apperror.ErrInvalidRequest
	}
	hash, err := s.Passwords.Hash(ctx, p)
	if err != nil {
		return err
	}
	err = s.Store.Register(ctx, Normalize(email), hash)
	if errors.Is(err, apperror.ErrConflict) {
		return nil
	}
	return err
}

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
