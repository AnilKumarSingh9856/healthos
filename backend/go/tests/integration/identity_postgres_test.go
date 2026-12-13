package integration

import (
	"context"
	"crypto/sha256"
	"errors"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/domains/identity/application"
	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/domains/identity/adapters/postgres"
	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/domains/identity/domain"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestPostgresConcurrentIdentityResolution(t *testing.T) {
	p, cleanupPool := identityTestPools(t)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	repo := postgres.New(p)
	issuer, subject := "https://integration.synthetic.invalid/"+uuid.NewString(), "subject-"+uuid.NewString()
	now := time.Now().UTC()
	const workers = 24
	ids := make(chan uuid.UUID, workers)
	errs := make(chan error, workers)
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			candidate, err := domain.NewUserIdentity(uuid.New(), issuer, subject, now)
			if err != nil {
				errs <- err
				return
			}
			u, _, err := repo.ResolveOrCreate(ctx, candidate, now)
			if err != nil {
				errs <- err
				return
			}
			ids <- u.ID
		}()
	}
	wg.Wait()
	close(ids)
	close(errs)
	for err := range errs {
		t.Fatalf("concurrent identity resolution failed: %v", err)
	}
	var userID uuid.UUID
	for id := range ids {
		if userID == uuid.Nil {
			userID = id
		}
		if id != userID {
			t.Fatalf("concurrent first login created multiple internal IDs: %s and %s", userID, id)
		}
	}

	cleanupSyntheticUser(t, cleanupPool, userID)
	var userCount, identityCount int
	if err := p.QueryRow(ctx, `SELECT count(*) FROM healthos.users WHERE id=$1`, userID).Scan(&userCount); err != nil {
		t.Fatal("verify synthetic user")
	}
	if err := p.QueryRow(ctx, `SELECT count(*) FROM healthos.user_identities WHERE issuer=$1 AND subject=$2`, issuer, subject).Scan(&identityCount); err != nil {
		t.Fatal("verify synthetic identity mapping")
	}
	if userCount != 1 || identityCount != 1 {
		t.Fatalf("expected one mapping and one user; got %d and %d", userCount, identityCount)
	}
}

func TestPostgresIdentityBootstrapRollsBackOnDuplicateIdentityID(t *testing.T) {
	p, cleanupPool := identityTestPools(t)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	repo := postgres.New(p)
	now := time.Now().UTC()
	firstCandidate, err := domain.NewUserIdentity(uuid.New(), "https://rollback.synthetic.invalid/"+uuid.NewString(), "first-"+uuid.NewString(), now)
	if err != nil {
		t.Fatal(err)
	}
	firstUser, firstIdentity, err := repo.ResolveOrCreate(ctx, firstCandidate, now)
	if err != nil {
		t.Fatal("create initial synthetic identity")
	}
	cleanupSyntheticUser(t, cleanupPool, firstUser.ID)

	collision, err := domain.NewUserIdentity(uuid.New(), "https://rollback.synthetic.invalid/"+uuid.NewString(), "second-"+uuid.NewString(), now)
	if err != nil {
		t.Fatal(err)
	}
	collision.ID = firstIdentity.ID
	partialUser, _, err := repo.ResolveOrCreate(ctx, collision, now)
	if err == nil {
		t.Fatal("duplicate identity ID should fail")
	}

	var partialUserCount int
	if queryErr := p.QueryRow(ctx, `SELECT count(*) FROM healthos.users WHERE id=$1`, partialUser.ID).Scan(&partialUserCount); queryErr != nil {
		t.Fatal("verify rolled-back synthetic user")
	}
	if partialUserCount != 0 {
		t.Fatalf("failed bootstrap left %d orphan users", partialUserCount)
	}
}

func TestPostgresDuplicateRaceReleasesSingleConnectionBeforeLookup(t *testing.T) {
	runtimeDSN, cleanupDSN := identityTestDSNs(t)
	firstPool := newIdentityTestPool(t, runtimeDSN, 1)
	secondPool := newIdentityTestPool(t, runtimeDSN, 1)
	cleanupPool := newIdentityTestPool(t, cleanupDSN, 1)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	issuer, subject := "https://single-connection.synthetic.invalid/"+uuid.NewString(), "subject-"+uuid.NewString()
	now := time.Now().UTC()
	const workers = 8
	start := make(chan struct{})
	type result struct {
		userID uuid.UUID
		err    error
	}
	results := make(chan result, workers)
	for i := 0; i < workers; i++ {
		repo := postgres.New(firstPool)
		if i%2 == 1 {
			repo = postgres.New(secondPool)
		}
		go func(repo *postgres.Repository) {
			<-start
			candidate, err := domain.NewUserIdentity(uuid.New(), issuer, subject, now)
			if err != nil {
				results <- result{err: err}
				return
			}
			user, _, err := repo.ResolveOrCreate(ctx, candidate, now)
			results <- result{userID: user.ID, err: err}
		}(repo)
	}
	close(start)
	var userID uuid.UUID
	for i := 0; i < workers; i++ {
		got := <-results
		if got.err != nil {
			t.Fatalf("single-connection identity resolution failed: %v", got.err)
		}
		if userID == uuid.Nil {
			userID = got.userID
		}
		if got.userID != userID {
			t.Fatalf("duplicate race created multiple internal IDs: %s and %s", userID, got.userID)
		}
	}
	cleanupSyntheticUser(t, cleanupPool, userID)
}

