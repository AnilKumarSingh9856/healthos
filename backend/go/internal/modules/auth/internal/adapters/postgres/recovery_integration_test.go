//go:build authfixture

package postgres

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"net/netip"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/modules/auth/internal/adapters/password"
	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/modules/auth/internal/adapters/token"
	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/modules/auth/internal/application"
	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/modules/identity"
	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/shared/apperror"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Only run inside auth-verify.sh's disposable PostgreSQL container. Never
// accept a connection URL from the caller.
type fixture struct {
	*testing.T
	ctx            context.Context
	admin, control *pgxpool.Pool
	Store
}

func setup(t *testing.T) fixture {
	t.Helper()
	if os.Getenv("HEALTHOS_DISPOSABLE_AUTH") != "yes" {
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
		p, err := pgxpool.NewWithConfig(ctx, cfg)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(p.Close)
		return p
	}
	f := fixture{t, ctx, pool("postgres"), pool("control_app"), Store{Pool: pool("auth_app")}}
	f.check("SELECT to_regclass('public.disposable_auth_fixture') IS NOT NULL")
	var restricted bool
	if err := f.Pool.QueryRow(ctx, "SELECT current_user='auth_app' AND current_setting('transaction_isolation')='read committed'").Scan(&restricted); err != nil || !restricted {
		t.Fatal("unexpected Auth role or isolation", err)
	}
	return f
}

func (f fixture) exec(q string, args ...any) {
	f.Helper()
	if _, err := f.admin.Exec(f.ctx, q, args...); err != nil {
		f.Fatal(err)
	}
}

func (f fixture) check(q string, args ...any) {
	f.Helper()
	var ok bool
	if err := f.admin.QueryRow(f.ctx, q, args...).Scan(&ok); err != nil || !ok {
		f.Fatal(q, err)
	}
}

func (f fixture) waitLocks(n int) int {
	f.Helper()
	for {
		var count, pid int
		err := f.admin.QueryRow(f.ctx, `SELECT count(*),coalesce(min(pid),0) FROM pg_stat_activity
 WHERE application_name='fixture_auth_app' AND wait_event_type='Lock'`).Scan(&count, &pid)
		if err != nil {
			f.Fatal(err)
		}
		if count == n {
			return pid
		}
	}
}

func (f fixture) lock(q string, args ...any) func() {
	f.Helper()
	tx, err := f.admin.Begin(f.ctx)
	if err != nil {
		f.Fatal(err)
	}
	rollback := func() { _ = tx.Rollback(context.Background()) }
	f.Cleanup(rollback)
	if _, err = tx.Exec(f.ctx, q, args...); err != nil {
		f.Fatal(err)
	}
	return rollback
}

func (f fixture) concurrent(n int, fn func(int) bool) int {
	var successes atomic.Int32
	var workers sync.WaitGroup
	start := make(chan struct{})
	for i := range n {
		workers.Go(func() {
			<-start
			if fn(i) {
				successes.Add(1)
			}
		})
	}
	close(start)
	workers.Wait()
	return int(successes.Load())
}

func (f fixture) take(e application.RecoveryEndpoint, ip string) bool {
	ok, err := f.TakeRecoveryIP(f.ctx, e, netip.MustParseAddr(ip))
	if err != nil {
		f.Error(err)
	}
	return ok
}

