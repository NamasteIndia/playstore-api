package cache

import (
	"context"
	"errors"
	"playstore-api/internal/metrics"
	"sync"
	"time"
)

// ErrMiss is returned by MemoryCache.Get for an absent or expired key.
var ErrMiss = errors.New("cache miss")

// memoryMaxEntries bounds the in-process cache. When full, expired entries are
// swept first and then the entry closest to expiry is dropped, so a client
// spraying unique ids cannot grow the heap without limit.
const memoryMaxEntries = 5000

type memoryEntry struct {
	value   string
	expires time.Time
}

// MemoryCache is an in-process TTL cache used when no Redis is configured
// (for example a single Koyeb instance). Entries are lost on restart, which is
// fine for scraped data that is re-fetched on demand.
type MemoryCache struct {
	mu      sync.Mutex
	entries map[string]memoryEntry
	max     int
}

func NewMemoryCache() *MemoryCache {
	return &MemoryCache{entries: make(map[string]memoryEntry), max: memoryMaxEntries}
}

func (m *MemoryCache) Get(ctx context.Context, key string) (string, error) {
	v, err := m.GetRaw(ctx, key)
	if err != nil {
		metrics.IncCacheMiss()
		return "", err
	}
	metrics.IncCacheHit()
	return v, nil
}

// GetRaw reads a key without touching the cache hit/miss counters.
func (m *MemoryCache) GetRaw(_ context.Context, key string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	e, ok := m.entries[key]
	if !ok || time.Now().After(e.expires) {
		if ok {
			delete(m.entries, key)
		}
		return "", ErrMiss
	}
	return e.value, nil
}

// SetRaw is Set: writes touch no hit/miss counter.
func (m *MemoryCache) SetRaw(ctx context.Context, key, value string, ttl time.Duration) error {
	return m.Set(ctx, key, value, ttl)
}

func (m *MemoryCache) Set(_ context.Context, key, value string, ttl time.Duration) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := time.Now()
	if _, exists := m.entries[key]; !exists && len(m.entries) >= m.max {
		m.evict(now)
	}
	m.entries[key] = memoryEntry{value: value, expires: now.Add(ttl)}
	metrics.SetCacheSize(float64(len(m.entries)))
	return nil
}

// evict makes room for one entry. Caller holds the lock.
func (m *MemoryCache) evict(now time.Time) {
	var oldestKey string
	var oldest time.Time
	for k, e := range m.entries {
		if now.After(e.expires) {
			delete(m.entries, k)
			continue
		}
		if oldestKey == "" || e.expires.Before(oldest) {
			oldestKey, oldest = k, e.expires
		}
	}
	if len(m.entries) >= m.max && oldestKey != "" {
		delete(m.entries, oldestKey)
	}
}

func (m *MemoryCache) Close() error { return nil }
