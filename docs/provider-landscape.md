# Provider Library Landscape (Go)

Date: 2026-03-08
Purpose: evaluate whether yoagent Go should reuse existing Go SDKs/libraries for provider integrations instead of hand-rolling all provider transports.

## Recommendation Summary

Use **official provider SDKs where possible** and keep yoagent-specific logic in a thin adapter layer.

Recommended direction:
- OpenAI / Azure OpenAI: prefer `github.com/openai/openai-go/v3` where it fits, with Azure handled via thin compatibility adapter if official SDK support is insufficient for the exact endpoint shape needed.
- Anthropic: prefer `github.com/anthropics/anthropic-sdk-go`.
- Google Gemini / Vertex: prefer `google.golang.org/genai`.
- AWS Bedrock: prefer AWS official Go SDK (`aws-sdk-go-v2`) for Bedrock runtime integration.
- Avoid using a heavyweight orchestration framework like LangChainGo as the core provider abstraction for yoagent; it is better treated as inspiration or optional downstream integration than as the transport/runtime foundation.

## Evaluation Criteria
- Streaming support
- Tool/function-calling support
- Multimodal support
- Provider-native auth/endpoints
- Maintenance / ecosystem trust
- Suitability for yoagent's event-loop + tool orchestration model

## Candidates

### 1. OpenAI official Go SDK
- Repo: `openai/openai-go`
- Signal from docs:
  - official OpenAI Go library
  - primary API is Responses API
  - supports conversations / multi-turn flows
  - supports streaming
- Assessment:
  - Strong candidate for OpenAI native support
  - Likely better than maintaining custom OpenAI protocol code long-term
  - Need adapter layer to map yoagent events/tool semantics to SDK-specific stream events
- Recommendation: adopt for OpenAI-native path when doing the next provider-runtime refactor

### 2. Anthropic official Go SDK
- Repo: `anthropics/anthropic-sdk-go`
- Signal from docs:
  - official Anthropic Go SDK
  - supports Messages API
  - supports streaming accumulation
  - supports tool calling
- Assessment:
  - Excellent fit for Anthropic runtime implementation
  - Should reduce custom wire-protocol maintenance significantly
- Recommendation: highest-priority candidate for next concrete provider runtime after current work

### 3. Google Gen AI Go SDK
- Package / repo: `google.golang.org/genai` / `googleapis/go-genai`
- Signal from docs:
  - supports Gemini Developer API and Vertex AI
  - supports multimodal text+image input
- Assessment:
  - Strong candidate for Gemini + Vertex support from one SDK surface
  - Good leverage because it covers both direct Gemini API and Vertex-hosted access
- Recommendation: use for Gemini/Vertex adapters instead of custom HTTP implementation

### 4. AWS SDK for Go v2
- Repo: `aws/aws-sdk-go-v2`
- Assessment:
  - Official and likely the right base for Bedrock runtime support
  - Not a dedicated LLM abstraction; requires a Bedrock-specific adapter in yoagent
- Recommendation: use as the Bedrock transport foundation when Bedrock becomes priority

### 5. Azure SDK for Go
- Repo: `Azure/azure-sdk-for-go`
- Assessment:
  - Broad Azure support, but for Azure OpenAI specifically the OpenAI-compatible path may still be the practical short-term option depending on exact API coverage needs
- Recommendation: evaluate case-by-case; do not assume it is the best first abstraction for Azure OpenAI chat/responses if OpenAI-compatible path already works

### 6. LangChainGo
- Repo: `tmc/langchaingo`
- Signal from docs:
  - general LLM application framework for Go
- Assessment:
  - Useful ecosystem project, but too high-level / opinionated to serve as the core provider transport abstraction for yoagent
  - Risk of mismatch with yoagent's event model, tool loop semantics, and need for explicit low-level control
- Recommendation: do not use as the core provider layer

## Proposed Architecture

Keep yoagent's own layers for:
- agent loop
- event stream model
- tool orchestration
- context management
- retries / interruption / queues

Use provider SDKs for:
- request/response structs
- auth
- streaming transport
- provider-native protocol evolution

Bridge them with thin yoagent adapters:
- `provider/openai_sdk.go`
- `provider/anthropic_sdk.go`
- `provider/google_genai.go`
- `provider/bedrock.go`

## Suggested Next Steps
1. Keep current thin compatibility implementation as an interim baseline.
2. Add a research-backed task to prototype one official SDK integration end-to-end.
3. Best next candidate: Anthropic official SDK, because it appears to support streaming + tools directly and provides strong value beyond current OpenAI-compatible coverage.
4. After Anthropic, implement Google Gen AI SDK integration for Gemini/Vertex.
5. Reassess whether OpenAI custom transport should be replaced with the official SDK or retained only for compatibility/simple cases.

## Bottom Line
Yes — there are mature Go libraries/SDKs worth reusing. The best strategy is **not** to replace yoagent's orchestration layer, but to replace hand-rolled provider transport logic with official SDK-backed adapters wherever practical.