func TestDurableCapacity(t *testing.T) {
	f := setup(t)
	const forgot = application.RecoveryForgotEndpoint
	const reset = application.RecoveryResetEndpoint
	f.exec("DELETE FROM auth.password_recovery_ip_buckets")
	f.exec(`INSERT INTO auth.password_recovery_ip_buckets
 SELECT 'forgot','10.0.0.0'::inet+i,2,now()+interval '1 hour',now() FROM generate_series(1,4095) i`)
	f.check("SELECT count(*)=4095 FROM auth.password_recovery_ip_buckets")
	if f.concurrent(8, func(i int) bool { return f.take(forgot, fmt.Sprintf("2001:db8::%d", i+1)) }) != 1 {
		t.Fatal("last slot")
	}
	if f.take(forgot, "192.0.2.1") || !f.take(forgot, "10.0.0.1") {
		t.Fatal("capacity policy")
	}
	f.check("SELECT count(*)=4096 FROM auth.password_recovery_ip_buckets WHERE endpoint='forgot'")
	if f.concurrent(12, func(int) bool { return f.take(reset, "192.0.2.1") }) != 5 {
		t.Fatal("same unseen peer burst")
	}
	f.check("SELECT count(*)=1 AND min(tokens)=0 FROM auth.password_recovery_ip_buckets WHERE endpoint='reset'")
	f.exec(`INSERT INTO auth.password_recovery_ip_buckets
 SELECT 'reset','10.0.0.0'::inet+i,2,now(),now() FROM generate_series(1,4095) i`)
	if f.take(reset, "192.0.2.2") {
		t.Fatal("reset capacity")
	}
	f.exec("UPDATE auth.password_recovery_ip_buckets SET last_seen_at=now()-interval '6 minutes' WHERE peer_ip='10.0.0.2' AND endpoint='forgot'")
	if !f.take(forgot, "192.0.2.1") || f.take(reset, "192.0.2.2") {
		t.Fatal("independent eviction")
	}
	f.check("SELECT tokens=1 FROM auth.password_recovery_ip_buckets WHERE endpoint='forgot' AND peer_ip='10.0.0.1'")
	if f.concurrent(8, func(int) bool { return f.take(forgot, "10.0.0.1") }) != 1 {
		t.Fatal("concurrent consumption")
	}
	f.exec(`UPDATE auth.password_recovery_ip_buckets SET last_refill_at=clock_timestamp()-interval '4.1 seconds' WHERE endpoint='forgot' AND peer_ip='10.0.0.1'`)
	if !f.take(forgot, "10.0.0.1") {
		t.Fatal("refill")
	}
	f.check("SELECT tokens=1 FROM auth.password_recovery_ip_buckets WHERE endpoint='forgot' AND peer_ip='10.0.0.1'")
	f.exec("UPDATE auth.password_recovery_ip_buckets SET last_refill_at=now()-interval '1 hour' WHERE peer_ip='10.0.0.1'")
	for _, endpoint := range []application.RecoveryEndpoint{forgot, reset} {
		if !f.take(endpoint, "10.0.0.1") {
			t.Fatal("full refill")
		}
	}
	f.check("SELECT bool_and(tokens=CASE WHEN endpoint='reset' THEN 4 ELSE 29 END) FROM auth.password_recovery_ip_buckets WHERE peer_ip='10.0.0.1'")

	// Hold an unchanged row. Even when no updated tuple forces a recheck,
	// last_seen must include time spent waiting for the row lock.
	unlock := f.lock("SELECT FROM auth.password_recovery_ip_buckets WHERE peer_ip='10.0.0.1' FOR UPDATE")
	done := make(chan bool, 1)
	go func() { done <- f.take(reset, "10.0.0.1") }()
	f.waitLocks(1)
	var before time.Time
	if err := f.admin.QueryRow(f.ctx, "SELECT clock_timestamp()").Scan(&before); err != nil {
		t.Fatal(err)
	}
	unlock()
	if !<-done {
		t.Fatal("locked admission")
	}
	f.check("SELECT last_seen_at >= $1 FROM auth.password_recovery_ip_buckets WHERE peer_ip='10.0.0.1' AND endpoint='reset'", before)

	// Force the insert after pruning to fail. Deletion must roll back too.
	f.exec("UPDATE auth.password_recovery_ip_buckets SET last_seen_at=now()-interval '6 minutes' WHERE peer_ip='10.0.0.3'")
	f.exec("REVOKE INSERT (endpoint,peer_ip,tokens,last_refill_at,last_seen_at) ON auth.password_recovery_ip_buckets FROM auth_app")
	ok, err := f.TakeRecoveryIP(f.ctx, forgot, netip.MustParseAddr("192.0.2.9"))
	f.exec("GRANT INSERT (endpoint,peer_ip,tokens,last_refill_at,last_seen_at) ON auth.password_recovery_ip_buckets TO auth_app")
	if ok || !errors.Is(err, apperror.ErrDependencyUnavailable) {
		t.Fatal("admission failed open")
	}
	f.check("SELECT count(*)=2 FROM auth.password_recovery_ip_buckets WHERE peer_ip='10.0.0.3'")
}

