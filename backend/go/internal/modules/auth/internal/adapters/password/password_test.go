package password

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/shared/apperror"
)

func newTestHasher(t *testing.T) *Hasher {
	t.Helper()
	h, err := New()
	if err != nil {
		t.Fatal(err)
	}
	return h
}

func TestPassword(t *testing.T) {
	h := newTestHasher(t)
	p := "synthetic phrase only"
	x, err := h.Hash(t.Context(), p)
	y, err2 := h.Hash(t.Context(), p)
	if err != nil || err2 != nil || x == y || strings.Contains(x, p) || h.Verify(t.Context(), p, x) != nil {
		t.Fatal("hash roundtrip")
	}
	if !strings.HasPrefix(x, "$argon2id$v=19$m=65536,t=3,p=1$") {
		t.Fatal("changed deployed profile")
	}
	for _, stored := range []string{"", x, strings.Replace(x, "65536", "99999999", 1), profile + "invalid"} {
		if !errors.Is(h.Verify(t.Context(), "incorrect", stored), apperror.ErrUnauthenticated) {
			t.Fatal("accepted invalid password")
		}
	}
	if _, err := h.Hash(t.Context(), strings.Repeat("x", 1025)); !errors.Is(err, apperror.ErrInvalidRequest) {
		t.Fatal(err)
	}
	h.slots <- struct{}{}
	h.slots <- struct{}{}
	if !errors.Is(h.Verify(t.Context(), p, x), apperror.ErrRateLimited) {
		t.Fatal("capacity")
	}
}

func BenchmarkPassword(b *testing.B) {
	h, err := New()
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	for b.Loop() {
		if _, err := h.Hash(b.Context(), "synthetic phrase only"); err != nil {
			b.Fatal(err)
		}
	}
}

func TestIntegrityAndCancellation(t *testing.T) {
	h := newTestHasher(t)
	for _, s := range []string{"bad", profile + strings.Repeat("!", 22) + "$" + strings.Repeat("x", 43)} {
		err := h.Verify(t.Context(), "synthetic", s)
		if !errors.Is(err, ErrIntegrity) || !errors.Is(err, apperror.ErrUnauthenticated) {
			t.Fatal(err)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := h.Hash(ctx, "synthetic"); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func TestConcurrentHashCancellation(t *testing.T) {
	h := newTestHasher(t)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan error, 2)
	for range 2 {
		go func() { _, err := h.Hash(ctx, "synthetic concurrency test"); done <- err }()
	}
	until := time.Now().Add(3 * time.Second)
	for len(h.slots) != 2 && time.Now().Before(until) {
		time.Sleep(time.Millisecond)
	}
	if len(h.slots) != 2 {
		t.Fatal("expected concurrent work")
	}
	if _, err := h.Hash(t.Context(), "third"); !errors.Is(err, apperror.ErrRateLimited) {
		t.Fatal(err)
	}
	cancel()
	for range 2 {
		if err := <-done; !errors.Is(err, context.Canceled) {
			t.Fatal(err)
		}
	}
	if len(h.slots) != 0 {
		t.Fatal("capacity leaked")
	}
}
