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
	if len(os.Args) == 2 && os.Args[1] == "healthcheck" {
		client := &http.Client{Timeout: 2 * time.Second}
		res, err := client.Get("http://127.0.0.1:8080/healthz")
		if err != nil {
			os.Exit(1)
		}
		_ = res.Body.Close()
		if res.StatusCode != http.StatusOK {
			os.Exit(1)
		}
		return
	}
	cfg, err := config.Load()
	if err != nil {
		_, _ = os.Stderr.WriteString("configuration invalid\n")
		os.Exit(1)
	}
	logger, err := logging.New(os.Stdout, cfg.Log.Level, "api")
	if err != nil {
		_, _ = os.Stderr.WriteString("logger configuration invalid\n")
		os.Exit(1)
	}
	var ready httpserver.Readiness
	if cfg.Container {
		control, err := database.OpenLocal(context.Background(), "control", cfg.Container)
		if err != nil {
			logger.Error().Msg("control database configuration failed")
			os.Exit(1)
		}
		defer control.Close()
		tenant, err := database.OpenLocal(context.Background(), "tenant", cfg.Container)
		if err != nil {
			logger.Error().Msg("tenant database configuration failed")
			os.Exit(1)
		}
		defer tenant.Close()
		ready = func(ctx context.Context) error { return database.Check(ctx, control, tenant) }
	}
	srv := &http.Server{Addr: cfg.HTTP.Address, Handler: httpserver.New(ready), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 10 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 32 << 10}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	done := make(chan error, 1)
	go func() { done <- srv.ListenAndServe() }()
	logger.Info().Str("address", cfg.HTTP.Address).Msg("api starting")
	select {
	case err := <-done:
		if !errors.Is(err, http.ErrServerClosed) {
			logger.Error().Msg("api failed")
			os.Exit(1)
		}
	case <-ctx.Done():
		shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := srv.Shutdown(shutdown); err != nil {
			logger.Error().Msg("api shutdown failed")
			os.Exit(1)
		}
		logger.Info().Msg("api stopped")
	}
}
