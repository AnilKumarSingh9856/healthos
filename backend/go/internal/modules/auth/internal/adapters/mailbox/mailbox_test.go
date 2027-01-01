package mailbox

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestRecoveryDeliveryIsAtomicPrivateAndDistinct(t *testing.T) {
	dir := t.TempDir()
	if err := os.Chmod(dir, 0700); err != nil {
		t.Fatal(err)
	}
	mailbox := Local{Directory: dir}
	id := uuid.New()
	expires := time.Now().Add(time.Hour)
	if err := mailbox.SendRecovery(t.Context(), id, "person@example.test", "synthetic-secret", expires); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, messageName(id, expires)))
	if err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(filepath.Join(dir, messageName(id, expires)))
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0600 || !strings.Contains(string(raw), "Purpose: Password recovery\n") ||
		!strings.Contains(string(raw), "/reset-password#synthetic-secret") ||
		strings.Contains(string(raw), "/verify-email") {
		t.Fatal("recovery message is not private or distinguishable")
	}
}

func TestRegistrationDeliveryKeepsItsExistingMessageShape(t *testing.T) {
	dir := t.TempDir()
	mailbox := Local{Directory: dir}
	id := uuid.New()
	expires := time.Now().Add(time.Hour)
	if err := mailbox.Send(t.Context(), id, "person@example.test", "synthetic-secret", expires); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, messageName(id, expires)))
	if err != nil {
		t.Fatal(err)
	}
	want := "To: person@example.test\nhttp://127.0.0.1:18080/verify-email#synthetic-secret\n"
	if string(raw) != want {
		t.Fatalf("registration message changed: %q", raw)
	}
}

