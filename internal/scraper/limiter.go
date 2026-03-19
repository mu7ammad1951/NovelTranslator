package scraper

import (
	"context"
	"sync"

	"golang.org/x/time/rate"
)

// DynamicRateLimiter is a thread-safe wrapper around golang.org/x/time/rate.Limiter.
// It allows adjusting the rate limit and burst capacity on the fly.
type DynamicRateLimiter struct {
	mu      sync.RWMutex
	limiter *rate.Limiter
}

// NewDynamicRateLimiter creates a new DynamicRateLimiter with the given requests per second and burst.
func NewDynamicRateLimiter(rps float64, burst int) *DynamicRateLimiter {
	return &DynamicRateLimiter{
		limiter: rate.NewLimiter(rate.Limit(rps), burst),
	}
}

// Wait blocks until the next request is permitted according to the current rate limit.
func (l *DynamicRateLimiter) Wait(ctx context.Context) error {
	l.mu.RLock()
	lim := l.limiter
	l.mu.RUnlock()

	return lim.Wait(ctx)
}

// UpdateRate safely updates the rate limit and burst capacity on the fly.
func (l *DynamicRateLimiter) UpdateRate(rps float64, burst int) {
	l.mu.Lock()
	defer l.mu.Unlock()
	
	l.limiter.SetLimit(rate.Limit(rps))
	l.limiter.SetBurst(burst)
}

// GetRate returns the current RPS and burst configuration.
func (l *DynamicRateLimiter) GetRate() (float64, int) {
	l.mu.RLock()
	defer l.mu.RUnlock()
	
	return float64(l.limiter.Limit()), l.limiter.Burst()
}
