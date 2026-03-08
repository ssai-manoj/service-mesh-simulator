package chaos

import (
	"context"
	"log"
	"time"

	"github.com/saimanojdogiparthi/mesh-sim/internal/config"
	"github.com/saimanojdogiparthi/mesh-sim/internal/metrics"
	"github.com/saimanojdogiparthi/mesh-sim/internal/node"
)

type Engine struct {
	scenarios []config.ChaosScenario
	nodes     map[string]*node.ServiceNode
}

func NewEngine(scenarios []config.ChaosScenario, nodes map[string]*node.ServiceNode) *Engine {
	return &Engine{
		scenarios: scenarios,
		nodes:     nodes,
	}
}

// Run kicks off all chaos scenarios as background goroutines.
// Each one waits its configured delay, applies the fault, waits the duration, then removes it.
func (e *Engine) Run(ctx context.Context) {
	for _, scenario := range e.scenarios {
		s := scenario
		target, ok := e.nodes[s.Target]
		if !ok {
			log.Printf("[chaos] WARNING: scenario %q targets %q, which doesn't exist -- skipping",
				s.Name, s.Target)
			continue
		}

		go func() {
			select {
			case <-ctx.Done():
				return
			case <-time.After(time.Duration(s.StartAfterSeconds) * time.Second):
			}

			log.Printf("[chaos] STARTING scenario %q: %s", s.Name, s.Description)
			metrics.ChaosEventsActive.WithLabelValues(s.Name, s.Target, s.Fault.Type).Set(1)

			applyFault(target, s.Fault)

			select {
			case <-ctx.Done():
			case <-time.After(time.Duration(s.DurationSeconds) * time.Second):
			}

			log.Printf("[chaos] ENDING scenario %q", s.Name)
			removeFault(target, s.Fault)
			metrics.ChaosEventsActive.WithLabelValues(s.Name, s.Target, s.Fault.Type).Set(0)
		}()
	}
}