const oldHash = "$argon2id$v=19$fixture-old"
const newHash = "$argon2id$v=19$fixture-new"

func (f fixture) account(hash string) (uuid.UUID, string) {
	id := uuid.New()
	email := id.String() + "@example.test"
	f.exec("INSERT INTO identity.users(id,public_id,status) VALUES($1,$2,'active')", id, "usr-"+fmt.Sprintf("%x", id[:8]))
	f.exec("INSERT INTO auth.credentials(user_id,email_normalized,password_hash,email_verified_at) VALUES($1,$2,$3,now())", id, email, hash)
	return id, email
}

func challenge(id uuid.UUID) application.RecoveryChallenge {
	c := application.RecoveryChallenge{ID: uuid.New(), UserID: id}
	rand.Read(c.Digest[:])
	return c
}

func (f fixture) reserve(c application.RecoveryChallenge) (time.Time, error) {
	return f.ReserveRecovery(f.ctx, c, application.RecoveryPolicy{Lifetime: 30 * time.Minute, Cooldown: time.Minute, PerHour: 5})
}

func (f fixture) issued(id uuid.UUID) application.RecoveryChallenge {
	c := challenge(id)
	when, err := f.reserve(c)
	if err != nil || when.IsZero() {
		f.Fatal("reservation", err)
	}
	f.check("SELECT expires_at=$2 FROM auth.password_recovery_challenges WHERE id=$1", c.ID, when)
	f.exec("UPDATE auth.password_recovery_challenges SET created_at=created_at-interval '61 seconds' WHERE id=$1", c.ID)
	return c
}

func (f fixture) holdUser(id uuid.UUID) func() {
	return f.lock("SELECT pg_advisory_xact_lock(hashtextextended($1,728004))", id.String())
}

func TestReservationOrder(t *testing.T) {
	for _, first := range []bool{true, false} {
		t.Run(fmt.Sprintf("reserve-first-%t", first), func(t *testing.T) {
			f := setup(t)
			id, _ := f.account(oldHash)
			c := f.issued(id)
			sibling := challenge(id)
			release := f.holdUser(id)
			done := make(chan error, 2)
			reserve := func() {
				expiry, err := f.reserve(sibling)
				if err == nil && expiry.IsZero() {
					err = errors.New("missing reservation")
				}
				done <- err
			}
			reset := func() { done <- f.ResetRecovery(f.ctx, id, c.Digest, newHash) }
			firstOp, secondOp := reserve, reset
			if !first {
				firstOp, secondOp = reset, reserve
			}
			go firstOp()
			f.waitLocks(1)
			go secondOp()
			f.waitLocks(2)
			release()
			for range 2 {
				if err := <-done; err != nil {
					t.Fatal(err)
				}
			}
			f.check("SELECT (consumed_at IS NOT NULL)=$2 FROM auth.password_recovery_challenges WHERE id=$1", sibling.ID, first)
			f.check("SELECT consumed_at IS NOT NULL FROM auth.password_recovery_challenges WHERE id=$1", c.ID)
			f.check("SELECT credential_version=2 AND password_hash=$2 FROM auth.credentials WHERE user_id=$1", id, newHash)
			if expiry, err := f.reserve(challenge(id)); err != nil || !expiry.IsZero() {
				t.Fatal("cooldown lost")
			}
			f.check("SELECT count(*)=2 FROM auth.password_recovery_challenges WHERE user_id=$1", id)
		})
	}
}

