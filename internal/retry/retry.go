package retry

import (
	"context"
	"fmt"
	"math"
	"math/rand"
	"strconv"
	"sync/atomic"
	"time"

	"github.com/saimanojdogiparthi/mesh-sim/internal/metrics"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type Config struct {
	MaxAttempts    int
	InitialBackoff time.Duration
	MaxBackoff     time.Duration
	Multiplier     float64
	JitterFraction float64
	RetryBudgetPct int
}

// Budget tracks what fraction of requests are retries.
type Budget struct {
	totalRequests atomic.Int64
	retryRequests atomic.Int64
	maxPct        int
}

func NewBudget(maxPct int) *Budget {
	return &Budget{maxPct: maxPct}
}

func (b *Budget) CanRetry() bool {
	total := b.totalRequests.Load()
	retries := b.retryRequests.Load()
	if total == 0 {
		return true
	}
	pct := float64(retries) / float64(total) * 100
	return pct < float64(b.maxPct)
}

func (b *Budget) RecordRequest(isRetry bool) {
	b.totalRequests.Add(1)
	if isRetry {
		b.retryRequests.Add(1)
	}
}

// Do executes fn with retry logic. Returns the last error if all attempts fail.
func Do(ctx context.Context, cfg Config, budget *Budget, from, to string, fn func() error) error {
	var lastErr error

	for attempt := 1; attempt <= cfg.MaxAttempts; attempt++ {
		isRetry := attempt > 1

		if isRetry && !budget.CanRetry() {
			return fmt.Errorf("retry budget exhausted for %s -> %s: %w", from, to, lastErr)
		}

		budget.RecordRequest(isRetry)
		metrics.RetryAttempts.WithLabelValues(from, to, strconv.Itoa(attempt)).Inc()

		lastErr = fn()
		if lastErr == nil {
			return nil
		}

		if !isRetryable(lastErr) {
			return lastErr
		}

		if attempt < cfg.MaxAttempts {
			backoff := computeBackoff(attempt, cfg)
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(backoff):
			}
		}
	}

	return fmt.Errorf("all %d attempts failed for %s -> %s: %w", cfg.MaxAttempts, from, to, lastErr)
}

func computeBackoff(attempt int, cfg Config) time.Duration {
	backoffMs := float64(cfg.InitialBackoff.Milliseconds()) *
		math.Pow(cfg.Multiplier, float64(attempt-1))

	maxMs := float64(cfg.MaxBackoff.Milliseconds())
	if backoffMs > maxMs {
		backoffMs = maxMs
	}

	jitter := backoffMs * cfg.JitterFraction * (2*rand.Float64() - 1)
	backoffMs += jitter

	if backoffMs < 0 {
		backoffMs = 0
	}

	return time.Duration(backoffMs) * time.Millisecond
}

func isRetryable(err error) bool {
	st, ok := status.FromError(err)
	if !ok {
		return false
	}
	switch st.Code() {
	case codes.Unavailable, codes.DeadlineExceeded, codes.ResourceExhausted, codes.Internal:
		return true
	default:
		return false
	}
}
