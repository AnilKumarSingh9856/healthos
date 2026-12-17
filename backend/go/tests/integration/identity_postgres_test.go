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

	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/domains/identity/adapters/postgres"
	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/domains/identity/application"
	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/domains/identity/domain"
	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/shared/apperror"
	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/shared/identifier"
	"github.com/AnilKumarSingh9856/healthos/backend/go/tests/testkit"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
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
			candidate, err := domain.NewIdentityCandidate(issuer, subject, now)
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
	if userID.Version() != 7 || userID.Variant() != uuid.RFC4122 {
		t.Fatal("concurrent first login did not resolve a UUIDv7 account")
	}
	assertUserIDImmutable(t, ctx, cleanupPool, userID)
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

func assertUserIDImmutable(t *testing.T, ctx context.Context, pool *pgxpool.Pool, id uuid.UUID) {
	t.Helper()
	_, err := pool.Exec(ctx, `UPDATE healthos.users SET id=$2 WHERE id=$1`, id, uuid.New())
	var pgErr *pgconn.PgError
	// A foreign-key violation alone would not prove that the identifier guard ran.
	if !errors.As(err, &pgErr) || pgErr.Code != "23514" {
		t.Fatal("database did not enforce user ID immutability")
	}
}

func TestPostgresLegacyUserSignIn(t *testing.T) {
	p, cleanupPool := identityTestPools(t)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	id, mappingID := uuid.New(), uuid.New()
	publicID, err := identifier.NewPublicID(identifier.UserPrefix)
	if err != nil {
		t.Fatal(err)
	}
	verified := application.VerifiedIdentity{
		Issuer: "https://legacy.synthetic.invalid", Subject: uuid.NewString(),
		Email: "legacy@example.test", EmailVerified: true,
	}
	if _, err := p.Exec(ctx, `INSERT INTO healthos.users(id,public_id,status) VALUES($1,$2,'active')`, id, publicID); err != nil {
		t.Fatal("seed legacy user")
	}
	cleanupSyntheticUser(t, cleanupPool, id)
	if _, err := p.Exec(ctx, `INSERT INTO healthos.user_identities(id,user_id,issuer,subject,linked_at) VALUES($1,$2,$3,$4,now())`, mappingID, id, verified.Issuer, verified.Subject); err != nil {
		t.Fatal("seed legacy mapping")
	}
	if _, err := p.Exec(ctx, `INSERT INTO healthos.user_profiles(user_id,created_at,display_name,oidc_initialized) VALUES($1,now(),'Preserved',true)`, id); err != nil {
		t.Fatal("seed legacy profile")
	}
	assertUserIDImmutable(t, ctx, cleanupPool, id)
	repo := postgres.New(p)
	service := application.NewService(repo, repo, repo, time.Hour)
	credential, err := service.SignIn(ctx, verified, "synthetic", "127.0.0.1")
	if err != nil {
		t.Fatal("legacy sign-in failed")
	}
	user, profile, session, err := service.Authenticate(ctx, credential.Token)
	if err != nil || user.ID != id || user.PublicID != publicID || profile.UserID != id || profile.DisplayName != "Preserved" ||
		session.UserID != id || session.UserIdentityID != mappingID || session.ID.Version() != 4 {
		t.Fatal("legacy sign-in changed user identifiers, profile or session ownership")
	}
	contacts, err := service.Contacts(ctx, id)
	if err != nil || len(contacts) != 1 || contacts[0].UserID != id || contacts[0].ID.Version() != 4 {
		t.Fatal("legacy contact ownership or identifier version changed")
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
	user, identity, err := repo.ResolveOrCreate(ctx, candidate, now)
	if err != nil {
		t.Fatal("create synthetic session owner")
	}
	cleanupSyntheticUser(t, cleanupPool, user.ID)
	session := domain.ApplicationSession{ID: uuid.New(), UserID: user.ID, UserIdentityID: identity.ID, CreatedAt: now, LastSeenAt: now, ExpiresAt: now.Add(time.Hour)}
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

func TestPostgresPublicIDContactAndProfileConcurrency(t *testing.T) {
	p, cleanupPool := identityTestPools(t)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	repo := postgres.New(p)
	now := time.Now().UTC()
	candidate, err := domain.NewUserIdentity(uuid.New(), "https://public-id.synthetic.invalid/"+uuid.NewString(), "subject-"+uuid.NewString(), now)
	if err != nil {
		t.Fatal(err)
	}
	candidate.Email, candidate.EmailVerified = "Synthetic.User@Example.TEST", true
	user, identity, err := repo.ResolveOrCreate(ctx, candidate, now)
	if err != nil {
		t.Fatal("create synthetic public-ID user")
	}
	cleanupSyntheticUser(t, cleanupPool, user.ID)
	if err := identifier.ValidatePublicID(user.PublicID, identifier.UserPrefix); err != nil {
		t.Fatalf("database user public id %q: %v", user.PublicID, err)
	}
	var normalized string
	var verifiedIdentity uuid.UUID
	if err := p.QueryRow(ctx, `SELECT normalized_value,verified_identity_id FROM healthos.user_contacts WHERE user_id=$1 AND type='email' AND revoked_at IS NULL`, user.ID).Scan(&normalized, &verifiedIdentity); err != nil || normalized != "Synthetic.User@example.test" || verifiedIdentity != identity.ID {
		t.Fatalf("verified contact migration/upsert did not preserve provenance: %q %s %v", normalized, verifiedIdentity, err)
	}

	profile, err := repo.Profile(ctx, user.ID)
	if err != nil {
		t.Fatal(err)
	}
	name := "Updated Synthetic Name"
	updated, err := repo.UpdateEditableProfile(ctx, user.ID, application.ProfilePatch{DisplayName: &name, ExpectedVersion: &profile.Version}, now.Add(time.Minute))
	if err != nil || updated.Version != profile.Version+1 || updated.DisplayName != name {
		t.Fatalf("profile update: %+v %v", updated, err)
	}
	clearedFamily, err := repo.UpdateEditableProfile(ctx, user.ID, application.ProfilePatch{FamilyName: application.NullableStringPatch{Set: true}, ExpectedVersion: &updated.Version}, now.Add(90*time.Second))
	if err != nil || clearedFamily.FamilyName != nil || clearedFamily.Version != updated.Version+1 {
		t.Fatalf("nullable family name clear: %+v %v", clearedFamily, err)
	}
	if _, err := repo.UpdateEditableProfile(ctx, user.ID, application.ProfilePatch{ExpectedVersion: &profile.Version}, now.Add(2*time.Minute)); !errors.Is(err, apperror.ErrConflict) {
		t.Fatalf("stale profile version was not rejected: %v", err)
	}
	if _, err := cleanupPool.Exec(ctx, `UPDATE healthos.users SET public_id=$2 WHERE id=$1`, user.ID, "usr-0000000000000000"); err == nil {
		t.Fatal("database permitted mutation of an immutable public identifier")
	}
	if _, err := cleanupPool.Exec(ctx, `INSERT INTO healthos.users(id,public_id,status,status_changed_at,created_at,updated_at) VALUES($1,$2,'active',now(),now(),now())`, uuid.New(), user.PublicID); err == nil {
		t.Fatal("database accepted a duplicate user public identifier")
	}

	secondCandidate, err := domain.NewUserIdentity(uuid.New(), "https://public-id-2.synthetic.invalid/"+uuid.NewString(), "subject-"+uuid.NewString(), now)
	if err != nil {
		t.Fatal(err)
	}
	secondUser, _, err := repo.ResolveOrCreate(ctx, secondCandidate, now)
	if err != nil {
		t.Fatal(err)
	}
	cleanupSyntheticUser(t, cleanupPool, secondUser.ID)
	if _, err := cleanupPool.Exec(ctx, `INSERT INTO healthos.user_contacts(id,user_id,type,value,normalized_value,verified_at,verified_identity_id) VALUES($1,$2,'email','other@example.test','other@example.test',now(),$3)`, uuid.New(), secondUser.ID, identity.ID); err == nil {
		t.Fatal("database allowed contact verification by another user's identity")
	}
	if _, err := cleanupPool.Exec(ctx, `INSERT INTO healthos.user_contacts(id,user_id,type,value,normalized_value,is_primary) VALUES($1,$2,'email','Synthetic.User@EXAMPLE.test','Synthetic.User@example.test',false)`, uuid.New(), user.ID); err == nil {
		t.Fatal("database accepted a duplicate active normalized contact for one user")
	}
	if _, err := cleanupPool.Exec(ctx, `INSERT INTO healthos.user_contacts(id,user_id,type,value,normalized_value,is_primary) VALUES($1,$2,'email','alternate@example.test','alternate@example.test',true)`, uuid.New(), user.ID); err == nil {
		t.Fatal("database accepted two active primary emails for one user")
	}
	var contactID uuid.UUID
	if err := cleanupPool.QueryRow(ctx, `SELECT id FROM healthos.user_contacts WHERE user_id=$1 AND verified_identity_id=$2`, user.ID, identity.ID).Scan(&contactID); err != nil {
		t.Fatal(err)
	}
	if _, err := cleanupPool.Exec(ctx, `UPDATE healthos.user_contacts SET value='Person2@example.test',normalized_value='Person2@example.test' WHERE id=$1`, contactID); err != nil {
		t.Fatal(err)
	}
	var verifiedAt *time.Time
	var provenance *uuid.UUID
	if err := cleanupPool.QueryRow(ctx, `SELECT verified_at,verified_identity_id FROM healthos.user_contacts WHERE id=$1`, contactID).Scan(&verifiedAt, &provenance); err != nil || verifiedAt != nil || provenance != nil {
		t.Fatalf("contact value change retained verification: %v %v %v", verifiedAt, provenance, err)
	}
}

func TestPostgresAccountLifecycleTransitionRevokesSessions(t *testing.T) {
	p, cleanupPool := identityTestPools(t)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	repo := postgres.New(p)
	now := time.Now().UTC()
	candidate, err := domain.NewUserIdentity(uuid.New(), "https://account-state.synthetic.invalid/"+uuid.NewString(), "subject-"+uuid.NewString(), now)
	if err != nil {
		t.Fatal(err)
	}
	user, identity, err := repo.ResolveOrCreate(ctx, candidate, now)
	if err != nil {
		t.Fatal(err)
	}
	cleanupSyntheticUser(t, cleanupPool, user.ID)
	digest := sha256.Sum256([]byte("synthetic-account-state-" + uuid.NewString()))
	session := domain.ApplicationSession{ID: uuid.New(), UserID: user.ID, UserIdentityID: identity.ID, CreatedAt: now, LastSeenAt: now, ExpiresAt: now.Add(time.Hour)}
	if err := repo.CreateSession(ctx, session, digest); err != nil {
		t.Fatal(err)
	}
	if err := user.TransitionStatus(domain.AccountSuspended, now.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	updated, err := repo.UpdateUserStatus(ctx, user, 1)
	if err != nil || updated.Status != domain.AccountSuspended || updated.Version != 2 {
		t.Fatalf("suspend account: %+v %v", updated, err)
	}
	if _, err := repo.SessionByDigest(ctx, digest, now.Add(2*time.Minute)); !errors.Is(err, postgres.ErrNotFound) {
		t.Fatalf("suspended account session remained valid: %v", err)
	}
}

func TestPostgresAccountAndIdentityRevocationInvalidateSessions(t *testing.T) {
	p, cleanupPool := identityTestPools(t)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	repo := postgres.New(p)
	now := time.Now().UTC()
	candidate, err := domain.NewUserIdentity(uuid.New(), "https://revocation.synthetic.invalid/"+uuid.NewString(), "subject-"+uuid.NewString(), now)
	if err != nil {
		t.Fatal(err)
	}
	user, identity, err := repo.ResolveOrCreate(ctx, candidate, now)
	if err != nil {
		t.Fatal(err)
	}
	cleanupSyntheticUser(t, cleanupPool, user.ID)
	digest := sha256.Sum256([]byte("synthetic-revocation-" + uuid.NewString()))
	session := domain.ApplicationSession{ID: uuid.New(), UserID: user.ID, UserIdentityID: identity.ID, CreatedAt: now, LastSeenAt: now, ExpiresAt: now.Add(time.Hour)}
	if err := repo.CreateSession(ctx, session, digest); err != nil {
		t.Fatal(err)
	}
	if err := repo.RevokeIdentity(ctx, user.ID, identity.ID, now.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.SessionByDigest(ctx, digest, now.Add(2*time.Minute)); !errors.Is(err, postgres.ErrNotFound) {
		t.Fatalf("revoked identity session remained valid: %v", err)
	}
	if _, _, err := repo.ResolveOrCreate(ctx, candidate, now.Add(3*time.Minute)); !errors.Is(err, domain.ErrRevokedIdentity) {
		t.Fatalf("revoked issuer/subject mapping was reactivated: %v", err)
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
	testkit.RequireLive(t, runtimeDSN != "" && cleanupDSN != "", "set dedicated control_app and control_migrator database URLs for synthetic identity tests")
	testkit.CheckControlDSN(t, runtimeDSN, "control_app")
	testkit.CheckControlDSN(t, cleanupDSN, "control_migrator")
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
			`DELETE FROM healthos.user_contacts WHERE user_id=$1`,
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

func TestPostgresSessionCreationAndContactVerificationCorrections(t *testing.T) {
	p, cleanupPool := identityTestPools(t)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	repo := postgres.New(p)
	now := time.Now().UTC()
	candidate, err := domain.NewUserIdentity(uuid.New(), "https://correction.synthetic.invalid/"+uuid.NewString(), uuid.NewString(), now)
	if err != nil {
		t.Fatal(err)
	}
	user, identity, err := repo.ResolveOrCreate(ctx, candidate, now)
	if err != nil {
		t.Fatal("create correction fixture")
	}
	cleanupSyntheticUser(t, cleanupPool, user.ID)
	if user.LastLoginAt != nil {
		t.Fatal("identity resolution alone recorded a successful login")
	}
	if _, err := cleanupPool.Exec(ctx, `INSERT INTO healthos.user_contacts(id,user_id,type,value,normalized_value,is_primary) VALUES($1,$2,'email','fixture@example.test','fixture@example.test',true)`, uuid.New(), user.ID); err != nil {
		t.Fatal("create unverified contact fixture")
	}
	candidate.Email, candidate.EmailVerified = "fixture@example.test", true
	if _, _, err := repo.ResolveOrCreate(ctx, candidate, now.Add(time.Second)); err != nil {
		t.Fatal("synchronize provider verification")
	}
	var verifiedIdentity uuid.UUID
	if err := p.QueryRow(ctx, `SELECT verified_identity_id FROM healthos.user_contacts WHERE user_id=$1 AND normalized_value='fixture@example.test' AND verified_at IS NOT NULL`, user.ID).Scan(&verifiedIdentity); err != nil || verifiedIdentity != identity.ID {
		t.Fatal("existing unverified contact did not gain trusted verification")
	}
	name, display := strings.Repeat("A", 100), strings.Repeat("B", 200)
	profile, err := repo.Profile(ctx, user.ID)
	if err != nil {
		t.Fatal("load correction profile")
	}
	if _, err := repo.UpdateEditableProfile(ctx, user.ID, application.ProfilePatch{GivenName: &name, DisplayName: &display, ExpectedVersion: &profile.Version}, now.Add(2*time.Second)); err != nil {
		t.Fatal("new profile lengths were rejected by persistence")
	}
	session := domain.ApplicationSession{ID: uuid.New(), UserID: user.ID, UserIdentityID: identity.ID, CreatedAt: now, LastSeenAt: now, ExpiresAt: now.Add(time.Hour)}
	digest := sha256.Sum256([]byte(uuid.NewString()))
	if err := repo.CreateSession(ctx, session, digest); err != nil {
		t.Fatal("create valid identity-bound session")
	}
	stored, err := repo.User(ctx, user.ID)
	if err != nil || stored.LastLoginAt == nil {
		t.Fatal("successful session creation did not record login")
	}
	items, err := repo.Sessions(ctx, user.ID, now)
	if err != nil || len(items) != 1 || items[0].IPAddress != nil {
		t.Fatal("list session with absent IP")
	}
	if err := repo.RevokeIdentity(ctx, user.ID, identity.ID, now.Add(time.Minute)); err != nil {
		t.Fatal("revoke identity")
	}
	session.ID = uuid.New()
	digest = sha256.Sum256([]byte(uuid.NewString()))
	if err := repo.CreateSession(ctx, session, digest); !errors.Is(err, domain.ErrRevokedIdentity) {
		t.Fatal("revoked identity created an application session")
	}
}

func TestPostgresRevokeAllSessionsIsOwnerScoped(t *testing.T) {
	p, cleanupPool := identityTestPools(t)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	repo := postgres.New(p)
	service := application.NewService(repo, repo, repo, time.Hour)
	identity := application.VerifiedIdentity{Issuer: "https://logout.synthetic.invalid", Subject: uuid.NewString(), Email: "logout@example.test", EmailVerified: true}
	first, err := service.SignIn(ctx, identity, "", "")
	if err != nil {
		t.Fatal("create first synthetic session")
	}
	cleanupSyntheticUser(t, cleanupPool, first.Session.UserID)
	second, err := service.SignIn(ctx, identity, "", "")
	if err != nil {
		t.Fatal("create second synthetic session")
	}
	identity.Subject = uuid.NewString()
	other, err := service.SignIn(ctx, identity, "", "")
	if err != nil {
		t.Fatal("create unrelated synthetic session")
	}
	cleanupSyntheticUser(t, cleanupPool, other.Session.UserID)
	if err := service.RevokeAllSessions(ctx, first.Session.UserID); err != nil {
		t.Fatal("revoke all owner sessions")
	}
	for _, c := range []application.SessionCredential{first, second} {
		if _, _, _, err := service.Authenticate(ctx, c.Token); !errors.Is(err, application.ErrUnauthenticated) {
			t.Fatal("revoked session authenticated")
		}
	}
	if _, _, _, err := service.Authenticate(ctx, other.Token); err != nil {
		t.Fatal("other account was affected")
	}
	items, err := service.ListSessions(ctx, first.Session.UserID)
	if err != nil || len(items) != 0 {
		t.Fatal("revoked sessions remain listed")
	}
}

func TestPostgresPhoneProofRetirementAndOwnerScope(t *testing.T) {
	p, cleanupPool := identityTestPools(t)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	repo := postgres.New(p)
	now := time.Now().UTC()
	candidate, err := domain.NewUserIdentity(uuid.New(), "https://phone.synthetic.invalid", uuid.NewString(), now)
	if err != nil {
		t.Fatal(err)
	}
	user, identity, err := repo.ResolveOrCreate(ctx, candidate, now)
	if err != nil {
		t.Fatal("create synthetic phone owner")
	}
	cleanupSyntheticUser(t, cleanupPool, user.ID)
	other, err := domain.NewUserIdentity(uuid.New(), candidate.Issuer, uuid.NewString(), now)
	if err != nil {
		t.Fatal(err)
	}
	otherUser, otherIdentity, err := repo.ResolveOrCreate(ctx, other, now)
	if err != nil {
		t.Fatal("create unrelated phone owner")
	}
	cleanupSyntheticUser(t, cleanupPool, otherUser.ID)
	first := domain.PhoneObservation{Number: "+1 (202) 555-0101", Verified: true, ObservedAt: now}
	if err := repo.SyncPhone(ctx, user.ID, identity.ID, first); err != nil {
		t.Fatal("store verified phone proof")
	}
	if err := repo.SyncPhone(ctx, otherUser.ID, otherIdentity.ID, first); err != nil {
		t.Fatal("phone value must not be globally unique")
	}
	assertPhone := func(owner uuid.UUID, want string) {
		t.Helper()
		contacts, err := repo.Contacts(ctx, owner)
		if err != nil {
			t.Fatal("read owner contacts")
		}
		count := 0
		for _, contact := range contacts {
			if contact.Type == domain.ContactPhone {
				count++
				if contact.UserID != owner || contact.Value != want || contact.VerifiedAt == nil || contact.VerifiedIdentityID == nil {
					t.Fatal("unexpected verified phone")
				}
			}
		}
		if want == "" && count != 0 || want != "" && count != 1 {
			t.Fatal("wrong number of active phone contacts")
		}
	}
	assertPhone(user.ID, "+12025550101")
	if err := repo.SyncPhone(ctx, user.ID, otherIdentity.ID, first); err == nil {
		t.Fatal("cross-user verification provenance accepted")
	}
	changed := domain.PhoneObservation{Number: "+12025550102", ObservedAt: now.Add(time.Second)}
	if err := repo.SyncPhone(ctx, user.ID, identity.ID, changed); err != nil {
		t.Fatal("retire old proof on unverified change")
	}
	assertPhone(user.ID, "")
	if err := repo.SyncPhone(ctx, user.ID, identity.ID, first); err != nil {
		t.Fatal("old observation should be ignored")
	}
	assertPhone(user.ID, "")
	changed.Verified = true
	changed.ObservedAt = now.Add(2 * time.Second)
	if err := repo.SyncPhone(ctx, user.ID, identity.ID, changed); err != nil {
		t.Fatal("store replacement verified phone")
	}
	assertPhone(user.ID, "+12025550102")
	assertPhone(otherUser.ID, "+12025550101")
	if err := repo.SyncPhone(ctx, user.ID, identity.ID, domain.PhoneObservation{ObservedAt: now.Add(3 * time.Second)}); err != nil {
		t.Fatal("retire removed phone")
	}
	assertPhone(user.ID, "")
}

func TestPostgresIdentitySecurityHistoryAndRetention(t *testing.T) {
	p, cleanupPool := identityTestPools(t)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	repo := postgres.New(p)
	now := time.Now().UTC()
	candidate, err := domain.NewUserIdentity(uuid.New(), "https://retention.synthetic.invalid", uuid.NewString(), now.Add(-40*24*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	user, identity, err := repo.ResolveOrCreate(ctx, candidate, now.Add(-40*24*time.Hour))
	if err != nil {
		t.Fatal("create synthetic retention owner")
	}
	cleanupSyntheticUser(t, cleanupPool, user.ID)
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if _, err := cleanupPool.Exec(ctx, `DELETE FROM healthos.identity_security_events WHERE user_id=$1`, user.ID); err != nil {
			t.Error("clean synthetic security history")
		}
	})
	create := func(created, expires time.Time) domain.ApplicationSession {
		t.Helper()
		s := domain.ApplicationSession{ID: uuid.New(), UserID: user.ID, UserIdentityID: identity.ID, CreatedAt: created, LastSeenAt: created, ExpiresAt: expires}
		digest := sha256.Sum256([]byte(uuid.NewString()))
		if err := repo.CreateSession(ctx, s, digest); err != nil {
			t.Fatal("create synthetic session")
		}
		return s
	}
	old := create(now.Add(-40*24*time.Hour), now.Add(-39*24*time.Hour))
	recent := create(now.Add(-2*time.Hour), now.Add(-time.Hour))
	active := create(now, now.Add(time.Hour))
	revoked := create(now.Add(-40*24*time.Hour), now.Add(-39*24*time.Hour))
	if ok, err := repo.RevokeSession(ctx, user.ID, revoked.ID, now.Add(-38*24*time.Hour)); err != nil || !ok {
		t.Fatal("revoke old synthetic session")
	}
	var count int
	if err := cleanupPool.QueryRow(ctx, `SELECT count(*) FROM healthos.identity_security_events WHERE user_id=$1 AND event_type='session_created'`, user.ID).Scan(&count); err != nil || count != 4 {
		t.Fatal("session creation did not produce durable security history")
	}
	if err := cleanupPool.QueryRow(ctx, `SELECT count(*) FROM healthos.identity_security_events WHERE session_id=$1 AND event_type='session_revoked'`, revoked.ID).Scan(&count); err != nil || count != 1 {
		t.Fatal("session revocation did not produce durable security history")
	}
	if _, err := p.Exec(ctx, `DELETE FROM healthos.application_sessions WHERE id=$1`, active.ID); err == nil {
		t.Fatal("runtime role can bypass retention floor")
	}
	if _, err := p.Exec(ctx, `DELETE FROM healthos.identity_security_events WHERE user_id=$1`, user.ID); err == nil {
		t.Fatal("runtime role can erase security history")
	}
	if err := p.QueryRow(ctx, `SELECT healthos.purge_old_identity_sessions($1)`, user.ID).Scan(&count); err != nil || count != 2 {
		t.Fatal("retention maintenance did not remove exactly the two old sessions")
	}
	for _, session := range []domain.ApplicationSession{old, revoked, recent, active} {
		var exists bool
		err := p.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM healthos.application_sessions WHERE id=$1)`, session.ID).Scan(&exists)
		if err != nil || exists != (session.ID == recent.ID || session.ID == active.ID) {
			t.Fatal("retention deleted an active/recent session or kept an old session")
		}
	}
	if err := cleanupPool.QueryRow(ctx, `SELECT count(*) FROM healthos.identity_security_events WHERE user_id=$1`, user.ID).Scan(&count); err != nil || count != 5 {
		t.Fatal("retention removed durable security history")
	}
}

func TestPostgresProviderSessionRevocationPreventsReissue(t *testing.T) {
	p, cleanupPool := identityTestPools(t)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	repo := postgres.New(p)
	service := application.NewService(repo, repo, repo, time.Hour)
	id := application.VerifiedIdentity{Issuer: "https://provider-logout.synthetic.invalid", Subject: uuid.NewString(), ProviderSID: "first"}
	first, err := service.SignIn(ctx, id, "", "")
	if err != nil {
		t.Fatal("create provider-bound session")
	}
	cleanupSyntheticUser(t, cleanupPool, first.Session.UserID)
	id.ProviderSID = "second"
	second, err := service.SignIn(ctx, id, "", "")
	if err != nil {
		t.Fatal("create independent provider-bound session")
	}
	binding, err := domain.ProviderSessionDigest(id.Issuer, id.Subject, "first")
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if err := service.RevokeProviderSession(ctx, binding); err != nil {
			t.Fatal("provider logout must be idempotent")
		}
	}
	if _, _, _, err := service.Authenticate(ctx, first.Token); !errors.Is(err, application.ErrUnauthenticated) {
		t.Fatal("terminated provider session remained authenticated")
	}
	if _, _, _, err := service.Authenticate(ctx, second.Token); err != nil {
		t.Fatal("independent provider session was revoked")
	}
	id.ProviderSID = "first"
	if _, err := service.SignIn(ctx, id, "", ""); !errors.Is(err, application.ErrUnauthenticated) {
		t.Fatal("terminated provider session was reissued")
	}
}