func TestResetRollback(t *testing.T) {
	f := setup(t)
	id, _ := f.account(oldHash)
	c := f.issued(id)
	sibling := f.issued(id)
	unchanged := func() {
		f.check("SELECT credential_version=1 AND password_hash=$2 FROM auth.credentials WHERE user_id=$1", id, oldHash)
		f.check("SELECT count(*)=2 AND bool_and(consumed_at IS NULL) FROM auth.password_recovery_challenges WHERE user_id=$1", id)
	}
	for _, fail := range []uuid.UUID{c.ID, sibling.ID} {
		f.exec(fmt.Sprintf(`CREATE FUNCTION public.fail_consumption() RETURNS trigger LANGUAGE plpgsql AS $$
 BEGIN RAISE EXCEPTION 'fixture rollback'; END $$;
 CREATE TRIGGER fail_consumption BEFORE UPDATE ON auth.password_recovery_challenges
 FOR EACH ROW WHEN (OLD.id='%s') EXECUTE FUNCTION public.fail_consumption()`, fail))
		err := f.ResetRecovery(f.ctx, id, c.Digest, newHash)
		f.exec("DROP TRIGGER fail_consumption ON auth.password_recovery_challenges; DROP FUNCTION public.fail_consumption()")
		if !errors.Is(err, apperror.ErrDependencyUnavailable) {
			t.Fatal("expected consumption failure", err)
		}
		unchanged()
	}
	release := f.holdUser(id)
	ctx, cancel := context.WithCancel(f.ctx)
	defer cancel()
	result := make(chan error, 1)
	go func() { result <- f.ResetRecovery(ctx, id, c.Digest, newHash) }()
	f.waitLocks(1)
	cancel()
	if err := <-result; !errors.Is(err, context.Canceled) {
		t.Fatal("lock cancellation", err)
	}
	release()
	unchanged()
	// Block on a sibling after updating the credential and consuming the first
	// challenge. Disconnect before COMMIT, then wait for the row lock to clear.
	release = f.lock("SELECT FROM auth.password_recovery_challenges WHERE id=$1 FOR UPDATE", sibling.ID)
	go func() { result <- f.ResetRecovery(f.ctx, id, c.Digest, newHash) }()
	pid := f.waitLocks(1)
	f.check("SELECT pg_terminate_backend($1,5000)", pid)
	if err := <-result; !errors.Is(err, apperror.ErrDependencyUnavailable) {
		t.Fatal("expected disconnect")
	}
	release()
	unchanged()
	if err := f.ResetRecovery(f.ctx, id, c.Digest, newHash); err != nil {
		t.Fatal("pool did not recover", err)
	}
	f.check("SELECT credential_version=2 AND password_hash=$2 FROM auth.credentials WHERE user_id=$1", id, newHash)
}

type pausedVerifier struct {
	*password.Hasher
	read, resume chan struct{}
}

func (p pausedVerifier) Verify(ctx context.Context, plain, hash string) error {
	close(p.read)
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-p.resume:
	}
	return p.Hasher.Verify(ctx, plain, hash)
}

func TestLoginSnapshot(t *testing.T) {
	f := setup(t)
	h, err := password.New()
	if err != nil {
		t.Fatal(err)
	}
	const old = "original synthetic phrase"
	const next = "replacement synthetic phrase"
	original, err := h.Hash(f.ctx, old)
	if err != nil {
		t.Fatal(err)
	}
	replacement, err := h.Hash(f.ctx, next)
	if err != nil {
		t.Fatal(err)
	}
	id, email := f.account(original)
	c := f.issued(id)
	signer, err := token.New("test", map[string][]byte{"test": make([]byte, 32)})
	if err != nil {
		t.Fatal(err)
	}
	p := pausedVerifier{h, make(chan struct{}), make(chan struct{})}
	svc := application.Service{Store: f.Store, Passwords: p, Tokens: signer, Accounts: identity.Accounts{Pool: f.control}}
	done := make(chan string, 1)
	go func() {
		raw, err := svc.Login(f.ctx, email, old)
		if err != nil {
			t.Error(err)
		}
		done <- raw
	}()
	select {
	case <-p.read:
	case <-f.ctx.Done():
		t.Fatal("login stalled")
	}
	err = f.ResetRecovery(f.ctx, id, c.Digest, replacement)
	close(p.resume)
	subject, version, verifyErr := signer.Verify(<-done)
	if err != nil || verifyErr != nil || subject != id || version != 1 {
		t.Fatal("wrong snapshot", err, verifyErr)
	}
	if _, err := svc.Authenticate(f.ctx, id, version); !errors.Is(err, apperror.ErrUnauthenticated) {
		t.Fatal("stale JWT")
	}
	svc.Passwords = h
	raw, err := svc.Login(f.ctx, email, next)
	if err != nil {
		t.Fatal(err)
	}
	if _, v, err := signer.Verify(raw); err != nil || v != 2 {
		t.Fatal("new login")
	}
}

