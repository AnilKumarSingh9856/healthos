// Package testkit contains only shared helpers for isolated synthetic tests.
package testkit

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// RequireLive skips optional local tests but fails closed in required CI suites.
func RequireLive(t testing.TB, ok bool, reason string) {
	t.Helper()
	if ok {
		return
	}
	if os.Getenv("HEALTHOS_REQUIRE_LIVE_TESTS") == "1" {
		t.Fatal(reason)
	}
	t.Skip(reason)
}

// CheckControlDSN refuses production or remote endpoints and unexpected roles.
func CheckControlDSN(t testing.TB, dsn, role string) {
	t.Helper()
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal("invalid synthetic database connection configuration")
	}
	c := cfg.ConnConfig
	if (c.Host != "localhost" && c.Host != "127.0.0.1" && c.Host != "::1") || c.Database != "healthos_control" || c.User != role {
		t.Fatal("refusing non-local or unexpected synthetic database target")
	}
	// Verify the actual connected role/database as well as the parsed settings.
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal("open synthetic database verification connection")
	}
	defer pool.Close()
	var user, database string
	if err := pool.QueryRow(ctx, "SELECT current_user,current_database()").Scan(&user, &database); err != nil || user != role || database != "healthos_control" {
		t.Fatal("synthetic database role/target verification failed")
	}
}
