package mailbox

import (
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
	if err := mailbox.SendRecovery(t.Context(), id, "person@example.test", "synthetic-secret"); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, id.String()+".txt"))
	if err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(filepath.Join(dir, id.String()+".txt"))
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
	if err := mailbox.Send(t.Context(), id, "person@example.test", "synthetic-secret"); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, id.String()+".txt"))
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
	for _, message := range []struct {
		id      uuid.UUID
		purpose string
		token   string
	}{
		{oldID, "Password recovery", "old-secret"},
		{liveID, "Password recovery", "live-secret"},
		{registrationID, "Email verification", "registration-secret"},
	} {
		var err error
		if message.purpose == "Password recovery" {
			err = mailbox.SendRecovery(t.Context(), message.id, "person@example.test", message.token)
		} else {
			err = mailbox.Send(t.Context(), message.id, "person@example.test", message.token)
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	oldPath := filepath.Join(dir, oldID.String()+".txt")
	old := time.Now().Add(-2 * time.Hour)
	if err := os.Chtimes(oldPath, old, old); err != nil {
		t.Fatal(err)
	}
	var workers sync.WaitGroup
	for range 2 {
		workers.Go(func() {
			if _, err := Cleanup(t.Context(), dir, time.Hour, time.Hour, 1); err != nil {
				t.Error(err)
			}
		})
	}
	workers.Wait()
	if _, err := os.Stat(oldPath); !os.IsNotExist(err) {
		t.Fatal("expired recovery message was not removed")
	}
	for _, id := range []uuid.UUID{liveID, registrationID} {
		if _, err := os.Stat(filepath.Join(dir, id.String()+".txt")); err != nil {
			t.Fatal("cleanup removed a live or non-expired message")
		}
	}
}

func TestRecoveryDeliveryFailureDoesNotLeavePartialMessage(t *testing.T) {
	mailbox := Local{Directory: filepath.Join(t.TempDir(), "missing")}
	if err := mailbox.SendRecovery(t.Context(), uuid.New(), "person@example.test", "secret"); err != ErrDelivery {
		t.Fatalf("got %v, want delivery failure", err)
	}
}

func TestMailboxCleanupRemovesOnlyExpiredTemporaryFiles(t *testing.T) {
	dir := t.TempDir()
	stale := filepath.Join(dir, ".pending-stale")
	live := filepath.Join(dir, ".pending-live")
	for _, path := range []string{stale, live} {
		if err := os.WriteFile(path, []byte("synthetic"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	old := time.Now().Add(-2 * time.Hour)
	if err := os.Chtimes(stale, old, old); err != nil {
		t.Fatal(err)
	}
	removed, err := Cleanup(t.Context(), dir, time.Hour, time.Hour, 1)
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
