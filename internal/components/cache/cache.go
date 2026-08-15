// Package cache implements response caching for the Management Harness.
package cache

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"sync"
	"time"

	"github.com/laiw/management-harness/internal/core/interfaces"
	"github.com/laiw/management-harness/internal/core/models"
)

// MemoryCache is an in-memory implementation of interfaces.Cache.
type MemoryCache struct {
	mu    sync.RWMutex
	items map[string]cacheItem
}

type cacheItem struct {
	value   []byte
	expires time.Time
}

// NewMemoryCache constructs an in-memory cache.
func NewMemoryCache() *MemoryCache {
	return &MemoryCache{items: map[string]cacheItem{}}
}

// Get retrieves a value, returning an error if missing or expired.
func (c *MemoryCache) Get(ctx context.Context, key string) ([]byte, error) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	it, ok := c.items[key]
	if !ok {
		return nil, interfaces.ErrCacheMiss
	}
	if !it.expires.IsZero() && it.expires.Before(time.Now()) {
		return nil, interfaces.ErrCacheMiss
	}
	return it.value, nil
}

// Set stores a value with the given TTL.
func (c *MemoryCache) Set(ctx context.Context, key string, value []byte, ttl time.Duration) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	it := cacheItem{value: value}
	if ttl > 0 {
		it.expires = time.Now().Add(ttl)
	}
	c.items[key] = it
	return nil
}

// Delete removes a value.
func (c *MemoryCache) Delete(ctx context.Context, key string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.items, key)
	return nil
}

// Exists reports whether a key is present and unexpired.
func (c *MemoryCache) Exists(ctx context.Context, key string) (bool, error) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	it, ok := c.items[key]
	if !ok {
		return false, nil
	}
	if !it.expires.IsZero() && it.expires.Before(time.Now()) {
		return false, nil
	}
	return true, nil
}

// CachedResponse is a stored response entry.
type CachedResponse struct {
	Response *models.ChatResponse `json:"response"`
}

// ResponseCache caches chat responses using exact and semantic matching.
type ResponseCache struct {
	store      interfaces.Cache
	similarity float64
	defaultTTL time.Duration
}

// NewResponseCache constructs a ResponseCache.
func NewResponseCache(store interfaces.Cache, similarity float64) *ResponseCache {
	if similarity <= 0 {
		similarity = 0.99
	}
	return &ResponseCache{store: store, similarity: similarity, defaultTTL: 10 * time.Minute}
}

func (c *ResponseCache) exactKey(req *models.ChatRequest) string {
	b, _ := json.Marshal(req.Messages)
	h := sha256.Sum256(append([]byte(req.Model), b...))
	return fmt.Sprintf("resp:%s:%x", req.Model, h[:])
}

// Get returns a cached response if present.
func (c *ResponseCache) Get(ctx context.Context, req *models.ChatRequest) (*CachedResponse, error) {
	key := c.exactKey(req)
	data, err := c.store.Get(ctx, key)
	if err != nil {
		return nil, err
	}
	var cr CachedResponse
	if err := json.Unmarshal(data, &cr); err != nil {
		return nil, err
	}
	return &cr, nil
}

// Set stores a response for later retrieval.
func (c *ResponseCache) Set(ctx context.Context, req *models.ChatRequest, resp *models.ChatResponse) error {
	key := c.exactKey(req)
	cr := CachedResponse{Response: resp}
	data, err := json.Marshal(cr)
	if err != nil {
		return err
	}
	return c.store.Set(ctx, key, data, c.defaultTTL)
}
