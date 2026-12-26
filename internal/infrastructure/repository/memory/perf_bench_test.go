package memory

import (
	"context"
	"fmt"
	"testing"
	"time"
)

func BenchmarkPerfRateLimiterParallel(b *testing.B) {
	limiter := NewRateLimiter()
	ctx := context.Background()
	keys := make([]string, 256)
	for i := range keys {
		keys[i] = fmt.Sprintf("auth:10.0.0.%d", i)
	}
	b.ResetTimer()
	b.RunParallel(func(pb *testing.PB) {
		i := 0
		for pb.Next() {
			_, _, _ = limiter.Allow(ctx, keys[i&255], 1000000, time.Minute)
			i++
		}
	})
}
