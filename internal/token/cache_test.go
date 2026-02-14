package token

import (
	"context"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type countingProvider struct {
	mu     sync.Mutex
	calls  int
	tokens map[string]Token
	err    error
}

func (p *countingProvider) GetToken(_ context.Context, resource string) (Token, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.calls++
	if p.err != nil {
		return Token{}, p.err
	}
	if tk, ok := p.tokens[resource]; ok {
		return tk, nil
	}
	return Token{
		AccessToken: "token-for-" + resource,
		ExpiresOn:   time.Now().Add(time.Hour),
	}, nil
}

func (p *countingProvider) getCalls() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.calls
}

func TestCacheMiss(t *testing.T) {
	p := &countingProvider{}
	c := NewCache(p)

	tk, err := c.GetToken(context.Background(), "https://vault.azure.net")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if tk.AccessToken != "token-for-https://vault.azure.net" {
		t.Errorf("unexpected token: %s", tk.AccessToken)
	}
	if p.getCalls() != 1 {
		t.Errorf("expected 1 call, got %d", p.getCalls())
	}
}

func TestCacheHit(t *testing.T) {
	p := &countingProvider{}
	c := NewCache(p)

	_, _ = c.GetToken(context.Background(), "https://vault.azure.net")
	_, _ = c.GetToken(context.Background(), "https://vault.azure.net")

	if p.getCalls() != 1 {
		t.Errorf("expected 1 call (cached), got %d", p.getCalls())
	}
}

func TestDifferentResources(t *testing.T) {
	p := &countingProvider{}
	c := NewCache(p)

	_, _ = c.GetToken(context.Background(), "https://vault.azure.net")
	_, _ = c.GetToken(context.Background(), "https://management.azure.com")

	if p.getCalls() != 2 {
		t.Errorf("expected 2 calls (different resources), got %d", p.getCalls())
	}
}

func TestNearExpiryTriggersRefresh(t *testing.T) {
	p := &countingProvider{
		tokens: map[string]Token{
			"https://vault.azure.net": {
				AccessToken: "fresh-token",
				ExpiresOn:   time.Now().Add(time.Hour),
			},
		},
	}
	c := NewCache(p)

	// Seed cache with a near-expiry token.
	c.entries["https://vault.azure.net"] = &cacheEntry{
		token: Token{
			AccessToken: "old-token",
			ExpiresOn:   time.Now().Add(2 * time.Minute), // Within 5-min margin.
		},
	}

	tk, err := c.GetToken(context.Background(), "https://vault.azure.net")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if tk.AccessToken != "fresh-token" {
		t.Errorf("expected refreshed token, got %s", tk.AccessToken)
	}
}

func TestStaleFallback(t *testing.T) {
	p := &countingProvider{err: fmt.Errorf("provider down")}
	c := NewCache(p)

	// Seed cache with a near-expiry but not fully expired token.
	c.entries["https://vault.azure.net"] = &cacheEntry{
		token: Token{
			AccessToken: "stale-token",
			ExpiresOn:   time.Now().Add(2 * time.Minute),
		},
	}

	tk, err := c.GetToken(context.Background(), "https://vault.azure.net")
	if err != nil {
		t.Fatalf("expected stale fallback, got error: %v", err)
	}
	if tk.AccessToken != "stale-token" {
		t.Errorf("expected stale-token, got %s", tk.AccessToken)
	}
}

func TestConcurrentAccess(t *testing.T) {
	var calls atomic.Int32

	// Use an atomic counter for cleaner concurrency test.
	slowProvider := &slowCountingProvider{calls: &calls}
	c := NewCache(slowProvider)

	var wg sync.WaitGroup
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, _ = c.GetToken(context.Background(), "https://vault.azure.net")
		}()
	}
	wg.Wait()

	if calls.Load() != 1 {
		t.Errorf("expected 1 provider call (serialized), got %d", calls.Load())
	}
}

type slowCountingProvider struct {
	calls *atomic.Int32
}

func (p *slowCountingProvider) GetToken(_ context.Context, resource string) (Token, error) {
	p.calls.Add(1)
	time.Sleep(50 * time.Millisecond)
	return Token{
		AccessToken: "token",
		ExpiresOn:   time.Now().Add(time.Hour),
	}, nil
}