func TestPostgresVerifiedEmailSyncPreservesVerifiedValue(t *testing.T) {
	p, cleanupPool := identityTestPools(t)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	repo := postgres.New(p)
	now := time.Now().UTC()
	candidate, err := domain.NewUserIdentity(uuid.New(), "https://email.synthetic.invalid/"+uuid.NewString(), "subject-"+uuid.NewString(), now)
	if err != nil {
		t.Fatal(err)
	}
	candidate.Email, candidate.EmailVerified = "first@example.test", true
	user, _, err := repo.ResolveOrCreate(ctx, candidate, now)
	if err != nil {
		t.Fatal("create verified synthetic identity")
	}
	cleanupSyntheticUser(t, cleanupPool, user.ID)

	candidate.ID = uuid.New()
	candidate.Email, candidate.EmailVerified = "unverified@example.test", false
	updated, identity, err := repo.ResolveOrCreate(ctx, candidate, now.Add(time.Second))
	if err != nil || updated.ID != user.ID || identity.Email != "first@example.test" || !identity.EmailVerified {
		t.Fatalf("unverified email changed identity: user=%s identity=%+v err=%v", updated.ID, identity, err)
	}
	profile, err := repo.Profile(ctx, user.ID)
	if err != nil || profile.Email != "first@example.test" {
		t.Fatalf("unverified email changed profile: %q, %v", profile.Email, err)
	}

	candidate.ID = uuid.New()
	candidate.Email, candidate.EmailVerified = "updated@example.test", true
	updated, identity, err = repo.ResolveOrCreate(ctx, candidate, now.Add(2*time.Second))
	if err != nil || updated.ID != user.ID || identity.Email != "updated@example.test" || !identity.EmailVerified {
		t.Fatalf("verified email was not synchronized: user=%s identity=%+v err=%v", updated.ID, identity, err)
	}
	profile, err = repo.Profile(ctx, user.ID)
	if err != nil || profile.Email != "updated@example.test" {
		t.Fatalf("verified email did not update profile: %q, %v", profile.Email, err)
	}
}

func TestPostgresSessionRevocationRaceDoesNotAllowLaterReads(t *testing.T) {
	p, cleanupPool := identityTestPools(t)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	repo := postgres.New(p)
	now := time.Now().UTC()
	candidate, err := domain.NewUserIdentity(uuid.New(), "https://session.synthetic.invalid/"+uuid.NewString(), "subject-"+uuid.NewString(), now)
	if err != nil {
		t.Fatal(err)
	}
	user, _, err := repo.ResolveOrCreate(ctx, candidate, now)
	if err != nil {
		t.Fatal("create synthetic session owner")
	}
	cleanupSyntheticUser(t, cleanupPool, user.ID)
	session := domain.ApplicationSession{ID: uuid.New(), UserID: user.ID, CreatedAt: now, ExpiresAt: now.Add(time.Hour)}
	digest := sha256.Sum256([]byte("synthetic-session-" + uuid.NewString()))
	if err := repo.CreateSession(ctx, session, digest); err != nil {
		t.Fatal("create synthetic application session")
	}

	start := make(chan struct{})
	results := make(chan error, 2)
	go func() {
		<-start
		_, err := repo.SessionByDigest(ctx, digest, now.Add(time.Second))
		results <- err
	}()
	go func() {
		<-start
		results <- repo.RevokeByDigest(ctx, digest, now.Add(time.Second))
	}()
	close(start)
	for range 2 {
		if err := <-results; err != nil && !errors.Is(err, postgres.ErrNotFound) {
			t.Fatalf("concurrent session operation failed: %v", err)
		}
	}
	if _, err := repo.SessionByDigest(ctx, digest, now.Add(2*time.Second)); !errors.Is(err, postgres.ErrNotFound) {
		t.Fatalf("revoked session remained readable: %v", err)
	}
}

