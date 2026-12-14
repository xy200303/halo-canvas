package ratelimit

import (
	"sync"
	"time"

	"github.com/halocanvas/halo-canvas/backend/internal/pkg/redisx"
)

type bucket struct {
	tokens  int
	resetAt time.Time
}

type Limiter struct {
	mu      sync.Mutex
	redis   *redisx.Client
	limit   int
	window  time.Duration
	buckets map[string]*bucket
}

func New(limit int, window time.Duration) *Limiter {
	return &Limiter{
		limit:   limit,
		window:  window,
		buckets: make(map[string]*bucket),
	}
}

func (l *Limiter) AttachRedis(cli *redisx.Client) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.redis = cli
}

func (l *Limiter) Allow(key string, now time.Time) bool {
	l.mu.Lock()
	rc := l.redis
	l.mu.Unlock()
	if rc != nil && rc.Enabled() {
		if cnt, err := rc.IncrWindow("halocanvas:rl:"+key, l.window); err == nil {
			return cnt <= int64(l.limit)
		}
	}

	l.mu.Lock()
	defer l.mu.Unlock()

	b, ok := l.buckets[key]
	if !ok || !now.Before(b.resetAt) {
		l.buckets[key] = &bucket{
			tokens:  l.limit - 1,
			resetAt: now.Add(l.window),
		}
		return true
	}
	if b.tokens <= 0 {
		return false
	}
	b.tokens--
	return true
}
