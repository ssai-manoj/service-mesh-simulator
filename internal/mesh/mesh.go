package mesh

import (
	"context"
	"fmt"
	"log"
	"sync"
	"sync/atomic"
	"time"

	"github.com/google/uuid"
	"github.com/saimanojdogiparthi/mesh-sim/internal/config"
	"github.com/saimanojdogiparthi/mesh-sim/internal/node"
	pb "github.com/saimanojdogiparthi/mesh-sim/proto/meshpb"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

type Mesh struct {
	cfg      *config.MeshConfig
	nodes    map[string]*node.ServiceNode
}

func New(cfg *config.MeshConfig) *Mesh {
	return &Mesh{
		cfg:   cfg,
		nodes: make(map[string]*node.ServiceNode),
	}
}

// Boot creates all service nodes, starts their gRPC servers, and wires dependencies.
func (m *Mesh) Boot() error {
	// phase 1: create and start all nodes
	for _, svcCfg := range m.cfg.Mesh.Services {
		n := node.NewServiceNode(svcCfg, m.cfg.Mesh.CircuitBreaker, m.cfg.Mesh.Retry, m.cfg.Mesh.MaxHopCount)
		if err := n.Start(); err != nil {
			return fmt.Errorf("starting node %s: %w", svcCfg.Name, err)
		}
		m.nodes[svcCfg.Name] = n
	}

	// phase 2: wire dependencies (needs all addresses resolved first)
	for _, n := range m.nodes {
		if err := n.Wire(m.nodes, m.cfg.Mesh.CircuitBreaker); err != nil {
			return fmt.Errorf("wiring node %s: %w", n.Name, err)
		}
	}

	log.Printf("mesh booted: %d services running", len(m.nodes))
	return nil
}

// RunTraffic sends requests to the entry point at the configured rate.
func (m *Mesh) RunTraffic(ctx context.Context) error {
	entryName := m.cfg.Mesh.Traffic.EntryPoint
	entry, ok := m.nodes[entryName]
	if !ok {
		return fmt.Errorf("entry point %q not found in mesh", entryName)
	}

	conn, err := grpc.NewClient(entry.Addr,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	if err != nil {
		return fmt.Errorf("dialing entry point: %w", err)
	}
	defer conn.Close()
	client := pb.NewMeshNodeClient(conn)

	rps := m.cfg.Mesh.Traffic.RPS
	interval := time.Second / time.Duration(rps)
	duration := time.Duration(m.cfg.Mesh.Traffic.DurationSeconds) * time.Second

	log.Printf("generating traffic: %d rps to %s for %s", rps, entryName, duration)

	deadline := time.After(duration)
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	var wg sync.WaitGroup
	var sent, succeeded, failed atomic.Int64

	for {
		select {
		case <-ctx.Done():
			wg.Wait()
			log.Printf("traffic stopped: sent=%d succeeded=%d failed=%d",
				sent.Load(), succeeded.Load(), failed.Load())
			return ctx.Err()
		case <-deadline:
			wg.Wait()
			log.Printf("traffic complete: sent=%d succeeded=%d failed=%d",
				sent.Load(), succeeded.Load(), failed.Load())
			return nil
		case <-ticker.C:
			wg.Add(1)
			sent.Add(1)
			go func() {
				defer wg.Done()
				reqCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
				defer cancel()

				resp, err := client.HandleRequest(reqCtx, &pb.NodeRequest{
					RequestId: uuid.New().String(),
					Source:    "external",
					HopCount:  0,
				})
				if err != nil {
					failed.Add(1)
					return
				}
				if resp.Success {
					succeeded.Add(1)
				} else {
					failed.Add(1)
				}
			}()
		}
	}
}

// Shutdown gracefully stops all nodes.
func (m *Mesh) Shutdown() {
	log.Println("shutting down mesh...")
	for _, n := range m.nodes {
		n.Stop()
	}
	log.Println("mesh shutdown complete")
}

// Nodes returns the node map (used by the chaos engine).
func (m *Mesh) Nodes() map[string]*node.ServiceNode {
	return m.nodes
}