func TestPostgresLoginTransactionCreationRemovesExpiredRows(t *testing.T) {
	p, cleanupPool := identityTestPools(t)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	repo := postgres.New(p)
	now := time.Now().UTC()
	expired := application.LoginTransaction{
		ID: "expired-" + uuid.NewString(), Nonce: strings.Repeat("n", 43),
		Verifier: "synthetic-expired-verifier-012345678901234567890123",
		ReturnTo: "/", ExpiresAt: now.Add(-time.Minute),
	}
	if err := repo.CreateLoginTransaction(ctx, expired); err != nil {
		t.Fatal("create expired synthetic login transaction")
	}
	active := application.LoginTransaction{
		ID: "active-" + uuid.NewString(), Nonce: strings.Repeat("n", 43),
		Verifier: "synthetic-active-verifier-012345678901234567890123",
		ReturnTo: "/", ExpiresAt: now.Add(time.Minute),
	}
	if err := repo.CreateLoginTransaction(ctx, active); err != nil {
		t.Fatal("create active synthetic login transaction")
	}
	activeDigest := sha256.Sum256([]byte(active.ID))
	t.Cleanup(func() {
		cleanup, stop := context.WithTimeout(context.Background(), 5*time.Second)
		defer stop()
		if _, err := cleanupPool.Exec(cleanup, `DELETE FROM healthos.oidc_login_transactions WHERE id_digest=$1`, activeDigest[:]); err != nil {
			t.Errorf("clean synthetic OIDC login transaction: %v", err)
		}
	})
	expiredDigest := sha256.Sum256([]byte(expired.ID))
	activeCount, expiredCount := 0, 0
	if err := p.QueryRow(ctx, `SELECT count(*) FROM healthos.oidc_login_transactions WHERE id_digest=$1`, activeDigest[:]).Scan(&activeCount); err != nil {
		t.Fatal("verify active synthetic login transaction")
	}
	if err := p.QueryRow(ctx, `SELECT count(*) FROM healthos.oidc_login_transactions WHERE id_digest=$1`, expiredDigest[:]).Scan(&expiredCount); err != nil {
		t.Fatal("verify expired synthetic login transaction cleanup")
	}
	if activeCount != 1 || expiredCount != 0 {
		t.Fatalf("unexpected login transaction cleanup: active=%d expired=%d", activeCount, expiredCount)
	}
}

func identityTestPools(t *testing.T) (*pgxpool.Pool, *pgxpool.Pool) {
	t.Helper()
	runtimeDSN, cleanupDSN := identityTestDSNs(t)
	runtimePool, err := pgxpool.New(context.Background(), runtimeDSN)
	if err != nil {
		t.Fatal("connect to control_app identity test database")
	}
	cleanupPool, err := pgxpool.New(context.Background(), cleanupDSN)
	if err != nil {
		runtimePool.Close()
		t.Fatal("connect to control_migrator cleanup database")
	}
	t.Cleanup(func() {
		runtimePool.Close()
		cleanupPool.Close()
	})
	return runtimePool, cleanupPool
}

func identityTestDSNs(t *testing.T) (string, string) {
	t.Helper()
	runtimeDSN := os.Getenv("HEALTHOS_TEST_CONTROL_DATABASE_URL")
	cleanupDSN := os.Getenv("HEALTHOS_TEST_CONTROL_CLEANUP_DATABASE_URL")
	if runtimeDSN == "" || cleanupDSN == "" {
		t.Skip("set dedicated control_app and control_migrator database URLs for synthetic identity tests")
	}
	return runtimeDSN, cleanupDSN
}

func newIdentityTestPool(t *testing.T, dsn string, maxConnections int32) *pgxpool.Pool {
	t.Helper()
	config, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal("parse synthetic identity database URL")
	}
	config.MaxConns = maxConnections
	pool, err := pgxpool.NewWithConfig(context.Background(), config)
	if err != nil {
		t.Fatal("connect to synthetic identity database")
	}
	t.Cleanup(func() { pool.Close() })
	return pool
}

func cleanupSyntheticUser(t *testing.T, pool *pgxpool.Pool, userID uuid.UUID) {
	t.Helper()
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		for _, query := range []string{
			`DELETE FROM healthos.application_sessions WHERE user_id=$1`,
			`DELETE FROM healthos.user_profiles WHERE user_id=$1`,
			`DELETE FROM healthos.user_identities WHERE user_id=$1`,
			`DELETE FROM healthos.users WHERE id=$1`,
		} {
			if _, err := pool.Exec(ctx, query, userID); err != nil {
				t.Errorf("clean synthetic identity database rows: %v", err)
			}
		}
	})
}
