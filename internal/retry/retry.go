package retry

import (
	"context"
	"errors"
	"math/rand"
	"time"

	"github.com/yologdev/yoagent/provider"
)

// ---------------------------------------------------------------------------
// Config
// ---------------------------------------------------------------------------

// Config holds retry configuration
type Config struct {
	// MaxRetries is the maximum number of retry attempts (0 = no retries)
	MaxRetries int
	// InitialDelay is the initial delay before the first retry
	InitialDelay time.Duration
	// BackoffMultiplier is the multiplier applied to the delay after each attempt
	BackoffMultiplier float64
	// MaxDelay is the maximum delay between retries
	MaxDelay time.Duration
}

// Default returns default retry configuration
func Default() Config {
	return Config{
		MaxRetries:        3,
		InitialDelay:      time.Second,
		BackoffMultiplier: 2.0,
		MaxDelay:          30 * time.Second,
	}
}

// None returns a configuration with no retries
func None() Config {
	cfg := Default()
	cfg.MaxRetries = 0
	return cfg
}

// DelayForAttempt calculates the delay for a given attempt (1-indexed)
// Uses exponential backoff with ±20% jitter
func (c *Config) DelayForAttempt(attempt int) time.Duration {
	if c.MaxRetries == 0 {
		return 0
	}

	baseMs := float64(c.InitialDelay.Milliseconds())
	for i := 1; i < attempt; i++ {
		baseMs *= c.BackoffMultiplier
	}
	if baseMs > float64(c.MaxDelay.Milliseconds()) {
		baseMs = float64(c.MaxDelay.Milliseconds())
	}

	// Jitter: ±20%
	jitter := 0.8 + rand.Float64()*0.4
	return time.Duration(baseMs * jitter * float64(time.Millisecond))
}

// ---------------------------------------------------------------------------
// Retryable
// ---------------------------------------------------------------------------

// Retryable interface defines errors that can be retried
type Retryable interface {
	IsRetryable() bool
}

// IsRetryable checks if a provider error is retryable
func IsRetryable(err error) bool {
	var pe *provider.ProviderError
	if errors.As(err, &pe) {
		return pe.IsRetryable()
	}
	return false
}

// ---------------------------------------------------------------------------
// Do performs retry with exponential backoff
// ---------------------------------------------------------------------------

// Do executes fn with retry on transient errors
func Do(ctx context.Context, cfg Config, fn func() error) error {
	var lastErr error

	for attempt := 1; attempt <= cfg.MaxRetries+1; attempt++ {
		err := fn()
		if err == nil {
			return nil
		}

		lastErr = err

		// Check if error is retryable
		if !IsRetryable(err) {
			return err
		}

		// Don't sleep on last attempt
		if attempt > cfg.MaxRetries {
			break
		}

		// Calculate delay
		delay := cfg.DelayForAttempt(attempt)

		// Wait with context cancellation
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(delay):
		}
	}

	return lastErr
}

// DoWithRetryInfo executes fn with retry and returns retry info
func DoWithRetryInfo(ctx context.Context, cfg Config, fn func() (bool, error)) (err error, retrying bool) {
	attempts := 0

	for {
		retry, fnErr := fn()
		attempts++

		if fnErr == nil {
			return nil, false
		}

		// Check if should retry
		if !retry || attempts > cfg.MaxRetries {
			return fnErr, attempts > 1 && attempts <= cfg.MaxRetries+1
		}

		// Calculate delay
		delay := cfg.DelayForAttempt(attempts)

		// Wait with context cancellation
		select {
		case <-ctx.Done():
			return ctx.Err(), true
		case <-time.After(delay):
		}
	}
}
