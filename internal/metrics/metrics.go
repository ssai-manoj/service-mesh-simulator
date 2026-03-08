package metrics

import (
	"fmt"
	"log"
	"net/http"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

var (
	RequestsTotal = prometheus.NewCounterVec(
		prometheus.CounterOpts{
			Name: "meshsim_requests_total",
			Help: "Total number of requests handled by each node",
		},
		[]string{"node", "source", "status"},
	)

	RequestDuration = prometheus.NewHistogramVec(
		prometheus.HistogramOpts{
			Name:    "meshsim_request_duration_seconds",
			Help:    "Request duration in seconds (node processing time only)",
			Buckets: prometheus.DefBuckets,
		},
		[]string{"node", "source"},
	)

	CircuitBreakerState = prometheus.NewGaugeVec(
		prometheus.GaugeOpts{
			Name: "meshsim_circuit_breaker_state",
			Help: "Current circuit breaker state: 0=closed, 1=half-open, 2=open",
		},
		[]string{"from", "to"},
	)

	CircuitBreakerTransitions = prometheus.NewCounterVec(
		prometheus.CounterOpts{
			Name: "meshsim_circuit_breaker_transitions_total",
			Help: "Number of circuit breaker state transitions",
		},
		[]string{"from_node", "to_node", "from_state", "to_state"},
	)

	RetryAttempts = prometheus.NewCounterVec(
		prometheus.CounterOpts{
			Name: "meshsim_retry_attempts_total",
			Help: "Total retry attempts per node pair",
		},
		[]string{"from", "to", "attempt"},
	)

	ChaosEventsActive = prometheus.NewGaugeVec(
		prometheus.GaugeOpts{
			Name: "meshsim_chaos_active",
			Help: "Whether a chaos scenario is currently active for a target",
		},
		[]string{"scenario", "target", "fault_type"},
	)
)

func init() {
	prometheus.MustRegister(
		RequestsTotal,
		RequestDuration,
		CircuitBreakerState,
		CircuitBreakerTransitions,
		RetryAttempts,
		ChaosEventsActive,
	)
}

func StartServer(port int) {
	mux := http.NewServeMux()
	mux.Handle("/metrics", promhttp.Handler())

	addr := fmt.Sprintf(":%d", port)
	log.Printf("metrics server listening on %s", addr)
	if err := http.ListenAndServe(addr, mux); err != nil {
		log.Fatalf("metrics server failed: %v", err)
	}
}
