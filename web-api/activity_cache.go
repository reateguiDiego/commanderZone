package main

import (
	"context"
	"errors"
	"sync"
	"time"
)

const (
	activityWindow     = 30 * time.Second
	maxActivityEntries = 8192
)

type activityEntry struct {
	done     chan struct{}
	until    time.Time
	eligible bool
	err      error
}

type activityCache struct {
	mu      sync.Mutex
	entries map[string]*activityEntry
}

func (c *activityCache) invalidate(id string) {
	if c == nil {
		return
	}
	c.mu.Lock()
	delete(c.entries, id)
	c.mu.Unlock()
}

// A hit must expire at the original write deadline, even if the first
// lookup found an already recent visit. Midnight starts a new UTC visit.
func activityDeadline(seen time.Time) time.Time {
	seen = seen.UTC()
	midnight := seen.Truncate(24 * time.Hour).Add(24 * time.Hour)
	if deadline := seen.Add(activityWindow); deadline.Before(midnight) {
		return deadline
	}
	return midnight
}

func (c *activityCache) check(ctx context.Context, id string, load func() (bool, time.Time, error)) (bool, error) {
	for {
		if err := ctx.Err(); err != nil {
			return false, err
		}
		c.mu.Lock()
		entry := c.entries[id]
		if entry != nil && entry.done != nil {
			done := entry.done
			c.mu.Unlock()
			select {
			case <-ctx.Done():
				return false, ctx.Err()
			case <-done:
				// A disconnected caller must not cancel other requests.
				if errors.Is(entry.err, context.Canceled) || errors.Is(entry.err, context.DeadlineExceeded) ||
					(entry.eligible && entry.err == nil && !time.Now().Before(entry.until)) {
					continue
				}
				return entry.eligible, entry.err
			}
		}
		now := time.Now()
		if entry != nil && now.Before(entry.until) {
			c.mu.Unlock()
			return true, nil
		}
		if c.entries == nil {
			c.entries = make(map[string]*activityEntry)
		}
		if len(c.entries) >= maxActivityEntries && entry == nil {
			for key, existing := range c.entries {
				if existing.done == nil && !now.Before(existing.until) {
					delete(c.entries, key)
				}
			}
			if len(c.entries) >= maxActivityEntries {
				c.mu.Unlock()
				eligible, _, err := load()
				return eligible, err
			}
		}
		entry = &activityEntry{done: make(chan struct{})}
		c.entries[id] = entry
		c.mu.Unlock()

		eligible, until, err := load()
		c.mu.Lock()
		entry.eligible, entry.err, entry.until = eligible, err, until
		// Invalidation can detach an in-flight load. Never restore it.
		if c.entries[id] == entry && (!eligible || err != nil || !time.Now().Before(until)) {
			delete(c.entries, id)
		}
		close(entry.done)
		entry.done = nil
		c.mu.Unlock()
		return eligible, err
	}
}
