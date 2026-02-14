package token

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/Azure/azure-sdk-for-go/sdk/azcore"
	"github.com/Azure/azure-sdk-for-go/sdk/azcore/policy"
	"github.com/Azure/azure-sdk-for-go/sdk/azidentity"
)

// Token represents an Azure access token.
type Token struct {
	AccessToken string
	ExpiresOn   time.Time
}

// Provider acquires Azure tokens for a given resource.
type Provider interface {
	GetToken(ctx context.Context, resource string) (Token, error)
}

// resourceToScope converts an Azure resource URI to a scope by appending /.default if needed.
func resourceToScope(resource string) string {
	if strings.HasSuffix(resource, "/.default") {
		return resource
	}
	return strings.TrimRight(resource, "/") + "/.default"
}

// azureCLIProvider acquires tokens via the Azure CLI (az account get-access-token).
type azureCLIProvider struct {
	cred azcore.TokenCredential
}

// NewAzureCLIProvider creates a provider that uses Azure CLI credentials.
func NewAzureCLIProvider() (Provider, error) {
	cred, err := azidentity.NewAzureCLICredential(nil)
	if err != nil {
		return nil, fmt.Errorf("azure cli credential: %w", err)
	}
	return &azureCLIProvider{cred: cred}, nil
}

func (p *azureCLIProvider) GetToken(ctx context.Context, resource string) (Token, error) {
	scope := resourceToScope(resource)
	tk, err := p.cred.GetToken(ctx, policy.TokenRequestOptions{Scopes: []string{scope}})
	if err != nil {
		return Token{}, fmt.Errorf("azure cli: %w", err)
	}
	return Token{AccessToken: tk.Token, ExpiresOn: tk.ExpiresOn}, nil
}

// azureDeveloperCLIProvider acquires tokens via Azure Developer CLI (azd).
type azureDeveloperCLIProvider struct {
	cred azcore.TokenCredential
}

// NewAzureDeveloperCLIProvider creates a provider that uses Azure Developer CLI credentials.
func NewAzureDeveloperCLIProvider() (Provider, error) {
	cred, err := azidentity.NewAzureDeveloperCLICredential(nil)
	if err != nil {
		return nil, fmt.Errorf("azure developer cli credential: %w", err)
	}
	return &azureDeveloperCLIProvider{cred: cred}, nil
}

func (p *azureDeveloperCLIProvider) GetToken(ctx context.Context, resource string) (Token, error) {
	scope := resourceToScope(resource)
	tk, err := p.cred.GetToken(ctx, policy.TokenRequestOptions{Scopes: []string{scope}})
	if err != nil {
		return Token{}, fmt.Errorf("azure developer cli: %w", err)
	}
	return Token{AccessToken: tk.Token, ExpiresOn: tk.ExpiresOn}, nil
}

// ChainedProvider tries multiple providers in order, returning the first success.
type ChainedProvider struct {
	providers []Provider
}

// NewChainedProvider creates a provider that tries each provider in order.
func NewChainedProvider(providers ...Provider) *ChainedProvider {
	return &ChainedProvider{providers: providers}
}

func (c *ChainedProvider) GetToken(ctx context.Context, resource string) (Token, error) {
	var errs []error
	for _, p := range c.providers {
		tk, err := p.GetToken(ctx, resource)
		if err == nil {
			return tk, nil
		}
		errs = append(errs, err)
	}
	return Token{}, fmt.Errorf("all providers failed: %v", errs)
}
