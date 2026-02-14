package token

import (
	"context"
	"os"
	"testing"
)

func TestResourceToScope(t *testing.T) {
	tests := []struct {
		resource string
		want     string
	}{
		{"https://vault.azure.net", "https://vault.azure.net/.default"},
		{"https://vault.azure.net/", "https://vault.azure.net/.default"},
		{"https://vault.azure.net/.default", "https://vault.azure.net/.default"},
		{"https://management.azure.com", "https://management.azure.com/.default"},
	}
	for _, tt := range tests {
		t.Run(tt.resource, func(t *testing.T) {
			got := resourceToScope(tt.resource)
			if got != tt.want {
				t.Errorf("resourceToScope(%q) = %q, want %q", tt.resource, got, tt.want)
			}
		})
	}
}

func TestChainedProviderFirstSuccess(t *testing.T) {
	p1 := &mockTestProvider{token: Token{AccessToken: "from-p1"}}
	p2 := &mockTestProvider{token: Token{AccessToken: "from-p2"}}
	chain := NewChainedProvider(p1, p2)

	tk, err := chain.GetToken(context.Background(), "https://vault.azure.net")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if tk.AccessToken != "from-p1" {
		t.Errorf("expected from-p1, got %s", tk.AccessToken)
	}
}

func TestChainedProviderFallback(t *testing.T) {
	p1 := &mockTestProvider{err: context.DeadlineExceeded}
	p2 := &mockTestProvider{token: Token{AccessToken: "from-p2"}}
	chain := NewChainedProvider(p1, p2)

	tk, err := chain.GetToken(context.Background(), "https://vault.azure.net")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if tk.AccessToken != "from-p2" {
		t.Errorf("expected from-p2, got %s", tk.AccessToken)
	}
}

// Integration tests — only run when AZ_AUTH_PROXY_INTEGRATION=1.
func TestAzureCLIProviderIntegration(t *testing.T) {
	if os.Getenv("AZ_AUTH_PROXY_INTEGRATION") != "1" {
		t.Skip("set AZ_AUTH_PROXY_INTEGRATION=1 to run integration tests")
	}

	p, err := NewAzureCLIProvider()
	if err != nil {
		t.Fatalf("failed to create CLI provider: %v", err)
	}

	tk, err := p.GetToken(context.Background(), "https://management.azure.com")
	if err != nil {
		t.Fatalf("failed to get token: %v", err)
	}
	if tk.AccessToken == "" {
		t.Error("got empty access token")
	}
}

type mockTestProvider struct {
	token Token
	err   error
}

func (m *mockTestProvider) GetToken(_ context.Context, _ string) (Token, error) {
	return m.token, m.err
}
