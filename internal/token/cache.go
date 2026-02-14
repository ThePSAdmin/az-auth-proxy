package token

import (
	"context"
	"log/slog"
	"sync"
	"time"
)

const refreshMargin = 5 * time.Minute

// Cache wraps a Provider with in-memory caching per resource.
// It uses double-checked locking to prevent thundering herd on cache miss.
type Cache struct {
	provider Provider
	mu       sync.Mutex
	entries  map[string]*cacheEntry
}

type cacheEntry struct {
	token Token
}

// NewCache creates a caching wrapper around the given provider.
func NewCache(provider Provider) *Cache {
	return &Cache{
		provider: provider,
		entries:  make(map[string]*cacheEntry),
	}
}

func (c *Cache) GetToken(ctx context.Context, resource string) (Token, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if entry, ok := c.entries[resource]; ok {
		if time.Until(entry.token.ExpiresOn) > refreshMargin {
			return entry.token, nil
		}
		// Token is near expiry — try to refresh.
		tk, err := c.provider.GetToken(ctx, resource)
		if err != nil {
			// Stale fallback: return cached token if it hasn't fully expired.
			if time.Now().Before(entry.token.ExpiresOn) {
				slog.Warn("token refresh failed, returning stale token",
					"resource", resource,
					"expires_on", entry.token.ExpiresOn,
					"error", err,
				)
				return entry.token, nil
			}
			return Token{}, err
		}
		entry.token = tk
		return tk, nil
	}

	// Cache miss — fetch from provider.
	tk, err := c.provider.GetToken(ctx, resource)
	if err != nil {
		return Token{}, err
	}
	c.entries[resource] = &cacheEntry{token: tk}
	return tk, nil
}
