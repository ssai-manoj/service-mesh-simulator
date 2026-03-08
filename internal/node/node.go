package node

import (
	"fmt"
	"log"
	"math/rand"
	"net"
	"sync"
	"time"

	"github.com/saimanojdogiparthi/mesh-sim/internal/circuit"
	"github.com/saimanojdogiparthi/mesh-sim/internal/config"
	"github.com/saimanojdogiparthi/mesh-sim/internal/retry"
	pb "github.com/saimanojdogiparthi/mesh-sim/proto/meshpb"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

type ServiceNode struct {
	pb.UnimplementedMeshNodeServer

	Name            string
	Addr            string
	FailureRate     float64
	LatencyMs       int
	LatencyJitterMs int
	DependencyNames []string
	MaxHopCount     int

	dependencies map[string]*ServiceNode
	clients      map[string]pb.MeshNodeClient
	breakers     map[string]*circuit.Breaker
	retryBudgets map[string]*retry.Budget
	retryCfg     retry.Config

	server *grpc.Server
	mu     sync.RWMutex

	chaosFailureRate    *float64
	chaosExtraLatencyMs *int
	crashed             bool
}

func NewServiceNode(cfg config.ServiceConfig, cbCfg config.CBConfig, retryCfg config.RetryConfig, maxHop int) *ServiceNode {
	return &ServiceNode{
		Name:            cfg.Name,
		FailureRate:     cfg.FailureRate,
		LatencyMs:       cfg.LatencyMs,
		LatencyJitterMs: cfg.LatencyJitterMs,
		DependencyNames: cfg.Dependencies,
		MaxHopCount:     maxHop,
		dependencies:    make(map[string]*ServiceNode),
		clients:         make(map[string]pb.MeshNodeClient),
		breakers:        make(map[string]*circuit.Breaker),
		retryBudgets:    make(map[string]*retry.Budget),
		retryCfg: retry.Config{
			MaxAttempts:    retryCfg.MaxAttempts,
			InitialBackoff: time.Duration(retryCfg.InitialBackoffMs) * time.Millisecond,
			MaxBackoff:     time.Duration(retryCfg.MaxBackoffMs) * time.Millisecond,
			Multiplier:     retryCfg.BackoffMultiplier,
			JitterFraction: retryCfg.JitterFraction,
			RetryBudgetPct: retryCfg.RetryBudgetPercent,
		},
	}
}

// Start listens on a random port and begins serving gRPC.
func (n *ServiceNode) Start() error {
	lis, err := net.Listen("tcp", "localhost:0")
	if err != nil {
		return fmt.Errorf("node %s: failed to listen: %w", n.Name, err)
	}
	n.Addr = lis.Addr().String()

	n.server = grpc.NewServer()
	pb.RegisterMeshNodeServer(n.server, n)

	go func() {
		log.Printf("[%s] serving on %s", n.Name, n.Addr)
		if err := n.server.Serve(lis); err != nil {
			log.Printf("[%s] server exited: %v", n.Name, err)
		}
	}()

	return nil
}

// Wire connects this node to its downstream dependencies. Must be called
// after all nodes have started so their addresses are known.
func (n *ServiceNode) Wire(nodes map[string]*ServiceNode, cbCfg config.CBConfig) error {
	for _, depName := range n.DependencyNames {
		dep, ok := nodes[depName]
		if !ok {
			return fmt.Errorf("node %s: dependency %s not found", n.Name, depName)
		}
		n.dependencies[depName] = dep

		conn, err := grpc.NewClient(dep.Addr,
			grpc.WithTransportCredentials(insecure.NewCredentials()),
		)
		if err != nil {
			return fmt.Errorf("node %s: dial %s at %s: %w", n.Name, depName, dep.Addr, err)
		}
		n.clients[depName] = pb.NewMeshNodeClient(conn)
		n.breakers[depName] = circuit.NewBreaker(
			n.Name, depName,
			cbCfg.FailureThreshold,
			cbCfg.SuccessThreshold,
			time.Duration(cbCfg.TimeoutSeconds)*time.Second,
		)
		n.retryBudgets[depName] = retry.NewBudget(n.retryCfg.RetryBudgetPct)
	}
	return nil
}

// Stop gracefully shuts down the gRPC server.
func (n *ServiceNode) Stop() {
	if n.server != nil {
		n.server.GracefulStop()
	}
}

// --- Chaos control ---

func (n *ServiceNode) SetChaosFailureRate(rate float64) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.chaosFailureRate = &rate
}

func (n *ServiceNode) ClearChaosFailureRate() {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.chaosFailureRate = nil
}

func (n *ServiceNode) SetChaosLatency(extraMs int) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.chaosExtraLatencyMs = &extraMs
}

func (n *ServiceNode) ClearChaosLatency() {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.chaosExtraLatencyMs = nil
}

func (n *ServiceNode) Crash() {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.crashed = true
	log.Printf("[%s] CRASHED (chaos)", n.Name)
}

func (n *ServiceNode) Recover() {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.crashed = false
	log.Printf("[%s] RECOVERED from crash", n.Name)
}

func (n *ServiceNode) effectiveFailureRate() float64 {
	n.mu.RLock()
	defer n.mu.RUnlock()
	if n.chaosFailureRate != nil {
		return *n.chaosFailureRate
	}
	return n.FailureRate
}

func (n *ServiceNode) effectiveLatency() time.Duration {
	n.mu.RLock()
	defer n.mu.RUnlock()

	base := n.LatencyMs
	jitter := 0
	if n.LatencyJitterMs > 0 {
		jitter = rand.Intn(2*n.LatencyJitterMs+1) - n.LatencyJitterMs
	}
	total := base + jitter
	if n.chaosExtraLatencyMs != nil {
		total += *n.chaosExtraLatencyMs
	}
	if total < 0 {
		total = 0
	}
	return time.Duration(total) * time.Millisecond
}

func (n *ServiceNode) isCrashed() bool {
	n.mu.RLock()
	defer n.mu.RUnlock()
	return n.crashed
}
