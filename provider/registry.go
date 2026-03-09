package provider

import (
	"context"
	"fmt"
	"sort"
)

type ProviderRegistry struct {
	providers map[ApiProtocol]StreamProvider
}

func NewProviderRegistry() *ProviderRegistry {
	return &ProviderRegistry{providers: map[ApiProtocol]StreamProvider{}}
}

func DefaultRegistry() *ProviderRegistry {
	registry := NewProviderRegistry()
	registry.Register(APIOpenAICompletions, NewOpenAICompatProvider(defaultOpenAICompatBaseURL).WithProvider("openai"))
	registry.Register(APIOpenAIResponses, NewOpenAIResponsesProvider())
	registry.Register(APIAnthropicMessages, NewAnthropicProvider("https://api.anthropic.com"))
	registry.Register(APIAzureOpenAIResponses, NewAzureOpenAIProvider())
	registry.Register(APIGoogleGenerativeAI, NewGoogleProvider())
	return registry
}

func (r *ProviderRegistry) Register(protocol ApiProtocol, p StreamProvider) {
	if r.providers == nil {
		r.providers = map[ApiProtocol]StreamProvider{}
	}
	r.providers[protocol] = p
}

func (r *ProviderRegistry) Has(protocol ApiProtocol) bool {
	_, ok := r.providers[protocol]
	return ok
}

func (r *ProviderRegistry) Protocols() []ApiProtocol {
	protocols := make([]ApiProtocol, 0, len(r.providers))
	for protocol := range r.providers {
		protocols = append(protocols, protocol)
	}
	sort.Slice(protocols, func(i, j int) bool { return protocols[i] < protocols[j] })
	return protocols
}

func (r *ProviderRegistry) Get(protocol ApiProtocol) (StreamProvider, bool) {
	p, ok := r.providers[protocol]
	return p, ok
}

func (r *ProviderRegistry) Stream(ctx context.Context, model ModelConfig, cfg StreamConfig, events chan<- StreamEvent) error {
	provider, ok := r.Get(model.API)
	if !ok {
		return &ProviderError{Other: fmt.Sprintf("no provider registered for protocol %s", model.API)}
	}
	if cfg.Model == "" {
		cfg.Model = model.ID
		if cfg.Model == "" {
			cfg.Model = model.Name
		}
	}
	cfg.ModelConfig = &model
	return provider.Stream(ctx, cfg, events)
}
