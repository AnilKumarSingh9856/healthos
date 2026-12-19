package main

import (
	"context"
	"errors"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
	_ "time/tzdata"

	identityhttp "github.com/AnilKumarSingh9856/healthos/backend/go/internal/domains/identity/adapters/http"
	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/domains/identity/adapters/identityprovider"
	identitypg "github.com/AnilKumarSingh9856/healthos/backend/go/internal/domains/identity/adapters/postgres"
	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/domains/identity/application"

	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/platform/config"
	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/platform/database"
	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/platform/httpserver"
	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/platform/observability/logging"
)

func main() {
	os.Exit(run())
}

// Return to main before exiting so deferred pool and signal cleanup runs on failures.
func run() int {
	if len(os.Args) == 2 && os.Args[1] == "healthcheck" {
		client := &http.Client{
			Timeout:       2 * time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		}
		res, err := client.Get("http://127.0.0.1:8080/healthz")
		if err != nil {
			return 1
		}
		_ = res.Body.Close()
		if res.StatusCode != http.StatusOK {
			return 1
		}
		return 0
	}
	cfg, err := config.Load()
	if err != nil {
		_, _ = os.Stderr.WriteString("configuration invalid\n")
		return 1
	}
	logger, err := logging.New(os.Stdout, cfg.Log.Level, "api")
	if err != nil {
		_, _ = os.Stderr.WriteString("logger configuration invalid\n")
		return 1
	}
	if len(os.Args) == 2 && os.Args[1] == "identity-cleanup" {
		if !cfg.Container || cfg.Environment != "development" {
			logger.Error().Msg("identity cleanup is restricted to local development containers")
			return 1
		}
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		pool, err := database.OpenLocal(ctx, "control", cfg.Container)
		if err != nil {
			logger.Error().Msg("identity cleanup database unavailable")
			return 1
		}
		defer pool.Close()
		count, err := identitypg.New(pool).PurgeOldSessions(ctx)
		if err != nil {
			logger.Error().Msg("identity cleanup failed")
			return 1
		}
		logger.Info().Int("removed_sessions", count).Msg("identity cleanup batch complete")
		return 0
	}
	if len(os.Args) != 1 {
		logger.Error().Msg("unsupported API command")
		return 1
	}
	var ready httpserver.Readiness
	var identityRoutes httpserver.RouteRegistrar
	var docsRoutes httpserver.RouteRegistrar
	if cfg.Container {
		docsRoutes, err = httpserver.DevelopmentDocs(cfg.Environment, os.DirFS("/docs"))
		if err != nil {
			logger.Error().Msg("API documentation unavailable")
			return 1
		}
		control, err := database.OpenLocal(context.Background(), "control", cfg.Container)
		if err != nil {
			reason := "pool_initialization"
			switch {
			case errors.Is(err, database.ErrUnsupportedLocalConfig):
				reason = "unsupported_local_config"
			case errors.Is(err, database.ErrCredentialUnavailable):
				reason = "credential_unavailable"
			case errors.Is(err, database.ErrInvalidPoolConfig):
				reason = "invalid_pool_config"
			}
			logger.Error().Str("reason", reason).Msg("control database configuration failed")
			return 1
		}
		defer control.Close()
		tenant, err := database.OpenLocal(context.Background(), "tenant", cfg.Container)
		if err != nil {
			logger.Error().Msg("tenant database configuration failed")
			return 1
		}
		defer tenant.Close()
		ready = func(ctx context.Context) error { return database.Check(ctx, control, tenant) }
		if cfg.OIDC.Issuer != "" {
			repo := identitypg.New(control)
			transport := http.DefaultTransport.(*http.Transport).Clone()
			if cfg.Environment == "development" {
				transport.DialContext = func(ctx context.Context, network, address string) (net.Conn, error) {
					if address == "localhost:18081" {
						address = "zitadel-proxy:8080"
					}
					return (&net.Dialer{Timeout: 5 * time.Second, KeepAlive: 30 * time.Second}).DialContext(ctx, network, address)
				}
			}
			onIdentityFailure := func(ctx context.Context, stage string) {
				event := logger.Error().Str("stage", stage)
				if requestID := httpserver.RequestID(ctx); requestID != "" {
					event = event.Str("request_id", requestID)
				}
				event.Msg("identity operation failed")
			}
			oidcClient, err := identityprovider.NewWithObserver(context.Background(), identityprovider.OIDCConfig{Issuer: cfg.OIDC.Issuer, ClientID: cfg.OIDC.ClientID, RedirectURL: cfg.OIDC.RedirectURL}, repo, &http.Client{Transport: transport, Timeout: 5 * time.Second}, onIdentityFailure)
			if err != nil {
				logger.Error().Msg("OIDC configuration failed")
				return 1
			}
			service := application.NewService(repo, repo, repo, time.Duration(cfg.OIDC.SessionHours)*time.Hour)
			identityHandler, err := identityhttp.New(service, oidcClient, cfg.OIDC.RedirectURL, cfg.Environment != "development", onIdentityFailure)
			if err != nil {
				logger.Error().Msg("identity HTTP configuration failed")
				return 1
			}
			identityRoutes = identityHandler.RegisterRoutes
		}
	}
	handler := httpserver.NewWithPanicObserver(ready, func(ctx context.Context) {
		logger.Error().Str("request_id", httpserver.RequestID(ctx)).Msg("HTTP handler panic")
	}, identityRoutes, docsRoutes)
	srv := &http.Server{Addr: cfg.HTTP.Address, Handler: handler, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 10 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 32 << 10}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	done := make(chan error, 1)
	go func() { done <- srv.ListenAndServe() }()
	logger.Info().Str("address", cfg.HTTP.Address).Msg("api starting")
	select {
	case err := <-done:
		if !errors.Is(err, http.ErrServerClosed) {
			logger.Error().Msg("api failed")
			return 1
		}
	case <-ctx.Done():
		shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := srv.Shutdown(shutdown); err != nil {
			logger.Error().Msg("api shutdown failed")
			return 1
		}
		logger.Info().Msg("api stopped")
	}
	return 0
}
