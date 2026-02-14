package proxy_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/thepsadmin/az-auth-proxy/internal/proxy"
	"github.com/thepsadmin/az-auth-proxy/internal/token"
)

type mockProvider struct {
	token token.Token
	err   error
}

func (m *mockProvider) GetToken(_ context.Context, _ string) (token.Token, error) {
	return m.token, m.err
}

func newHandler(p token.Provider) *proxy.Handler {
	return &proxy.Handler{
		Secret:   "test-secret",
		Provider: p,
	}
}

func TestValidTokenRequest(t *testing.T) {
	h := newHandler(&mockProvider{
		token: token.Token{
			AccessToken: "fake-token",
			ExpiresOn:   time.Now().Add(time.Hour),
		},
	})

	req := httptest.NewRequest(http.MethodGet, "/?resource=https://vault.azure.net&api-version=2019-08-01", nil)
	req.Header.Set("X-IDENTITY-HEADER", "test-secret")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}

	var resp map[string]any
	if err := json.NewDecoder(rec.Body).Decode(&resp); err != nil {
		t.Fatalf("invalid json: %v", err)
	}

	// All time fields must be strings, not numbers.
	for _, field := range []string{"expires_on", "expires_in", "not_before"} {
		v, ok := resp[field]
		if !ok {
			t.Errorf("missing field %s", field)
			continue
		}
		if _, ok := v.(string); !ok {
			t.Errorf("field %s should be string, got %T", field, v)
		}
	}

	if resp["access_token"] != "fake-token" {
		t.Errorf("expected access_token=fake-token, got %v", resp["access_token"])
	}
	if resp["token_type"] != "Bearer" {
		t.Errorf("expected token_type=Bearer, got %v", resp["token_type"])
	}
	if resp["resource"] != "https://vault.azure.net" {
		t.Errorf("expected resource=https://vault.azure.net, got %v", resp["resource"])
	}
}

func TestMissingResource(t *testing.T) {
	h := newHandler(&mockProvider{})
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("X-IDENTITY-HEADER", "test-secret")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", rec.Code)
	}
}

func TestMissingIdentityHeader(t *testing.T) {
	h := newHandler(&mockProvider{})
	req := httptest.NewRequest(http.MethodGet, "/?resource=https://vault.azure.net", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403, got %d", rec.Code)
	}
}

func TestWrongIdentityHeader(t *testing.T) {
	h := newHandler(&mockProvider{})
	req := httptest.NewRequest(http.MethodGet, "/?resource=https://vault.azure.net", nil)
	req.Header.Set("X-IDENTITY-HEADER", "wrong-secret")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403, got %d", rec.Code)
	}
}

func TestLegacySecretHeader(t *testing.T) {
	h := newHandler(&mockProvider{
		token: token.Token{
			AccessToken: "legacy-token",
			ExpiresOn:   time.Now().Add(time.Hour),
		},
	})

	req := httptest.NewRequest(http.MethodGet, "/?resource=https://vault.azure.net", nil)
	req.Header.Set("Secret", "test-secret")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
}

func TestProviderError(t *testing.T) {
	h := newHandler(&mockProvider{err: fmt.Errorf("auth failed")})
	req := httptest.NewRequest(http.MethodGet, "/?resource=https://vault.azure.net", nil)
	req.Header.Set("X-IDENTITY-HEADER", "test-secret")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d", rec.Code)
	}
}

func TestHealthEndpoint(t *testing.T) {
	h := newHandler(&mockProvider{})
	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}

	var resp map[string]string
	if err := json.NewDecoder(rec.Body).Decode(&resp); err != nil {
		t.Fatalf("invalid json: %v", err)
	}
	if resp["status"] != "ok" {
		t.Errorf("expected status=ok, got %v", resp["status"])
	}
}

func TestUnknownPath(t *testing.T) {
	h := newHandler(&mockProvider{})
	req := httptest.NewRequest(http.MethodGet, "/unknown", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", rec.Code)
	}
}

func TestTokenPaths(t *testing.T) {
	h := newHandler(&mockProvider{
		token: token.Token{
			AccessToken: "path-token",
			ExpiresOn:   time.Now().Add(time.Hour),
		},
	})

	for _, path := range []string{"/", "/token", "/metadata/identity/oauth2/token"} {
		t.Run(path, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, path+"?resource=https://vault.azure.net", nil)
			req.Header.Set("X-IDENTITY-HEADER", "test-secret")
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)

			if rec.Code != http.StatusOK {
				t.Fatalf("expected 200 for path %s, got %d", path, rec.Code)
			}
		})
	}
}
