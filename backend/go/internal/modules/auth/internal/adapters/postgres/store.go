package postgres

import (
	"context"
	"errors"

	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/modules/identity"
	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/shared/apperror"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Store struct{ Pool *pgxpool.Pool }

func (s Store) Register(ctx context.Context, email, hash string) error {
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		id, err := identity.CreateIn(ctx, tx)
		if err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, "INSERT INTO auth.credentials(user_id,email_normalized,password_hash) VALUES ($1,$2,$3) ON CONFLICT (email_normalized) DO NOTHING", id, email, hash)
		if err == nil && tag.RowsAffected() == 0 {
			return apperror.ErrConflict
		}
		return err
	})
	if errors.Is(err, apperror.ErrConflict) {
		return apperror.ErrConflict
	}
	return apperror.Wrap(err, apperror.CodeDependencyUnavailable)
}

func (s Store) Credential(ctx context.Context, email string) (uuid.UUID, string, error) {
	var id uuid.UUID
	var hash string
	err := s.Pool.QueryRow(ctx, "SELECT user_id,password_hash FROM auth.credentials WHERE email_normalized=$1", email).Scan(&id, &hash)
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, "", nil
	}
	return id, hash, apperror.Wrap(err, apperror.CodeDependencyUnavailable)
}

func (s Store) Email(ctx context.Context, id uuid.UUID) (string, error) {
	var email string
	err := s.Pool.QueryRow(ctx, "SELECT email_normalized FROM auth.credentials WHERE user_id=$1", id).Scan(&email)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", apperror.ErrUnauthenticated
	}
	return email, apperror.Wrap(err, apperror.CodeDependencyUnavailable)
}
