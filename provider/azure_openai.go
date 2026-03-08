package provider

import (
	"context"
	"fmt"
	"net/url"
	"strings"
)

// AzureOpenAIProvider is a thin Azure adapter over the OpenAI-compatible chat completions transport.
type AzureOpenAIProvider struct {
	APIVersion string
}

func NewAzureOpenAIProvider() *AzureOpenAIProvider {
	return &AzureOpenAIProvider{APIVersion: "2024-10-21"}
}

func (p *AzureOpenAIProvider) WithAPIVersion(version string) *AzureOpenAIProvider {
	p.APIVersion = version
	return p
}

func (p *AzureOpenAIProvider) Stream(ctx context.Context, config StreamConfig, events chan<- StreamEvent) error {
	compat, err := p.compatProvider(config)
	if err != nil {
		return err
	}
	return compat.Stream(ctx, config, events)
}

func (p *AzureOpenAIProvider) compatProvider(config StreamConfig) (*OpenAICompatProvider, error) {
	if config.ModelConfig == nil {
		return nil, &ProviderError{Other: "azure openai requires model config"}
	}
	baseURL := strings.TrimRight(config.ModelConfig.BaseURL, "/")
	if baseURL == "" {
		return nil, &ProviderError{Other: "azure openai requires model config base URL"}
	}

	compat := NewOpenAICompatProvider(baseURL).
		WithPath(fmt.Sprintf("/chat/completions?api-version=%s", url.QueryEscape(p.APIVersion))).
		WithAuthHeader("api-key", "").
		WithProvider("azure")
	return compat, nil
}
