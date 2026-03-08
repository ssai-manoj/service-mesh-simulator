package chaos

import (
	"github.com/saimanojdogiparthi/mesh-sim/internal/config"
	"github.com/saimanojdogiparthi/mesh-sim/internal/node"
)

func applyFault(n *node.ServiceNode, fault config.FaultSpec) {
	switch fault.Type {
	case "crash":
		n.Crash()
	case "latency":
		n.SetChaosLatency(fault.ExtraLatencyMs)
	case "error_rate":
		n.SetChaosFailureRate(fault.FailureRate)
	}
}

func removeFault(n *node.ServiceNode, fault config.FaultSpec) {
	switch fault.Type {
	case "crash":
		n.Recover()
	case "latency":
		n.ClearChaosLatency()
	case "error_rate":
		n.ClearChaosFailureRate()
	}
}
