package memory

import (
	"context"
	"sync"
	"time"

	serviceinterface "github.com/tahedig/too-good-to-go/backend/internal/application/service/interface"
)

const rateLimiterShards = 64

type windowCounter struct {
	start  time.Time
	window time.Duration
	count  int
}

type rateLimiterShard struct {
	mu        sync.Mutex
	counters  map[string]*windowCounter
	lastSweep time.Time
}

type rateLimiter struct {
	now    func() time.Time
	shards [rateLimiterShards]rateLimiterShard
}

// NewRateLimiter returns a fixed-window limiter. Counters are per process, so
// with several instances each one enforces its own limit.
func NewRateLimiter() serviceinterface.RateLimiter { return newRateLimiter(time.Now) }

func newRateLimiter(now func() time.Time) *rateLimiter {
	rl := &rateLimiter{now: now}
	t := now()
	for i := range rl.shards {
		rl.shards[i] = rateLimiterShard{
			counters:  make(map[string]*windowCounter),
			lastSweep: t,
		}
	}
	return rl
}

func fnv1aShard(key string) uint32 {
	const (
		offset32 = 2166136261
		prime32  = 16777619
	)
	var h uint32 = offset32
	for i := 0; i < len(key); i++ {
		h ^= uint32(key[i])
		h *= prime32
	}
	return h & (rateLimiterShards - 1)
}

func (l *rateLimiter) Allow(_ context.Context, key string, limit int, window time.Duration) (bool, time.Duration, error) {
	now := l.now()
	s := &l.shards[fnv1aShard(key)]

	s.mu.Lock()
	defer s.mu.Unlock()

	// Drop finished windows at most once per window so memory stays bounded
	// by the number of clients seen recently.
	if now.Sub(s.lastSweep) >= window {
		for k, wc := range s.counters {
			if now.Sub(wc.start) >= wc.window {
				delete(s.counters, k)
			}
		}
		s.lastSweep = now
	}

	wc, ok := s.counters[key]
	if !ok || now.Sub(wc.start) >= wc.window {
		s.counters[key] = &windowCounter{start: now, window: window, count: 1}
		return true, 0, nil
	}
	if wc.count >= limit {
		return false, wc.start.Add(wc.window).Sub(now), nil
	}
	wc.count++
	return true, 0, nil
}
