package postgres

import (
	"context"
	"errors"

	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/modules/identity/internal/domain"
	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/shared/apperror"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func Insert(ctx context.Context, tx pgx.Tx, u domain.User) error {
	_, err := tx.Exec(ctx, "INSERT INTO identity.users(id,public_id,status) VALUES ($1,$2,$3)", u.ID, u.PublicID, u.Status)
	return apperror.Wrap(err, apperror.CodeDependencyUnavailable)
}

func Lookup(ctx context.Context, p *pgxpool.Pool, id uuid.UUID) (domain.User, error) {
	var u domain.User
	err := p.QueryRow(ctx, "SELECT public_id,status FROM identity.users WHERE id=$1", id).Scan(&u.PublicID, &u.Status)
	if errors.Is(err, pgx.ErrNoRows) {
		return u, apperror.ErrUnauthenticated
	}
	return u, apperror.Wrap(err, apperror.CodeDependencyUnavailable)
}
