package app

import (
	"context"
	"errors"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/modules/auth"
	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/modules/identity"
	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/platform/config"
	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/platform/database"
	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/platform/httpserver"
	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/platform/logging"
	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/platform/validation"
)

// Run closes process resources before returning the exit status.
func Run(args []string) int {
	if len(args) == 1 && args[0] == "healthcheck" {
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
	if len(args) == 1 && args[0] == "auth-maintenance" {
		if !cfg.Container || cfg.Environment != "development" {
			logger.Error("Auth maintenance is available only in the development container")
			return 1
		}
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		pool, err := database.OpenLocal(ctx, "auth", true)
		if err != nil {
			logger.Error("Auth maintenance database configuration failed")
			return 1
		}
		defer pool.Close()
		result, err := auth.Maintain(ctx, pool)
		if err != nil {
			logger.Error("Auth maintenance failed")
			return 1
		}
		logger.Info("Auth maintenance completed",
			"recovery_challenges_removed", result.Challenges,
			"ip_buckets_removed", result.IPBuckets,
			"mailbox_messages_removed", result.MailboxMessages)
		return 0
	}
	if len(args) != 0 {
		logger.Error("unsupported API command")
		return 1
	}
	var failures auth.RecoveryFailures
	var reports <-chan time.Time
	var ready httpserver.Readiness
	var routes []httpserver.RouteRegistrar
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
			logger.Error("control database configuration failed", "reason", reason)
			return 1
		}
		defer control.Close()
		tenant, err := database.OpenLocal(context.Background(), "tenant", cfg.Container)
		if err != nil {
			logger.Error("tenant database configuration failed")
			return 1
		}
		defer tenant.Close()
		ready = func(ctx context.Context) error { return database.Check(ctx, control, tenant) }
		if cfg.Environment == "development" {
			pool, err := database.OpenLocal(context.Background(), "auth", true)
			if err != nil {
				logger.Error("auth database configuration failed")
				return 1
			}
			defer pool.Close()
			keys, err := cfg.JWT.Keys()
			if err != nil {
				logger.Error("signing configuration failed")
				return 1
			}
			validate := validation.New()
			authModule, err := auth.NewModule(&failures, auth.Policy(cfg.Verification), auth.RecoveryPolicy(cfg.Recovery), logger, pool, identity.Accounts{Pool: control}, validate, cfg.JWT.Active, keys)
			if err != nil {
				logger.Error("auth initialization failed")
				return 1
			}
			profiles, err := identity.NewProfiles(control, logger, validate, authModule.Protect)
			if err != nil {
				logger.Error("identity profile initialization failed")
				return 1
			}
			routes = []httpserver.RouteRegistrar{authModule.Routes(), profiles}
			ticker := time.NewTicker(time.Minute)
			defer ticker.Stop()
			defer failures.Flush(logger)
			reports = ticker.C
			ready = func(ctx context.Context) error { return database.Check(ctx, control, tenant, pool) }
		}
	}
	handler := httpserver.NewWithPanicObserver(ready, func(ctx context.Context) {
		logger.Error("HTTP handler panic", "request_id", httpserver.RequestID(ctx))
	}, routes...)
	srv := &http.Server{Addr: cfg.HTTP.Address, Handler: handler, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 10 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 32 << 10}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	done := make(chan error, 1)
	go func() { done <- srv.ListenAndServe() }()
	logger.Info("api starting", "address", cfg.HTTP.Address)
	for {
		select {
		case <-reports:
			failures.Flush(logger)
			continue
		case err := <-done:
			if !errors.Is(err, http.ErrServerClosed) {
				logger.Error("api failed")
				return 1
			}
		case <-ctx.Done():
			shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			if err := srv.Shutdown(shutdown); err != nil {
				logger.Error("api shutdown failed")
				return 1
			}
			logger.Info("api stopped")
		}
		return 0
	}
}
