package password

import (
	"errors"
	"strings"
	"testing"

	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/shared/apperror"
)

func TestPassword(t *testing.T) {
	h := New()
	p := "synthetic phrase only"
	x, err := h.Hash(t.Context(), p)
	y, err2 := h.Hash(t.Context(), p)
	if err != nil || err2 != nil || x == y || strings.Contains(x, p) || h.Verify(t.Context(), p, x) != nil {
		t.Fatal("hash roundtrip")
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
	h := New()
	b.ReportAllocs()
	for b.Loop() {
		if _, err := h.Hash(b.Context(), "synthetic phrase only"); err != nil {
			b.Fatal(err)
		}
	}
}
