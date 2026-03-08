package circuit

import (
	"fmt"
	"sync"
	"time"

	"github.com/saimanojdogiparthi/mesh-sim/internal/metrics"
)

type State int

const (
	Closed   State = 0
	HalfOpen State = 1
	Open     State = 2
)

func (s State) String() string {
	switch s {
	case Closed:
		return "closed"
	case HalfOpen:
		return "half-open"
	case Open:
		return "open"
	default:
		return "unknown"
	}
}

// ErrCircuitOpen is returned when the breaker refuses a request.
var ErrCircuitOpen = fmt.Errorf("circuit breaker is open")

type Breaker struct {
	mu sync.Mutex

	fromNode string
	toNode   string

	state            State
	consecutiveFails int
	consecutiveSuccs int
	failThreshold    int
	succThreshold    int
	timeout          time.Duration
	openedAt         time.Time
}

func NewBreaker(from, to string, failThreshold, succThreshold int, timeout time.Duration) *Breaker {
	b := &Breaker{
		fromNode:      from,
		toNode:        to,
		state:         Closed,
		failThreshold: failThreshold,
		succThreshold: succThreshold,
		timeout:       timeout,
	}
	metrics.CircuitBreakerState.WithLabelValues(from, to).Set(0)
	return b
}

// Allow checks whether a request should be permitted.
func (b *Breaker) Allow() bool {
	b.mu.Lock()
	defer b.mu.Unlock()

	switch b.state {
	case Closed:
		return true
	case Open:
		if time.Since(b.openedAt) > b.timeout {
			b.transition(HalfOpen)
			return true // allow probe request
		}
		return false
	case HalfOpen:
		return true
	}
	return false
}

// RecordSuccess tells the breaker a request succeeded.
func (b *Breaker) RecordSuccess() {
	b.mu.Lock()
	defer b.mu.Unlock()

	b.consecutiveFails = 0
	if b.state == HalfOpen {
		b.consecutiveSuccs++
		if b.consecutiveSuccs >= b.succThreshold {
			b.transition(Closed)
		}
	}
}

// RecordFailure tells the breaker a request failed.
func (b *Breaker) RecordFailure() {
	b.mu.Lock()
	defer b.mu.Unlock()

	b.consecutiveSuccs = 0
	b.consecutiveFails++

	switch b.state {
	case Closed:
		if b.consecutiveFails >= b.failThreshold {
			b.transition(Open)
		}
	case HalfOpen:
		b.transition(Open)
	}
}

func (b *Breaker) transition(to State) {
	from := b.state
	b.state = to
	b.consecutiveFails = 0
	b.consecutiveSuccs = 0
	if to == Open {
		b.openedAt = time.Now()
	}

	metrics.CircuitBreakerState.WithLabelValues(b.fromNode, b.toNode).Set(float64(to))
	metrics.CircuitBreakerTransitions.WithLabelValues(
		b.fromNode, b.toNode, from.String(), to.String(),
	).Inc()
}

// CurrentState returns the current breaker state.
func (b *Breaker) CurrentState() State {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.state
}
