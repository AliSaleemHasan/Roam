package auth

import (
	"net"
	"strings"
	"sync"
	"time"
)

const maxLimiterBuckets = 1024

type slidingWindowLimiter struct {
	mu      sync.Mutex
	limit   int
	window  time.Duration
	now     func() time.Time
	buckets map[string][]time.Time
}

func newSlidingWindowLimiter(limit int, window time.Duration, now func() time.Time) *slidingWindowLimiter {
	return &slidingWindowLimiter{
		limit:   limit,
		window:  window,
		now:     now,
		buckets: make(map[string][]time.Time),
	}
}

func (l *slidingWindowLimiter) Allow(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()

	current := l.now()
	cutoff := current.Add(-l.window)

	if len(l.buckets) >= maxLimiterBuckets {
		l.pruneLocked(cutoff)
	}

	existing, exists := l.buckets[key]
	if !exists && len(l.buckets) >= maxLimiterBuckets {
		return false
	}

	entries := pruneTimestamps(existing, cutoff)
	if len(entries) >= l.limit {
		l.buckets[key] = entries
		return false
	}

	l.buckets[key] = append(entries, current)
	return true
}

func (l *slidingWindowLimiter) pruneLocked(cutoff time.Time) {
	for k, entries := range l.buckets {
		active := pruneTimestamps(entries, cutoff)
		if len(active) == 0 {
			delete(l.buckets, k)
		} else {
			l.buckets[k] = active
		}
	}
}

func pruneTimestamps(entries []time.Time, cutoff time.Time) []time.Time {
	keep := entries[:0]
	for _, ts := range entries {
		if ts.After(cutoff) {
			keep = append(keep, ts)
		}
	}
	return keep
}

func clientIPKey(remoteAddr string) string {
	addr := strings.TrimSpace(remoteAddr)
	if addr == "" {
		return "unknown"
	}
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return addr
	}
	return host
}
