// Package middleware contains reusable HTTP middleware.
package middleware

import (
	"net"
	"net/http"
	"net/netip"
	"strconv"
	"sync"
	"time"

	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/platform/httpserver/response"
	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/shared/apperror"
)

// EntryLimiter provides bounded, process-local protection for unauthenticated
// entry points. It is not a distributed quota or a provider credential throttle.
// The global allowance also bounds the number of peer keys retained in memory.
type EntryLimiter struct {
	mu      sync.Mutex
	perPeer int
	total   int
	window  time.Duration
	start   time.Time
	used    int
	peers   map[string]int
	now     func() time.Time
}

func NewEntryLimiter(perPeer, total int, window time.Duration) *EntryLimiter {
	if perPeer <= 0 || total < perPeer || window <= 0 {
		panic("invalid entry limiter configuration")
	}
	return &EntryLimiter{perPeer: perPeer, total: total, window: window, peers: make(map[string]int), now: time.Now}
}

func (l *EntryLimiter) allow(peer string) (bool, time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	if l.start.IsZero() || now.Sub(l.start) >= l.window {
		l.start, l.used = now, 0
		clear(l.peers)
	}
	if l.used >= l.total || l.peers[peer] >= l.perPeer {
		return false, l.window - now.Sub(l.start)
	}
	l.used++
	l.peers[peer]++
	return true, 0
}

func (l *EntryLimiter) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Never trust caller-supplied forwarding headers. A reverse proxy may
		// aggregate users; production needs a reviewed trusted proxy policy.
		peer, _, err := net.SplitHostPort(r.RemoteAddr)
		if err != nil {
			peer = r.RemoteAddr
		}
		if addr, err := netip.ParseAddr(peer); err == nil {
			peer = addr.Unmap().String()
		} else {
			peer = "unknown"
		}
		if ok, retry := l.allow(peer); !ok {
			seconds := int((retry + time.Second - 1) / time.Second)
			w.Header().Set("Retry-After", strconv.Itoa(max(1, seconds)))
			_ = response.WriteError(w, r, apperror.ErrRateLimited)
			return
		}
		next.ServeHTTP(w, r)
	})
}
