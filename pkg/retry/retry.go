// Package retry provides a generic retry loop with exponential backoff and
// full jitter for transient-error recovery.
//
// Retry only operations that are safe to repeat: a failed attempt does not
// prove that its side effects did not happen. Use WithRetryIf to stop on
// errors that are not transient.
package retry

import (
	"context"
	"errors"
	"fmt"
	"math"
	"math/rand/v2"
	"time"
)

const (
	defaultMaxAttempts  = 3
	defaultInitialDelay = 1 * time.Second
	defaultMaxDelay     = 10 * time.Second
	defaultMultiplier   = 2.0
)

// Option configures the retry behavior.
type Option func(*config)

type config struct {
	maxAttempts  int
	initialDelay time.Duration
	maxDelay     time.Duration
	multiplier   float64
	retryIf      func(error) bool
}

// afterError wraps a retryable error with a caller-supplied wait duration,
// such as a parsed HTTP Retry-After header.
type afterError struct {
	err   error
	delay time.Duration
}

func (e *afterError) Error() string {
	return e.err.Error()
}

func (e *afterError) Unwrap() error {
	return e.err
}

// After wraps err so Do and DoValue wait delay (capped at the configured
// max delay) before the next attempt instead of computing exponential
// backoff. Passing a nil err returns nil; negative delays are treated as 0.
func After(err error, delay time.Duration) error {
	if err == nil {
		return nil
	}

	return &afterError{
		err:   err,
		delay: max(delay, 0),
	}
}

// WithMaxAttempts sets the maximum number of attempts, including the first.
// A value of 1 means no retries. Default: 3.
func WithMaxAttempts(n int) Option {
	return func(c *config) { c.maxAttempts = n }
}

// WithInitialDelay sets the base delay before the first retry. Default: 1s.
func WithInitialDelay(d time.Duration) Option {
	return func(c *config) { c.initialDelay = d }
}

// WithMaxDelay caps the backoff delay. Default: 10s.
func WithMaxDelay(d time.Duration) Option {
	return func(c *config) { c.maxDelay = d }
}

// WithMultiplier sets the exponential growth factor, which must be at
// least 1. Default: 2.
func WithMultiplier(m float64) Option {
	return func(c *config) { c.multiplier = m }
}

// WithRetryIf retries only errors for which retryable returns true; any
// other error is returned immediately. By default every error is retried.
func WithRetryIf(retryable func(error) bool) Option {
	return func(c *config) { c.retryIf = retryable }
}

func (c *config) validate() error {
	switch {
	case c.maxAttempts < 1:
		return errors.New("retry: max attempts must be at least 1")
	case c.initialDelay < 0:
		return errors.New("retry: initial delay must not be negative")
	case c.maxDelay < c.initialDelay:
		return errors.New("retry: max delay must not be less than initial delay")
	case math.IsNaN(c.multiplier) || math.IsInf(c.multiplier, 0) || c.multiplier < 1:
		return errors.New("retry: multiplier must be finite and at least 1")
	default:
		return nil
	}
}

// Do calls fn until it returns nil, it returns an error that is not
// retryable, ctx is canceled, or the maximum number of attempts is reached.
// Between attempts it sleeps for a random duration in
// [0, min(initialDelay*multiplier^retry, maxDelay)), or for the delay carried
// by After (capped at maxDelay).
//
// On exhaustion the error wraps the last failure. On cancellation it wraps
// both ctx's error and the last failure, so errors.Is reports either.
func Do(ctx context.Context, fn func(ctx context.Context) error, opts ...Option) error {
	cfg := config{
		maxAttempts:  defaultMaxAttempts,
		initialDelay: defaultInitialDelay,
		maxDelay:     defaultMaxDelay,
		multiplier:   defaultMultiplier,
	}

	for _, opt := range opts {
		opt(&cfg)
	}

	if err := cfg.validate(); err != nil {
		return err
	}

	var lastErr error

	for attempt := range cfg.maxAttempts {
		if err := ctx.Err(); err != nil {
			return canceled(err, lastErr)
		}

		lastErr = fn(ctx)
		if lastErr == nil {
			return nil
		}

		if cfg.retryIf != nil && !cfg.retryIf(lastErr) {
			return lastErr
		}

		if attempt == cfg.maxAttempts-1 {
			break
		}

		if err := sleep(ctx, nextDelay(attempt, lastErr, cfg)); err != nil {
			return canceled(err, lastErr)
		}
	}

	return fmt.Errorf("retry: after %d attempts: %w", cfg.maxAttempts, lastErr)
}

// DoValue calls fn like Do and returns the value produced by the successful
// attempt, or the zero value of T on failure.
func DoValue[T any](ctx context.Context, fn func(ctx context.Context) (T, error), opts ...Option) (T, error) {
	var value T

	err := Do(ctx, func(ctx context.Context) error {
		v, err := fn(ctx)
		if err != nil {
			return err
		}

		value = v

		return nil
	}, opts...)
	if err != nil {
		var zero T

		return zero, err
	}

	return value, nil
}

// nextDelay chooses the delay before the next attempt, preferring an explicit
// After hint (capped at cfg.maxDelay) over full-jitter exponential backoff.
func nextDelay(attempt int, lastErr error, cfg config) time.Duration {
	if after, ok := errors.AsType[*afterError](lastErr); ok {
		return min(after.delay, cfg.maxDelay)
	}

	return backoff(attempt, cfg)
}

// canceled reports that retrying stopped because of ctxErr.
func canceled(ctxErr, lastErr error) error {
	if lastErr == nil {
		return ctxErr
	}

	return fmt.Errorf("retry: %w: last error: %w", ctxErr, lastErr)
}

// sleep waits for d or until ctx is canceled.
func sleep(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()

	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

// backoff returns the full-jitter delay before the retry that follows the
// given zero-based attempt.
func backoff(attempt int, cfg config) time.Duration {
	if cfg.initialDelay <= 0 || cfg.maxDelay <= 0 {
		return 0
	}

	ceiling := cfg.maxDelay

	// Comparing as floats keeps an exponential overflow from wrapping.
	if exponential := float64(cfg.initialDelay) * math.Pow(cfg.multiplier, float64(attempt)); exponential < float64(cfg.maxDelay) {
		ceiling = time.Duration(exponential)
	}

	if ceiling <= 0 {
		return 0
	}

	return time.Duration(rand.Int64N(int64(ceiling)))
}
