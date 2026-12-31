package transport

import (
	"sync"
	"time"

	"golang.org/x/time/rate"
)

type entry struct {
	limit *rate.Limiter
	last  time.Time
}

type limits struct {
	mu      sync.Mutex
	clients map[string]entry
	sweep   time.Time
}

// Fail closed when the bounded development cache fills.
func (l *limits) allow(key string, burst int) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	if !now.Before(l.sweep) {
		for k, v := range l.clients {
			if now.Sub(v.last) > 5*time.Minute {
				delete(l.clients, k)
			}
		}
		l.sweep = now.Add(time.Minute)
	}
	e, found := l.clients[key]
	if !found {
		if len(l.clients) >= 4096 {
			return false
		}
		e.limit = rate.NewLimiter(rate.Every(time.Minute/time.Duration(burst)), burst)
	}
	e.last = now
	l.clients[key] = e
	return e.limit.AllowN(now, 1)
}
