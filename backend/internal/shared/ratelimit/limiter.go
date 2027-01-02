package ratelimit

import (
	"sync"
	"time"

	"halo-canvas/internal/infrastructure/redisstore"
)

const MaxBuckets = 65536

type bucket struct {
	tokens  int
	resetAt time.Time
}

type Limiter struct {
	mu        sync.Mutex
	redis     *redisstore.Client
	limit     int
	window    time.Duration
	buckets   map[string]*bucket
	ops       uint64
	lastSweep time.Time
}

func New(limit int, window time.Duration) *Limiter {
	return &Limiter{
		limit:   limit,
		window:  window,
		buckets: make(map[string]*bucket),
	}
}

func (l *Limiter) AttachRedis(cli *redisstore.Client) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.redis = cli
}

func (l *Limiter) sweepExpiredLocked(now time.Time) {
	for k, b := range l.buckets {
		if !now.Before(b.resetAt) {
			delete(l.buckets, k)
		}
	}
	l.lastSweep = now
}

func (l *Limiter) Allow(key string, now time.Time) bool {
	if l == nil || l.limit <= 0 {
		return false
	}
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

	l.ops++
	if l.ops%256 == 0 || (len(l.buckets) >= MaxBuckets) || (!l.lastSweep.IsZero() && now.Sub(l.lastSweep) >= l.window) {
		l.sweepExpiredLocked(now)
	}

	b, ok := l.buckets[key]
	if !ok || !now.Before(b.resetAt) {
		if !ok && len(l.buckets) >= MaxBuckets {
			return false
		}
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
