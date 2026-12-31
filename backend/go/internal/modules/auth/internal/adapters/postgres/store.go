package postgres

import (
	"context"
	"errors"

	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/shared/apperror"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Store struct{ Pool *pgxpool.Pool }

func (s Store) Credential(ctx context.Context, email string) (uuid.UUID, string, error) {
	var id uuid.UUID
	var hash string
	err := s.Pool.QueryRow(ctx, "SELECT user_id,password_hash FROM auth.credentials WHERE email_normalized=$1 AND email_verified_at IS NOT NULL", email).Scan(&id, &hash)
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, "", nil
	}
	return id, hash, apperror.Wrap(err, apperror.CodeDependencyUnavailable)
}

func (s Store) Email(ctx context.Context, id uuid.UUID) (string, error) {
	var email string
	err := s.Pool.QueryRow(ctx, "SELECT email_normalized FROM auth.credentials WHERE user_id=$1 AND email_verified_at IS NOT NULL", id).Scan(&email)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", apperror.ErrUnauthenticated
	}
	return email, apperror.Wrap(err, apperror.CodeDependencyUnavailable)
}
