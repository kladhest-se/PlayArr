package main

import (
	"context"
	"encoding/json"
	"sync"
	"sync/atomic"
	"time"
)

// Only public metadata. Never use for stream URLs or download commands.
// Callers decode the immutable bytes into fresh objects.
type metadataEntry struct {
	ready   chan struct{}
	data    []byte
	err     error
	ttl     time.Duration
	expires time.Time
}
type metadataCache struct {
	sync.Mutex
	entries map[string]*metadataEntry
	size    int
}

var discoveryCache metadataCache

func (c *metadataCache) load(ctx context.Context, key string, ttl time.Duration, fetch func() ([]byte, error)) ([]byte, error) {
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		c.Lock()
		if c.entries == nil {
			c.entries = make(map[string]*metadataEntry)
		}
		if old := c.entries[key]; old != nil {
			if old.expires.IsZero() {
				c.Unlock()
				select {
				case <-ctx.Done():
					return nil, ctx.Err()
				case <-old.ready:
					if old.err == context.Canceled || old.err == context.DeadlineExceeded {
						continue
					}
					return old.data, old.err
				}
			}
			if ttl > 0 && old.ttl == ttl && time.Now().Before(old.expires) {
				c.Unlock()
				return old.data, nil
			}
			c.size -= len(old.data)
			delete(c.entries, key)
		}
		e := &metadataEntry{ready: make(chan struct{})}
		c.entries[key] = e
		c.Unlock()
		e.data, e.err = fetch()
		if ctx.Err() != nil {
			e.err = ctx.Err()
		}
		keep := ttl > 0 && e.err == nil && len(key) <= 4096 && len(e.data) <= 2<<20 && json.Valid(e.data)
		c.Lock()
		if !keep {
			delete(c.entries, key)
		} else {
			e.ttl = ttl
			e.expires = time.Now().Add(ttl)
			c.size += len(e.data)
			for len(c.entries) > 128 || c.size > 16<<20 {
				var victim string
				var earliest time.Time
				for k, v := range c.entries {
					if !v.expires.IsZero() && (earliest.IsZero() || v.expires.Before(earliest)) {
						victim, earliest = k, v.expires
					}
				}
				if earliest.IsZero() {
					break
				}
				c.size -= len(c.entries[victim].data)
				delete(c.entries, victim)
			}
		}
		close(e.ready)
		c.Unlock()
		return e.data, e.err
	}
}

type lookupPolicy struct{ search, gap, preview time.Duration }

var activePolicy atomic.Pointer[lookupPolicy]

func currentPolicy() lookupPolicy {
	if p := activePolicy.Load(); p != nil {
		return *p
	}
	return (SourceRule{}).lookupPolicy()
}
func timing(n *int, fallback int) time.Duration {
	if n == nil {
		return time.Duration(fallback)
	}
	return time.Duration(*n)
}
func (s SourceRule) lookupPolicy() lookupPolicy {
	return lookupPolicy{search: timing(s.YouTubeCache, 15) * time.Minute, gap: timing(s.YouTubeLookupGap, 2) * time.Second, preview: timing(s.PreviewCache, 5) * time.Minute}
}
func (s SourceRule) applyLookups() {
	p := s.lookupPolicy()
	activePolicy.Store(&p)
}
func (s SourceRule) validLookups() bool {
	valid := func(v *int, max int) bool { return v == nil || *v >= 0 && *v <= max }
	return valid(s.YouTubeCache, 1440) && valid(s.YouTubeLookupGap, 10) && valid(s.PreviewCache, 1440)
}
