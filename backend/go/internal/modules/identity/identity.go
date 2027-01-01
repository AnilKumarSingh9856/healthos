package identity

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	transport "github.com/AnilKumarSingh9856/healthos/backend/go/internal/modules/identity/internal/adapters/http"
	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/modules/identity/internal/adapters/postgres"
	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/modules/identity/internal/application"
	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/modules/identity/internal/domain"
	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/platform/httpserver"
	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/shared/apperror"
	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/shared/identifier"
	"github.com/go-playground/validator/v10"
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

func NewProfiles(pool *pgxpool.Pool, logger *slog.Logger, validate *validator.Validate, protect func(http.Handler) http.Handler) (httpserver.RouteRegistrar, error) {
	if pool == nil || logger == nil || validate == nil || protect == nil {
		return nil, apperror.ErrInternal
	}
	service := application.ProfileService{Store: postgres.ProfileStore{Pool: pool}}
	handler := &transport.ProfileHandler{Logger: logger, Service: service, Validate: validate}
	return handler.Routes(protect), nil
}
