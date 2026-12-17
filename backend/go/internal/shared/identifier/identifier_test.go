package identifier

import (
	"errors"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"
)

type failedReader struct{}

func (failedReader) Read([]byte) (int, error) { return 0, errors.New("random source unavailable") }

func TestPublicIDGenerationAndValidation(t *testing.T) {
	got, err := NewPublicIDFrom(UserPrefix, strings.NewReader(strings.Repeat("\x00", 10)))
	if err != nil {
		t.Fatal(err)
	}
	if got != "usr-0000000000000000" || len(got) != 20 {
		t.Fatalf("unexpected public identifier %q", got)
	}
	if err := ValidatePublicID(got, UserPrefix); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"USR-0000000000000000", "usr-000000000000000o", "usr-000000000000000", "pat-0000000000000000", "usr_0000000000000000"} {
		if err := ValidatePublicID(bad, UserPrefix); err == nil {
			t.Errorf("accepted noncanonical identifier %q", bad)
		}
	}
}

func TestPublicIDSearchNormalization(t *testing.T) {
	got, err := NormalizeSearchInput("  USR-7K9M-4X2P-8R6T-3W5N  ", UserPrefix)
	if err != nil || got != "usr-7k9m4x2p8r6t3w5n" {
		t.Fatalf("normalized=%q err=%v", got, err)
	}
	for _, bad := range []string{"tnt-7k9m4x2p8r6t3w5n", "usr-7k9-m4x2-p8r6-t3w5n", strings.Repeat("u", 65)} {
		if _, err := NormalizeSearchInput(bad, UserPrefix); err == nil {
			t.Errorf("accepted malformed search identifier %q", bad)
		}
	}
}

func TestPublicIDRejectsRandomErrorsAndUnknownPrefixes(t *testing.T) {
	if _, err := NewPublicIDFrom(UserPrefix, failedReader{}); err == nil {
		t.Fatal("random source error was ignored")
	}
	if _, err := NewPublicIDFrom(Prefix("xyz"), strings.NewReader(strings.Repeat("\x00", 10))); err == nil {
		t.Fatal("unregistered prefix accepted")
	}
}

func TestUUIDGenerationReturnsRandomSourceErrors(t *testing.T) {
	if _, err := NewUUIDFrom(failedReader{}); err == nil {
		t.Fatal("UUID random-source error was ignored")
	}
}

func TestUUIDGenerationIsV4(t *testing.T) {
	id, err := NewUUID()
	if err != nil || id == [16]byte{} || id.Version() != 4 || id.Variant() != 1 {
		t.Fatalf("UUIDv4 generation failed: %s %v", id, err)
	}
}

func TestConcurrentUUIDv7Generation(t *testing.T) {
	const workers, perWorker = 16, 256
	ids := make(chan uuid.UUID, workers*perWorker)
	var wg sync.WaitGroup
	for range workers {
		wg.Go(func() {
			for range perWorker {
				id, err := NewUUIDv7()
				if err != nil || id == uuid.Nil || id.Version() != 7 || id.Variant() != uuid.RFC4122 {
					t.Errorf("UUIDv7 generation failed: %v", err)
					return
				}
				ids <- id
			}
		})
	}
	wg.Wait()
	close(ids)
	seen := make(map[uuid.UUID]struct{}, workers*perWorker)
	for id := range ids {
		seen[id] = struct{}{}
	}
	if len(seen) != workers*perWorker {
		t.Fatalf("expected %d distinct UUIDv7s, got %d", workers*perWorker, len(seen))
	}
}
