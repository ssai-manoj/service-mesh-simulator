package retry

import (
	"context"
	"fmt"
	"testing"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestDoSucceedsOnFirstAttempt(t *testing.T) {
	cfg := Config{
		MaxAttempts:    3,
		InitialBackoff: 10 * time.Millisecond,
		MaxBackoff:     100 * time.Millisecond,
		Multiplier:     2.0,
		JitterFraction: 0,
		RetryBudgetPct: 50,
	}
	budget := NewBudget(50)

	calls := 0
	err := Do(context.Background(), cfg, budget, "a", "b", func() error {
		calls++
		return nil
	})

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if calls != 1 {
		t.Fatalf("expected 1 call, got %d", calls)
	}
}

func TestDoRetriesOnRetryableError(t *testing.T) {
	cfg := Config{
		MaxAttempts:    3,
		InitialBackoff: 1 * time.Millisecond,
		MaxBackoff:     10 * time.Millisecond,
		Multiplier:     2.0,
		JitterFraction: 0,
		RetryBudgetPct: 80,
	}
	budget := NewBudget(80)

	calls := 0
	err := Do(context.Background(), cfg, budget, "a", "b", func() error {
		calls++
		if calls < 3 {
			return status.Errorf(codes.Unavailable, "temporary failure")
		}
		return nil
	})

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if calls != 3 {
		t.Fatalf("expected 3 calls, got %d", calls)
	}
}

func TestDoDoesNotRetryNonRetryableError(t *testing.T) {
	cfg := Config{
		MaxAttempts:    3,
		InitialBackoff: 1 * time.Millisecond,
		MaxBackoff:     10 * time.Millisecond,
		Multiplier:     2.0,
		JitterFraction: 0,
		RetryBudgetPct: 50,
	}
	budget := NewBudget(50)

	calls := 0
	err := Do(context.Background(), cfg, budget, "a", "b", func() error {
		calls++
		return status.Errorf(codes.InvalidArgument, "bad request")
	})

	if err == nil {
		t.Fatal("expected error")
	}
	if calls != 1 {
		t.Fatalf("expected 1 call (no retry on InvalidArgument), got %d", calls)
	}
}

func TestDoRespectsContext(t *testing.T) {
	cfg := Config{
		MaxAttempts:    5,
		InitialBackoff: 100 * time.Millisecond,
		MaxBackoff:     1 * time.Second,
		Multiplier:     2.0,
		JitterFraction: 0,
		RetryBudgetPct: 50,
	}
	budget := NewBudget(50)

	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()

	err := Do(ctx, cfg, budget, "a", "b", func() error {
		return status.Errorf(codes.Unavailable, "down")
	})

	if err == nil {
		t.Fatal("expected error due to context cancellation")
	}
}

func TestDoDoesNotRetryNonGRPCError(t *testing.T) {
	cfg := Config{
		MaxAttempts:    3,
		InitialBackoff: 1 * time.Millisecond,
		MaxBackoff:     10 * time.Millisecond,
		Multiplier:     2.0,
		JitterFraction: 0,
		RetryBudgetPct: 50,
	}
	budget := NewBudget(50)

	calls := 0
	err := Do(context.Background(), cfg, budget, "a", "b", func() error {
		calls++
		return fmt.Errorf("not a grpc error")
	})

	if err == nil {
		t.Fatal("expected error")
	}
	if calls != 1 {
		t.Fatalf("expected 1 call (no retry on non-gRPC), got %d", calls)
	}
}

func TestBudgetExhaustion(t *testing.T) {
	budget := NewBudget(10)

	// record 90 normal requests
	for i := 0; i < 90; i++ {
		budget.RecordRequest(false)
	}

	// 9 retries out of 99 total = 9.09%, under 10%
	for i := 0; i < 9; i++ {
		budget.RecordRequest(true)
	}

	if !budget.CanRetry() {
		t.Fatal("expected CanRetry to be true at ~9%")
	}

	// 2 more retries to push over: 11/101 = 10.89%
	budget.RecordRequest(true)
	budget.RecordRequest(true)
	if budget.CanRetry() {
		t.Fatal("expected CanRetry to be false after exceeding 10%")
	}
}
