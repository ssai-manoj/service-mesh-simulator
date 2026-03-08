# mesh-sim

A service mesh simulator that models microservice communication patterns over real gRPC connections. Useful for experimenting with resilience patterns (circuit breakers, retries with backoff) and chaos engineering without deploying actual infrastructure.

## What it does

Spins up a configurable mesh of simulated microservices, each running a gRPC server on localhost. Services call their dependencies over real TCP connections, so the circuit breaker and retry logic are exercised against actual network calls -- not mocked channels.

The default topology:

```
                    api-gateway
                   /           \
          user-service      order-service
              |             /           \
           user-db   inventory-svc   payment-svc
                         |
                    inventory-db
```

Each node has configurable failure rates and latencies. A traffic generator sends requests to the entry point at a configurable RPS. Chaos scenarios can inject faults (crashes, latency spikes, elevated error rates) at scheduled times.

## Prerequisites

- Go 1.21+
- protoc (Protocol Buffers compiler)
- protoc-gen-go, protoc-gen-go-grpc

```bash
brew install protobuf
go install google.golang.org/protobuf/cmd/protoc-gen-go@latest
go install google.golang.org/grpc/cmd/protoc-gen-go-grpc@latest
```

## Build and run

```bash
# normal run (50 rps for 2 minutes)
make run

# with chaos scenarios
make run-chaos

# just build
make build
```

## Metrics

Prometheus metrics are exposed at `http://localhost:9090/metrics`. Available metrics:

| Metric | Type | Labels | Description |
|--------|------|--------|-------------|
| `meshsim_requests_total` | counter | node, source, status | Total requests per node |
| `meshsim_request_duration_seconds` | histogram | node, source | Request latency distribution |
| `meshsim_circuit_breaker_state` | gauge | from, to | Current breaker state (0=closed, 1=half-open, 2=open) |
| `meshsim_circuit_breaker_transitions_total` | counter | from_node, to_node, from_state, to_state | State transition count |
| `meshsim_retry_attempts_total` | counter | from, to, attempt | Retry attempts per edge |
| `meshsim_chaos_active` | gauge | scenario, target, fault_type | Whether a chaos scenario is active |

Quick check:

```bash
curl -s localhost:9090/metrics | grep meshsim
```

## Configuration

Mesh topology is defined in `configs/default.yaml`. Each service has:

- `failure_rate`: probability of returning an error (0.0 to 1.0)
- `latency_ms`: base processing time
- `latency_jitter_ms`: random variation added to latency
- `dependencies`: list of downstream services to call

Circuit breaker and retry settings are global (applied to every edge in the mesh).

Chaos scenarios are defined in `configs/chaos_scenarios.yaml`. Each scenario specifies:

- `target`: which service to hit
- `fault.type`: `crash`, `latency`, or `error_rate`
- `start_after_seconds`: delay before activating
- `duration_seconds`: how long the fault lasts

## Architecture notes

All services run as goroutines in a single process. This keeps things simple (one binary, one metrics endpoint, no orchestration) while still exercising real gRPC networking on localhost. The circuit breaker operates per-edge (from -> to), not per-node, which matches how real service meshes work.

Downstream failures cause partial degradation, not full failure propagation. If the payment service is down, the API gateway still returns a response -- it just includes the downstream error in the response tree.
