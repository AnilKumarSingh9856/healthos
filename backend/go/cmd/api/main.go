package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/platform/database"
	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/platform/httpserver"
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
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	addr := "127.0.0.1:8080"
	if os.Getenv("HEALTHOS_CONTAINER") == "1" {
		addr = ":8080"
	}
	var ready httpserver.Readiness
	if os.Getenv("HEALTHOS_CONTAINER") == "1" {
		control, err := database.OpenLocal(context.Background(), "control")
		if err != nil {
			logger.Error("control database configuration failed")
			os.Exit(1)
		}
		defer control.Close()
		tenant, err := database.OpenLocal(context.Background(), "tenant")
		if err != nil {
			logger.Error("tenant database configuration failed")
			os.Exit(1)
		}
		defer tenant.Close()
		ready = func(ctx context.Context) error { return database.Check(ctx, control, tenant) }
	}
	srv := &http.Server{Addr: addr, Handler: httpserver.New(ready), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 10 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 32 << 10}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	done := make(chan error, 1)
	go func() { done <- srv.ListenAndServe() }()
	logger.Info("api starting", "address", addr)
	select {
	case err := <-done:
		if !errors.Is(err, http.ErrServerClosed) {
			logger.Error("api failed", "error", err)
			os.Exit(1)
		}
	case <-ctx.Done():
		shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := srv.Shutdown(shutdown); err != nil {
			logger.Error("shutdown failed", "error", err)
			os.Exit(1)
		}
		logger.Info("api stopped")
	}
}
