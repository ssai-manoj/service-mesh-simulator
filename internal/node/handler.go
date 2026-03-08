package node

import (
	"context"
	"math/rand"
	"time"

	"github.com/saimanojdogiparthi/mesh-sim/internal/circuit"
	"github.com/saimanojdogiparthi/mesh-sim/internal/metrics"
	"github.com/saimanojdogiparthi/mesh-sim/internal/retry"
	pb "github.com/saimanojdogiparthi/mesh-sim/proto/meshpb"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func (n *ServiceNode) HandleRequest(ctx context.Context, req *pb.NodeRequest) (*pb.NodeResponse, error) {
	start := time.Now()

	if n.isCrashed() {
		metrics.RequestsTotal.WithLabelValues(n.Name, req.Source, "error").Inc()
		return nil, status.Errorf(codes.Unavailable, "node %s is crashed", n.Name)
	}

	if req.HopCount > int32(n.MaxHopCount) {
		metrics.RequestsTotal.WithLabelValues(n.Name, req.Source, "error").Inc()
		return nil, status.Errorf(codes.ResourceExhausted,
			"hop count %d exceeds max %d (possible loop)", req.HopCount, n.MaxHopCount)
	}

	// simulate processing latency
	latency := n.effectiveLatency()
	time.Sleep(latency)

	// simulate failure based on configured rate
	failRate := n.effectiveFailureRate()
	if rand.Float64() < failRate {
		metrics.RequestsTotal.WithLabelValues(n.Name, req.Source, "error").Inc()
		elapsed := time.Since(start)
		metrics.RequestDuration.WithLabelValues(n.Name, req.Source).Observe(elapsed.Seconds())
		return nil, status.Errorf(codes.Internal,
			"node %s: simulated failure (rate=%.2f)", n.Name, failRate)
	}

	// call downstream dependencies
	var downstreamResponses []*pb.NodeResponse
	for depName, client := range n.clients {
		breaker := n.breakers[depName]
		budget := n.retryBudgets[depName]

		var depResp *pb.NodeResponse
		err := retry.Do(ctx, n.retryCfg, budget, n.Name, depName, func() error {
			if !breaker.Allow() {
				return circuit.ErrCircuitOpen
			}

			resp, callErr := client.HandleRequest(ctx, &pb.NodeRequest{
				RequestId: req.RequestId,
				Source:    n.Name,
				HopCount:  req.HopCount + 1,
			})

			if callErr != nil {
				breaker.RecordFailure()
				return callErr
			}

			breaker.RecordSuccess()
			depResp = resp
			return nil
		})

		if err != nil {
			// downstream failed after retries -- record it but keep going.
			// partial degradation is more realistic than total failure.
			downstreamResponses = append(downstreamResponses, &pb.NodeResponse{
				NodeName:     depName,
				Success:      false,
				ErrorMessage: err.Error(),
			})
		} else {
			downstreamResponses = append(downstreamResponses, depResp)
		}
	}

	elapsed := time.Since(start)
	metrics.RequestsTotal.WithLabelValues(n.Name, req.Source, "success").Inc()
	metrics.RequestDuration.WithLabelValues(n.Name, req.Source).Observe(elapsed.Seconds())

	return &pb.NodeResponse{
		NodeName:            n.Name,
		LatencyMs:           latency.Milliseconds(),
		Success:             true,
		DownstreamResponses: downstreamResponses,
	}, nil
}

func (n *ServiceNode) HealthCheck(_ context.Context, _ *pb.HealthCheckRequest) (*pb.HealthCheckResponse, error) {
	return &pb.HealthCheckResponse{
		NodeName: n.Name,
		Healthy:  !n.isCrashed(),
	}, nil
}
