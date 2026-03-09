# Provider Adoption Plan

Date: 2026-03-08
Status: approved direction

## Decision

yoagent's Go port will use the following provider strategy:

1. **Primary path: OpenAI-compatible transport**
   - Used for OpenAI, LiteLLM Proxy, and other OpenAI-compatible endpoints.
   - Core config shape: `baseURL`, `apiKey`, `model`, optional headers.

2. **Secondary path: Anthropic native adapter**
   - Anthropic will be integrated through a dedicated adapter rather than forced into the OpenAI-compatible path.
   - Goal: preserve native streaming/tool semantics while mapping into yoagent's unified event model.

3. **Do not adopt a heavyweight Go multi-provider framework as the core abstraction**
   - We are not making LangChainGo or a similar framework the foundation of the runtime.
   - We are also not waiting for a Go-equivalent of LiteLLM to exist as the primary dependency.

## Architectural Principle

yoagent retains ownership of:
- agent loop
- event stream model
- tool orchestration
- context management
- retry / interrupt / queue semantics

provider adapters are responsible for:
- transport
- auth
- provider-native streaming protocol
- tool-calling protocol translation
- finish-reason / usage mapping

## Concrete Shape

### Supported provider modes
- `openai_compat`
- `anthropic`

### OpenAI-compatible path covers
- OpenAI
- LiteLLM Proxy
- any endpoint compatible with the OpenAI chat/responses-style transport we choose to support

### Anthropic path covers
- Anthropic native Messages/streaming/tool use

## Rationale

This approach gives us:
- a simple default path for most providers we care about right now
- a clean way to support LiteLLM Proxy with only URL/key/model configuration
- a native path for Anthropic without forcing its semantics into an OpenAI-shaped abstraction
- a provider layer we own without hand-rolling every HTTP protocol from scratch

## Implementation Priority

1. Keep/refine the OpenAI-compatible provider as the default primary path.
2. Add `provider/anthropic.go` as a thin official-SDK-backed adapter.
3. Normalize unified event mapping across both implementations.
4. Revisit additional providers only after this path is stable.

## Out of Scope for Now
- replacing the whole stack with a third-party multi-provider framework
- chasing a full Go-native LiteLLM equivalent as a hard dependency
- broad provider expansion beyond current priorities

## Success Criteria
- OpenAI and LiteLLM Proxy work through the same OpenAI-compatible provider path.
- Anthropic works through a dedicated adapter with unified public events.
- Upper layers do not need provider-specific branching for normal streaming/tool execution flows.
