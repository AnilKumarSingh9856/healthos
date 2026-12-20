package main

import (
	"context"
	"errors"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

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
	if len(os.Args) != 1 {
		logger.Error().Msg("unsupported API command")
		return 1
	}
	var ready httpserver.Readiness
	if cfg.Container {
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

	}
	handler := httpserver.NewWithPanicObserver(ready, func(ctx context.Context) {
		logger.Error().Str("request_id", httpserver.RequestID(ctx)).Msg("HTTP handler panic")
	})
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
