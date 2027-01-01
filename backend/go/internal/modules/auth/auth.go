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

type RecoveryFailures = transport.RecoveryFailures

type Policy = application.Policy
type RecoveryPolicy = application.RecoveryPolicy

func New(failures *RecoveryFailures, policy Policy, recovery RecoveryPolicy, logger *slog.Logger, pool *pgxpool.Pool, accounts identity.Accounts, v *validator.Validate, active string, keys map[string][]byte) (httpserver.RouteRegistrar, error) {
	signer, err := token.New(active, keys)
	if err != nil {
		return nil, err
	}
	passwords, err := password.New()
	if err != nil {
		return nil, err
	}
	delivery := mailbox.Local{Directory: "/mailbox"}
	svc := application.Service{
		Policy: policy, Delivery: delivery, RecoveryPolicy: recovery, RecoveryDelivery: delivery,
		Store: postgres.Store{Pool: pool}, Accounts: accounts, Passwords: passwords, Tokens: signer,
	}
	h := &transport.Handler{Failures: failures, Logger: logger, Service: svc, Signer: signer, Validate: v}
	return h.Routes, nil
}
