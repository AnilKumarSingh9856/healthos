package integration

import (
	"context"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/domains/identity/adapters/postgres"
	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/domains/identity/domain"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestPostgresConcurrentIdentityResolution(t *testing.T) {
	dsn := os.Getenv("HEALTHOS_TEST_CONTROL_DATABASE_URL")
	if dsn == "" {
		t.Skip("set HEALTHOS_TEST_CONTROL_DATABASE_URL to a dedicated synthetic control database")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	p, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal("connect to dedicated identity test database")
	}
	defer p.Close()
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

	t.Cleanup(func() {
		cleanup, stop := context.WithTimeout(context.Background(), 5*time.Second)
		defer stop()
		_, _ = p.Exec(cleanup, `DELETE FROM healthos.user_profiles WHERE user_id=$1`, userID)
		_, _ = p.Exec(cleanup, `DELETE FROM healthos.user_identities WHERE user_id=$1`, userID)
		_, _ = p.Exec(cleanup, `DELETE FROM healthos.users WHERE id=$1`, userID)
	})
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
	dsn := os.Getenv("HEALTHOS_TEST_CONTROL_DATABASE_URL")
	if dsn == "" {
		t.Skip("set HEALTHOS_TEST_CONTROL_DATABASE_URL to a dedicated synthetic control database")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	p, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal("connect to dedicated identity test database")
	}
	defer p.Close()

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
	t.Cleanup(func() {
		cleanup, stop := context.WithTimeout(context.Background(), 5*time.Second)
		defer stop()
		_, _ = p.Exec(cleanup, `DELETE FROM healthos.user_profiles WHERE user_id=$1`, firstUser.ID)
		_, _ = p.Exec(cleanup, `DELETE FROM healthos.user_identities WHERE user_id=$1`, firstUser.ID)
		_, _ = p.Exec(cleanup, `DELETE FROM healthos.users WHERE id=$1`, firstUser.ID)
	})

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
