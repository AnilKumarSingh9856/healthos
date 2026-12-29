package identity

import (
	"context"
	"time"

	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/modules/identity/internal/adapters/postgres"
	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/modules/identity/internal/domain"
	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/shared/apperror"
	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/shared/identifier"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Accounts struct{ Pool *pgxpool.Pool }

func ValidUserID(id uuid.UUID) bool { return domain.ValidUserID(id) }

// CreateIn uses the registration adapter's transaction and never commits it.
func CreateIn(ctx context.Context, tx pgx.Tx) (uuid.UUID, error) {
	public, err := identifier.NewPublicID(identifier.UserPrefix)
	if err != nil {
		return uuid.Nil, apperror.ErrInternal
	}
	u, err := domain.NewUser(public, time.Now().UTC())
	if err != nil {
		return uuid.Nil, apperror.ErrInternal
	}
	return u.ID, postgres.Insert(ctx, tx, u)
}

func (a Accounts) ActivePublicID(ctx context.Context, id uuid.UUID) (string, error) {
	if !ValidUserID(id) {
		return "", apperror.ErrUnauthenticated
	}
	u, err := postgres.Lookup(ctx, a.Pool, id)
	if err != nil {
		return "", err
	}
	if u.Status != domain.AccountActive {
		return "", apperror.ErrUnauthenticated
	}
	return u.PublicID, nil
}
