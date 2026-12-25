package mcp

import (
	"sync"
	"time"
)

// rateLimiter membatasi jumlah request per token dalam satu jendela waktu
// (sliding window di memori — PRD §10.1).
type rateLimiter struct {
	mu     sync.Mutex
	limit  int
	window time.Duration
	now    func() time.Time
	hits   map[string][]time.Time
}

func newRateLimiter(limit int, window time.Duration, now func() time.Time) *rateLimiter {
	if limit <= 0 {
		limit = 60
	}
	if window <= 0 {
		window = time.Minute
	}
	if now == nil {
		now = time.Now
	}
	return &rateLimiter{limit: limit, window: window, now: now, hits: map[string][]time.Time{}}
}

// allow mencatat satu request untuk key. Mengembalikan false beserta sisa
// waktu tunggu bila batas terlampaui.
func (r *rateLimiter) allow(key string) (bool, time.Duration) {
	r.mu.Lock()
	defer r.mu.Unlock()
	now := r.now()
	cutoff := now.Add(-r.window)
	list := r.hits[key]
	kept := list[:0]
	for _, t := range list {
		if t.After(cutoff) {
			kept = append(kept, t)
		}
	}
	if len(kept) >= r.limit {
		r.hits[key] = kept
		retry := r.window - now.Sub(kept[0])
		if retry < time.Second {
			retry = time.Second
		}
		return false, retry
	}
	kept = append(kept, now)
	r.hits[key] = kept
	return true, 0
}

// reset menghapus seluruh catatan (dipakai test).
func (r *rateLimiter) reset() {
	r.mu.Lock()
	r.hits = map[string][]time.Time{}
	r.mu.Unlock()
}