func TestMailboxCleanupIsBoundedPurposeAwareAndConcurrencySafe(t *testing.T) {
	dir := t.TempDir()
	mailbox := Local{Directory: dir}
	oldID, liveID, registrationID := uuid.New(), uuid.New(), uuid.New()
	old := time.Now().Add(-time.Hour)
	live := time.Now().Add(time.Hour)
	for _, message := range []struct {
		id      uuid.UUID
		purpose string
		token   string
	}{
		{oldID, "Password recovery", "old-secret"},
		{liveID, "Password recovery", "live-secret"},
		{registrationID, "Email verification", "registration-secret"},
	} {
		expires := live
		if message.id == oldID {
			expires = old
		}
		var err error
		if message.purpose == "Password recovery" {
			err = mailbox.SendRecovery(t.Context(), message.id, "person@example.test", message.token, expires)
		} else {
			err = mailbox.Send(t.Context(), message.id, "person@example.test", message.token, expires)
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	oldPath := filepath.Join(dir, messageName(oldID, old))
	if err := os.Chtimes(oldPath, live, live); err != nil {
		t.Fatal(err)
	}
	var workers sync.WaitGroup
	for range 2 {
		workers.Go(func() {
			if _, err := Cleanup(t.Context(), dir, 1); err != nil {
				t.Error(err)
			}
		})
	}
	workers.Wait()
	if _, err := os.Stat(oldPath); !os.IsNotExist(err) {
		t.Fatal("expired recovery message was not removed")
	}
	for _, id := range []uuid.UUID{liveID, registrationID} {
		if _, err := os.Stat(filepath.Join(dir, messageName(id, live))); err != nil {
			t.Fatal("cleanup removed a live or non-expired message")
		}
	}
}

func TestRecoveryDeliveryFailureDoesNotLeavePartialMessage(t *testing.T) {
	mailbox := Local{Directory: filepath.Join(t.TempDir(), "missing")}
	if err := mailbox.SendRecovery(t.Context(), uuid.New(), "person@example.test", "secret", time.Now()); err != ErrDelivery {
		t.Fatalf("got %v, want delivery failure", err)
	}
}

func TestMailboxCleanupRemovesOnlyExpiredTemporaryFiles(t *testing.T) {
	dir := t.TempDir()
	stale := filepath.Join(dir, ".pending-12345")
	live := filepath.Join(dir, ".pending-54321")
	for _, path := range []string{stale, live} {
		if err := os.WriteFile(path, []byte("synthetic"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	old := time.Now().Add(-2 * time.Hour)
	if err := os.Chtimes(stale, old, old); err != nil {
		t.Fatal(err)
	}
	removed, err := Cleanup(t.Context(), dir, 1)
	if err != nil || removed != 1 {
		t.Fatalf("removed=%d error=%v", removed, err)
	}
	if _, err := os.Stat(stale); !os.IsNotExist(err) {
		t.Fatal("stale temporary message was not removed")
	}
	if _, err := os.Stat(live); err != nil {
		t.Fatal("live temporary message was removed")
	}
}

func TestCleanupUsesIssuedExpiryOnly(t *testing.T) {
	dir := t.TempDir()
	m := Local{Directory: dir}
	now := time.Now()
	old := now.Add(-48 * time.Hour)
	for _, send := range []func(context.Context, uuid.UUID, string, string, time.Time) error{m.Send, m.SendRecovery} {
		for _, delta := range []time.Duration{-time.Minute, 12 * time.Hour} {
			id := uuid.New()
			expiry := now.Add(delta)
			if err := send(t.Context(), id, "person@example.test", "synthetic", expiry); err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(dir, messageName(id, expiry))
			// Simulate both a shorter and a longer current TTL by moving mtime
			// beyond any configured TTL or into the future. Cleanup accepts no TTL.
			stamp := old
			if delta < 0 {
				stamp = now.Add(time.Hour)
			}
			if err := os.Chtimes(path, stamp, stamp); err != nil {
				t.Fatal(err)
			}
			if _, err := Cleanup(t.Context(), dir, 32); err != nil {
				t.Fatal(err)
			}
			if _, err := os.Stat(path); (delta < 0 && !os.IsNotExist(err)) || (delta > 0 && err != nil) {
				t.Fatal("wrong expiry decision")
			}
		}
	}
}

func TestCleanupConservativeAndBounded(t *testing.T) {
	dir := t.TempDir()
	old := time.Now().Add(-48 * time.Hour)
	id := uuid.New()
	name := messageName(id, old)
	keep := []string{id.String() + ".txt", id.String() + ".bad.00000000.txt", strings.Replace(name, "."+strings.Split(name, ".")[1]+".", ".1.", 1), ".pending-not-mail", "unexpected.txt"}
	for _, n := range keep {
		path := filepath.Join(dir, n)
		if err := os.WriteFile(path, []byte("To: synthetic@example.test\nhttp://127.0.0.1:18080/verify-email#legacy\n"), 0600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(path, old, old); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(filepath.Join(dir, keep[0]), filepath.Join(dir, name)); err != nil {
		t.Fatal(err)
	}
	for range 4 {
		if err := (Local{Directory: dir}).Send(t.Context(), uuid.New(), "user@example.test", "example", old); err != nil {
			t.Fatal(err)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if n, err := Cleanup(ctx, dir, 2); err != context.Canceled || n != 0 {
		t.Fatal("cancellation")
	}
	for _, want := range []int{2, 2, 0} {
		if n, err := Cleanup(t.Context(), dir, 2); err != nil || n != want {
			t.Fatal(n, err)
		}
	}
	for _, n := range append(keep, name) {
		if _, err := os.Lstat(filepath.Join(dir, n)); err != nil {
			t.Error(err)
		}
	}
}

func TestPublishDuringCleanup(t *testing.T) {
	dir := t.TempDir()
	m := Local{Directory: dir}
	var wg sync.WaitGroup
	for range 16 {
		wg.Go(func() {
			if err := m.SendRecovery(t.Context(), uuid.New(), "test@example.test", "example", time.Now().Add(time.Hour)); err != nil {
				t.Error(err)
			}
		})
		wg.Go(func() {
			if n, err := Cleanup(t.Context(), dir, 32); err != nil || n != 0 {
				t.Error(n, err)
			}
		})
	}
	wg.Wait()
	if files, err := os.ReadDir(dir); err != nil || len(files) != 16 {
		t.Fatal("lost publication")
	}
}