func TestMaintenanceOverlap(t *testing.T) {
	f := setup(t)
	id, _ := f.account(oldHash)
	c := f.issued(id)
	sibling := f.issued(id)
	other, _ := f.account(oldHash)
	f.exec("DELETE FROM auth.password_recovery_ip_buckets")
	f.exec(`INSERT INTO auth.password_recovery_ip_buckets
 SELECT 'reset','10.0.0.0'::inet+i,1,now(),now()-interval '6 minutes' FROM generate_series(1,170) i`)
	f.exec(`INSERT INTO auth.password_recovery_challenges(id,user_id,token_hash,created_at,expires_at)
 SELECT gen_random_uuid(),$1,sha256(i::text::bytea),now()-interval '2 hours',now()-interval '1 hour' FROM generate_series(1,170) i`, id)
	release := f.lock("SELECT FROM auth.password_recovery_challenges WHERE id=$1 FOR UPDATE", sibling.ID)
	reset := make(chan error, 1)
	go func() { reset <- f.ResetRecovery(f.ctx, id, c.Digest, newHash) }()
	f.waitLocks(1)
	fresh := challenge(other)
	if f.concurrent(3, func(i int) bool {
		switch i {
		case 0:
			n, b, err := f.CleanupRecovery(f.ctx)
			return err == nil && n == 128 && b == 128
		case 1:
			when, err := f.reserve(fresh)
			return err == nil && !when.IsZero()
		default:
			return f.take(application.RecoveryResetEndpoint, "2001:db8::1")
		}
	}) != 3 {
		t.Fatal("maintenance overlap")
	}
	release()
	if err := <-reset; err != nil {
		t.Fatal(err)
	}
	n, b, err := f.CleanupRecovery(f.ctx)
	if err != nil || n != 42 || b != 10 {
		t.Fatal("cleanup remainder", n, b, err)
	}
	f.check("SELECT count(*)=2 AND bool_and(consumed_at IS NOT NULL) FROM auth.password_recovery_challenges WHERE user_id=$1", id)
	f.check("SELECT tokens=4 FROM auth.password_recovery_ip_buckets WHERE peer_ip='2001:db8::1'")
	if got, err := f.PendingRecovery(f.ctx, fresh.Digest); err != nil || got != other {
		t.Fatal("removed live challenge")
	}
	f.check("SELECT NOT EXISTS(SELECT FROM pg_stat_activity WHERE application_name='fixture_auth_app' AND state LIKE 'idle in transaction%')")
}

func TestRollingHour(t *testing.T) {
	f := setup(t)
	id, _ := f.account(oldHash)
	email := id.String() + "-pending@example.test"
	reserveRegistration := func() bool {
		c := application.Challenge{ID: uuid.New(), Email: email}
		rand.Read(c.Digest[:])
		expiry, err := f.Reserve(f.ctx, c, application.Policy{Lifetime: 2 * time.Hour, Cooldown: time.Minute, PerHour: 5})
		if err != nil {
			t.Fatal(err)
		}
		return !expiry.IsZero()
	}
	for range 5 {
		f.issued(id)
		if !reserveRegistration() {
			t.Fatal("early suppression")
		}
		f.exec("UPDATE auth.email_registrations SET created_at=created_at-interval '61 seconds' WHERE email_normalized=$1", email)
	}
	if when, err := f.reserve(challenge(id)); err != nil || !when.IsZero() || reserveRegistration() {
		t.Fatal("hourly quota lost")
	}
	f.exec("UPDATE auth.email_registrations SET created_at=now()-interval '1 hour' WHERE email_normalized=$1", email)
	f.exec("UPDATE auth.password_recovery_challenges SET created_at=now()-interval '1 hour' WHERE user_id=$1", id)
	if when, err := f.reserve(challenge(id)); err != nil || when.IsZero() || !reserveRegistration() {
		t.Fatal("hourly quota did not recover")
	}
	if _, _, err := f.CleanupRecovery(f.ctx); err != nil {
		t.Fatal(err)
	}
	f.check("SELECT count(*)=6 FROM auth.password_recovery_challenges WHERE user_id=$1", id)
}
