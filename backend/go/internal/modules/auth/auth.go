package auth

import (
	"log/slog"

	transport "github.com/AnilKumarSingh9856/healthos/backend/go/internal/modules/auth/internal/adapters/http"
	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/modules/auth/internal/adapters/mailbox"
	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/modules/auth/internal/adapters/password"
	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/modules/auth/internal/adapters/postgres"
	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/modules/auth/internal/adapters/token"
	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/modules/auth/internal/application"
	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/modules/identity"
	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/platform/httpserver"
	"github.com/go-playground/validator/v10"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Policy = application.Policy

func New(policy Policy, logger *slog.Logger, pool *pgxpool.Pool, accounts identity.Accounts, v *validator.Validate, active string, keys map[string][]byte) (httpserver.RouteRegistrar, error) {
	signer, err := token.New(active, keys)
	if err != nil {
		return nil, err
	}
	svc := application.Service{Policy: policy, Delivery: mailbox.Local{Directory: "/mailbox"}, Store: postgres.Store{Pool: pool}, Accounts: accounts, Passwords: password.New(), Tokens: signer}
	h := &transport.Handler{Logger: logger, Service: svc, Signer: signer, Validate: v}
	return h.Routes, nil
}
