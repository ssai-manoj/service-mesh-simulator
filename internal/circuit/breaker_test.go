package circuit

import (
	"testing"
	"time"
)

func TestBreakerStartsClosed(t *testing.T) {
	b := NewBreaker("svc-a", "svc-b", 3, 2, 5*time.Second)
	if b.CurrentState() != Closed {
		t.Fatalf("expected Closed, got %s", b.CurrentState())
	}
}

func TestBreakerOpensAfterThreshold(t *testing.T) {
	b := NewBreaker("svc-a", "svc-b", 3, 2, 5*time.Second)

	// two failures: still closed
	b.RecordFailure()
	b.RecordFailure()
	if b.CurrentState() != Closed {
		t.Fatalf("expected Closed after 2 failures, got %s", b.CurrentState())
	}

	// third failure: should open
	b.RecordFailure()
	if b.CurrentState() != Open {
		t.Fatalf("expected Open after 3 failures, got %s", b.CurrentState())
	}
}

func TestBreakerRejectsWhenOpen(t *testing.T) {
	b := NewBreaker("svc-a", "svc-b", 1, 1, time.Hour) // long timeout

	b.RecordFailure() // opens the circuit
	if b.Allow() {
		t.Fatal("expected Allow() to return false when circuit is open")
	}
}

func TestBreakerTransitionsToHalfOpen(t *testing.T) {
	b := NewBreaker("svc-a", "svc-b", 1, 2, 50*time.Millisecond)

	b.RecordFailure()
	if b.CurrentState() != Open {
		t.Fatalf("expected Open, got %s", b.CurrentState())
	}

	time.Sleep(60 * time.Millisecond)

	// after timeout, Allow() should transition to half-open
	if !b.Allow() {
		t.Fatal("expected Allow() to return true after timeout")
	}
	if b.CurrentState() != HalfOpen {
		t.Fatalf("expected HalfOpen, got %s", b.CurrentState())
	}
}

func TestBreakerClosesAfterSuccessesInHalfOpen(t *testing.T) {
	b := NewBreaker("svc-a", "svc-b", 1, 2, 10*time.Millisecond)

	b.RecordFailure()
	time.Sleep(15 * time.Millisecond)
	b.Allow() // transitions to half-open

	b.RecordSuccess()
	if b.CurrentState() != HalfOpen {
		t.Fatalf("expected HalfOpen after 1 success, got %s", b.CurrentState())
	}

	b.RecordSuccess()
	if b.CurrentState() != Closed {
		t.Fatalf("expected Closed after 2 successes, got %s", b.CurrentState())
	}
}

func TestBreakerReopensOnFailureInHalfOpen(t *testing.T) {
	b := NewBreaker("svc-a", "svc-b", 1, 3, 10*time.Millisecond)

	b.RecordFailure()
	time.Sleep(15 * time.Millisecond)
	b.Allow() // half-open

	b.RecordFailure()
	if b.CurrentState() != Open {
		t.Fatalf("expected Open after failure in half-open, got %s", b.CurrentState())
	}
}

func TestSuccessResetsFailureCount(t *testing.T) {
	b := NewBreaker("svc-a", "svc-b", 3, 1, time.Hour)

	b.RecordFailure()
	b.RecordFailure()
	b.RecordSuccess() // resets counter
	b.RecordFailure()
	b.RecordFailure()

	// should still be closed -- success reset the count
	if b.CurrentState() != Closed {
		t.Fatalf("expected Closed, got %s", b.CurrentState())
	}
}
