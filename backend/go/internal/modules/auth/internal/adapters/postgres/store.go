package postgres

import (
	"context"
	"errors"

	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/modules/auth/internal/application"
	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/shared/apperror"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Store struct{ Pool *pgxpool.Pool }

func (s Store) Credential(ctx context.Context, email string) (application.Credential, error) {
	var credential application.Credential
	err := s.Pool.QueryRow(ctx, `SELECT user_id,password_hash,credential_version
 FROM auth.credentials WHERE email_normalized=$1 AND email_verified_at IS NOT NULL`, email).
		Scan(&credential.UserID, &credential.PasswordHash, &credential.CredentialVersion)
	if errors.Is(err, pgx.ErrNoRows) {
		return application.Credential{}, nil
	}
	return credential, apperror.Wrap(err, apperror.CodeDependencyUnavailable)
}

func (s Store) AccountCredential(ctx context.Context, id uuid.UUID) (string, int64, error) {
	var email string
	var credentialVersion int64
	err := s.Pool.QueryRow(ctx, `SELECT email_normalized,credential_version
 FROM auth.credentials WHERE user_id=$1 AND email_verified_at IS NOT NULL`, id).
		Scan(&email, &credentialVersion)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", 0, apperror.ErrUnauthenticated
	}
	return email, credentialVersion, apperror.Wrap(err, apperror.CodeDependencyUnavailable)
}
