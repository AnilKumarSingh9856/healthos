package database

import (
	"context"
	"errors"
	"net/url"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var secretPattern = regexp.MustCompile("^[a-f0-9]{64}$")

var (
	ErrUnsupportedLocalConfig = errors.New("unsupported local database configuration")
	ErrCredentialUnavailable  = errors.New("database credential unavailable or invalid")
	ErrInvalidPoolConfig      = errors.New("invalid database configuration")
	ErrPoolInitialization     = errors.New("database pool initialization failed")
)

// OpenLocal is deliberately development-only. Production requires TLS and reviewed configuration.
func OpenLocal(ctx context.Context, plane string, container bool) (*pgxpool.Pool, error) {
	if !container || (plane != "control" && plane != "tenant") {
		return nil, ErrUnsupportedLocalConfig
	}
	role := plane + "_app"
	secret, err := os.ReadFile("/run/secrets/" + role)
	if err != nil || !secretPattern.MatchString(strings.TrimSpace(string(secret))) {
		return nil, ErrCredentialUnavailable
	}
	u := url.URL{Scheme: "postgres", Host: "postgres:5432", Path: "/healthos_" + plane, User: url.UserPassword(role, strings.TrimSpace(string(secret))), RawQuery: "sslmode=disable"}
	cfg, err := pgxpool.ParseConfig(u.String())
	if err != nil {
		return nil, ErrInvalidPoolConfig
	}
	cfg.MaxConns = 8
	cfg.MinConns = 0
	cfg.MaxConnLifetime = 30 * time.Minute
	cfg.MaxConnIdleTime = 5 * time.Minute
	cfg.ConnConfig.ConnectTimeout = 3 * time.Second
	cfg.ConnConfig.RuntimeParams["statement_timeout"] = "5000"
	cfg.ConnConfig.RuntimeParams["idle_in_transaction_session_timeout"] = "10000"
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, ErrPoolInitialization
	}
	return pool, nil
}

func Check(ctx context.Context, control, tenant *pgxpool.Pool) error {
	for _, p := range []*pgxpool.Pool{control, tenant} {
		if p == nil || ctx.Err() != nil || p.Ping(ctx) != nil {
			return errors.New("database unavailable")
		}
	}
	return nil
}

// InTx rolls back on callback failure or panic, and uses a bounded cleanup context.
func InTx(ctx context.Context, p *pgxpool.Pool, fn func(pgx.Tx) error) error {
	tx, err := p.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = Rollback(tx) }()
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// Rollback releases a transaction even if its original request was canceled.
// A committed or already rolled-back transaction needs no further cleanup.
func Rollback(tx pgx.Tx) error {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	err := tx.Rollback(ctx)
	if errors.Is(err, pgx.ErrTxClosed) {
		return nil
	}
	return err
}
