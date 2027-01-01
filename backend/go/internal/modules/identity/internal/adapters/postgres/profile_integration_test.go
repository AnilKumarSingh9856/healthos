//go:build identityfixture

package postgres

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/modules/identity/internal/application"
	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/shared/apperror"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type profileFixture struct {
	*testing.T
	ctx     context.Context
	admin   *pgxpool.Pool
	store   ProfileStore
	service application.ProfileService
}

func setupProfile(t *testing.T) profileFixture {
	t.Helper()
	if os.Getenv("HEALTHOS_DISPOSABLE_IDENTITY") != "yes" {
		t.Fatal("use scripts/auth-verify.sh")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	t.Cleanup(cancel)
	pool := func(role string) *pgxpool.Pool {
		cfg, err := pgxpool.ParseConfig("host=/var/run/postgresql user=postgres dbname=healthos_control sslmode=disable")
		if err != nil {
			t.Fatal(err)
		}
		cfg.MaxConns = 12
		cfg.ConnConfig.RuntimeParams["application_name"] = "fixture_" + role
		cfg.ConnConfig.RuntimeParams["role"] = role
		result, err := pgxpool.NewWithConfig(ctx, cfg)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(result.Close)
		return result
	}
	admin := pool("postgres")
	store := ProfileStore{Pool: pool("control_app")}
	f := profileFixture{T: t, ctx: ctx, admin: admin, store: store, service: application.ProfileService{Store: store}}
	f.check("SELECT to_regclass('public.disposable_auth_fixture') IS NOT NULL")
	var restricted bool
	if err := store.Pool.QueryRow(ctx, "SELECT current_user='control_app' AND current_setting('transaction_isolation')='read committed'").Scan(&restricted); err != nil || !restricted {
		t.Fatal("unexpected Identity role or isolation", err)
	}
	return f
}

func (f profileFixture) exec(query string, args ...any) {
	f.Helper()
	if _, err := f.admin.Exec(f.ctx, query, args...); err != nil {
		f.Fatal(err)
	}
}

func (f profileFixture) check(query string, args ...any) {
	f.Helper()
	var ok bool
	if err := f.admin.QueryRow(f.ctx, query, args...).Scan(&ok); err != nil || !ok {
		f.Fatal(query, err)
	}
}

func (f profileFixture) account() uuid.UUID {
	f.Helper()
	id := uuid.New()
	publicID := "usr-" + fmt.Sprintf("%x", id[:8])
	f.exec("INSERT INTO identity.users(id,public_id,status) VALUES($1,$2,'active')", id, publicID)
	f.Cleanup(func() {
		_, _ = f.admin.Exec(context.Background(), "DELETE FROM identity.users WHERE id=$1", id)
	})
	return id
}

func (f profileFixture) waitLocks(expected int) {
	f.Helper()
	deadline := time.NewTimer(5 * time.Second)
	defer deadline.Stop()
	for {
		var count int
		if err := f.admin.QueryRow(f.ctx, `SELECT count(*) FROM pg_stat_activity
 WHERE application_name='fixture_control_app' AND wait_event_type='Lock'`).Scan(&count); err != nil {
			f.Fatal(err)
		}
		if count == expected {
			return
		}
		select {
		case <-deadline.C:
			f.Fatalf("waited for %d blocked Identity queries, saw %d", expected, count)
		case <-time.After(time.Millisecond):
		}
	}
}

func (f profileFixture) concurrent(n int, update func(int) error) []error {
	var workers sync.WaitGroup
	start := make(chan struct{})
	results := make([]error, n)
	for i := range n {
		workers.Go(func() {
			<-start
			results[i] = update(i)
		})
	}
	close(start)
	workers.Wait()
	return results
}

func TestProfileCompareAndSwapRaces(t *testing.T) {
	t.Run("different names", func(t *testing.T) {
		f := setupProfile(t)
		id := f.account()
		names := []string{"First", "Second"}
		results := f.concurrent(2, func(i int) error {
			_, err := f.service.UpdateOwn(f.ctx, id, &names[i], 1)
			return err
		})
		var successes, conflicts int
		for _, err := range results {
			switch {
			case err == nil:
				successes++
			case errors.Is(err, apperror.ErrConflict):
				conflicts++
			default:
				t.Fatalf("unexpected result: %v", err)
			}
		}
		if successes != 1 || conflicts != 1 {
			t.Fatalf("successes=%d conflicts=%d", successes, conflicts)
		}
		f.check("SELECT profile_version=2 AND display_name IN ('First','Second') FROM identity.users WHERE id=$1", id)
	})

	t.Run("identical names still stale", func(t *testing.T) {
		f := setupProfile(t)
		id := f.account()
		name := "Same"
		results := f.concurrent(2, func(int) error {
			_, err := f.service.UpdateOwn(f.ctx, id, &name, 1)
			return err
		})
		if (results[0] == nil) == (results[1] == nil) ||
			(!errors.Is(results[0], apperror.ErrConflict) && !errors.Is(results[1], apperror.ErrConflict)) {
			t.Fatalf("expected one change and one stale-version conflict: %v", results)
		}
		f.check("SELECT profile_version=2 AND display_name='Same' FROM identity.users WHERE id=$1", id)
	})

	t.Run("clear races with replacement", func(t *testing.T) {
		f := setupProfile(t)
		id := f.account()
		f.exec("UPDATE identity.users SET display_name='Current' WHERE id=$1", id)
		replacement := "Replacement"
		results := f.concurrent(2, func(i int) error {
			var name *string
			if i == 1 {
				name = &replacement
			}
			_, err := f.service.UpdateOwn(f.ctx, id, name, 1)
			return err
		})
		if (results[0] == nil) == (results[1] == nil) ||
			(!errors.Is(results[0], apperror.ErrConflict) && !errors.Is(results[1], apperror.ErrConflict)) {
			t.Fatalf("expected exactly one mutation and one conflict: %v", results)
		}
		f.check("SELECT profile_version=2 AND display_name IS DISTINCT FROM 'Current' FROM identity.users WHERE id=$1", id)
	})
}

func TestProfileNoOpStalenessClearAndOverflow(t *testing.T) {
	f := setupProfile(t)
	id := f.account()
	before := func() time.Time {
		var value time.Time
		if err := f.admin.QueryRow(f.ctx, "SELECT updated_at FROM identity.users WHERE id=$1", id).Scan(&value); err != nil {
			t.Fatal(err)
		}
		return value
	}
	initial := before()
	result, err := f.service.UpdateOwn(f.ctx, id, nil, 1)
	if err != nil || result.Changed || before() != initial {
		t.Fatalf("null no-op changed state: %+v %v", result, err)
	}
	name := "Current"
	result, err = f.service.UpdateOwn(f.ctx, id, &name, 1)
	if err != nil || !result.Changed || result.Profile.Version != 2 {
		t.Fatalf("initial update: %+v %v", result, err)
	}
	updated := before()
	result, err = f.service.UpdateOwn(f.ctx, id, &name, 2)
	if err != nil || result.Changed || result.Profile.Version != 2 || before() != updated {
		t.Fatalf("identical no-op changed state: %+v %v", result, err)
	}
	if _, err = f.service.UpdateOwn(f.ctx, id, &name, 1); !errors.Is(err, apperror.ErrConflict) {
		t.Fatalf("same value with stale version: %v", err)
	}
	result, err = f.service.UpdateOwn(f.ctx, id, nil, 2)
	if err != nil || !result.Changed || result.Profile.DisplayName != nil || result.Profile.Version != 3 {
		t.Fatalf("clear: %+v %v", result, err)
	}

	f.exec("UPDATE identity.users SET profile_version=9223372036854775807 WHERE id=$1", id)
	maxTime := before()
	result, err = f.service.UpdateOwn(f.ctx, id, nil, int64(^uint64(0)>>1))
	if err != nil || result.Changed || result.Profile.Version != int64(^uint64(0)>>1) || before() != maxTime {
		t.Fatalf("null at max should remain a no-op: %+v %v", result, err)
	}
	name = "Cannot overflow"
	if _, err = f.service.UpdateOwn(f.ctx, id, &name, int64(^uint64(0)>>1)); !errors.Is(err, apperror.ErrInternal) {
		t.Fatalf("overflow was not rejected: %v", err)
	}
	f.check("SELECT profile_version=9223372036854775807 AND display_name IS NULL FROM identity.users WHERE id=$1", id)
}

func TestProfileEligibilityAndSuspensionLinearization(t *testing.T) {
	for _, status := range []string{"suspended", "closed"} {
		t.Run(status, func(t *testing.T) {
			f := setupProfile(t)
			id := f.account()
			for _, ineligible := range []string{"pending", "suspended", "closed"} {
				f.exec("UPDATE identity.users SET status=$2 WHERE id=$1", id, ineligible)
				if _, err := f.service.GetOwn(f.ctx, id); !errors.Is(err, apperror.ErrUnauthenticated) {
					t.Fatalf("%s read: %v", ineligible, err)
				}
				if _, err := f.service.UpdateOwn(f.ctx, id, nil, 1); !errors.Is(err, apperror.ErrUnauthenticated) {
					t.Fatalf("%s update: %v", ineligible, err)
				}
				f.check("SELECT display_name IS NULL AND profile_version=1 AND status=$2 FROM identity.users WHERE id=$1", id, ineligible)
			}
			f.exec("UPDATE identity.users SET status='active' WHERE id=$1", id)
			tx, err := f.admin.Begin(f.ctx)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := tx.Exec(f.ctx, "UPDATE identity.users SET status=$2 WHERE id=$1", id, status); err != nil {
				t.Fatal(err)
			}
			name := "Raced"
			result := make(chan error, 1)
			go func() {
				_, err := f.service.UpdateOwn(f.ctx, id, &name, 1)
				result <- err
			}()
			f.waitLocks(1)
			if err := tx.Commit(f.ctx); err != nil {
				t.Fatal(err)
			}
			if err := <-result; !errors.Is(err, apperror.ErrUnauthenticated) {
				t.Fatalf("profile update passed %s: %v", status, err)
			}
			f.check("SELECT status=$2 AND display_name IS NULL AND profile_version=1 FROM identity.users WHERE id=$1", id, status)
		})
	}
}

func TestProfileMissingAccountAndCancelledLockWait(t *testing.T) {
	f := setupProfile(t)
	missing := uuid.New()
	if _, err := f.service.GetOwn(f.ctx, missing); !errors.Is(err, apperror.ErrUnauthenticated) {
		t.Fatalf("missing account: %v", err)
	}
	id := f.account()
	tx, err := f.admin.Begin(f.ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := tx.QueryRow(f.ctx, "SELECT id FROM identity.users WHERE id=$1 FOR UPDATE", id).Scan(new(uuid.UUID)); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(f.ctx)
	done := make(chan error, 1)
	go func() {
		_, err := f.service.UpdateOwn(ctx, id, nil, 1)
		done <- err
	}()
	f.waitLocks(1)
	cancel()
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled lock wait: %v", err)
	}
	if err := tx.Rollback(context.Background()); err != nil && !errors.Is(err, pgx.ErrTxClosed) {
		t.Fatal(err)
	}
	f.check("SELECT profile_version=1 AND display_name IS NULL AND status='active' FROM identity.users WHERE id=$1", id)
}

func TestProfileFailedMutationRollsBackAndPoolRemainsUsable(t *testing.T) {
	f := setupProfile(t)
	id := f.account()
	f.exec(`CREATE OR REPLACE FUNCTION public.disposable_profile_failure()
RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    RAISE EXCEPTION 'disposable profile write failure';
END
$$`)
	f.exec("CREATE TRIGGER disposable_profile_failure BEFORE UPDATE OF display_name ON identity.users " +
		"FOR EACH ROW WHEN (OLD.id='" + id.String() + "') EXECUTE FUNCTION public.disposable_profile_failure()")
	t.Cleanup(func() {
		_, _ = f.admin.Exec(context.Background(), "DROP TRIGGER IF EXISTS disposable_profile_failure ON identity.users")
		_, _ = f.admin.Exec(context.Background(), "DROP FUNCTION IF EXISTS public.disposable_profile_failure()")
	})
	name := "Must roll back"
	if _, err := f.service.UpdateOwn(f.ctx, id, &name, 1); !errors.Is(err, apperror.ErrDependencyUnavailable) {
		t.Fatalf("trigger failure was not mapped to dependency failure: %v", err)
	}
	f.check("SELECT status='active' AND display_name IS NULL AND profile_version=1 FROM identity.users WHERE id=$1", id)
	f.exec("DROP TRIGGER disposable_profile_failure ON identity.users")
	f.exec("DROP FUNCTION public.disposable_profile_failure()")
	result, err := f.service.UpdateOwn(f.ctx, id, &name, 1)
	if err != nil || !result.Changed || result.Profile.Version != 2 {
		t.Fatalf("profile pool did not recover after rollback: %+v %v", result, err)
	}
}

func TestProfileDatabaseFailureFailsClosed(t *testing.T) {
	f := setupProfile(t)
	id := f.account()
	f.store.Pool.Close()
	if _, err := f.service.GetOwn(f.ctx, id); !errors.Is(err, apperror.ErrDependencyUnavailable) {
		t.Fatalf("closed database pool did not fail closed: %v", err)
	}
}

var _ application.ProfileStore = ProfileStore{}
