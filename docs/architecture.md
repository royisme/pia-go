# Architecture

## Runtime loop

1. Append prompt messages into agent context.
2. Apply input filters.
3. Compact context if limits are configured.
4. Stream assistant output from the provider.
5. Emit message delta events as they arrive.
6. Extract tool calls from the assistant message.
7. Execute tools in sequential / parallel / batched mode.
8. Append tool results, handle steering/follow-up queues, and loop.

## Retry model

Provider failures are classified by `provider.ProviderError`.
Only retryable failures are retried:

- network failures
- rate limits

Backoff is exponential and bounded by `agent.RetryConfig`.

## Context model

`agent.ContextConfig` is deliberately simple:

- configurable max token budget
- pluggable compaction strategy
- default strategy favors the latest turns

The current default uses approximate token estimation rather than provider-specific accounting.
