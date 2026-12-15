package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestEntryLimiterBoundsPeersAndIgnoresForwardedHeaders(t *testing.T) {
	l := NewEntryLimiter(2, 3, time.Minute)
	now := time.Now()
	l.now = func() time.Time { return now }
	handler := l.Middleware(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	for i, tc := range []struct {
		peer string
		want int
	}{
		{"192.0.2.1:1000", 204},
		{"192.0.2.1:2000", 204},
		{"192.0.2.1:3000", 429},
		{"192.0.2.2:1000", 204},
		{"192.0.2.3:1000", 429},
	} {
		r := httptest.NewRequest(http.MethodGet, "/", nil)
		r.RemoteAddr = tc.peer
		r.Header.Set("X-Forwarded-For", tc.peer)
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != tc.want || tc.want == 429 && w.Header().Get("Retry-After") == "" {
			t.Fatalf("case %d: status %d", i, w.Code)
		}
	}
	now = now.Add(time.Minute)
	if ok, _ := l.allow("192.0.2.3"); !ok || len(l.peers) != 1 {
		t.Fatal("window did not release bounded peer state")
	}
}
