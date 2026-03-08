package config

import (
	"fmt"
	"os"

	"gopkg.in/yaml.v3"
)

type MeshConfig struct {
	Mesh struct {
		MaxHopCount    int             `yaml:"max_hop_count"`
		Metrics        MetricsConfig   `yaml:"metrics"`
		Services       []ServiceConfig `yaml:"services"`
		CircuitBreaker CBConfig        `yaml:"circuit_breaker"`
		Retry          RetryConfig     `yaml:"retry"`
		Traffic        TrafficConfig   `yaml:"traffic"`
	} `yaml:"mesh"`
}

type MetricsConfig struct {
	Port int `yaml:"port"`
}

type ServiceConfig struct {
	Name            string   `yaml:"name"`
	FailureRate     float64  `yaml:"failure_rate"`
	LatencyMs       int      `yaml:"latency_ms"`
	LatencyJitterMs int      `yaml:"latency_jitter_ms"`
	Dependencies    []string `yaml:"dependencies"`
}

type CBConfig struct {
	FailureThreshold int `yaml:"failure_threshold"`
	SuccessThreshold int `yaml:"success_threshold"`
	TimeoutSeconds   int `yaml:"timeout_seconds"`
}

type RetryConfig struct {
	MaxAttempts        int     `yaml:"max_attempts"`
	InitialBackoffMs   int     `yaml:"initial_backoff_ms"`
	MaxBackoffMs       int     `yaml:"max_backoff_ms"`
	BackoffMultiplier  float64 `yaml:"backoff_multiplier"`
	JitterFraction     float64 `yaml:"jitter_fraction"`
	RetryBudgetPercent int     `yaml:"retry_budget_percent"`
}

type TrafficConfig struct {
	RPS             int    `yaml:"rps"`
	DurationSeconds int    `yaml:"duration_seconds"`
	EntryPoint      string `yaml:"entry_point"`
}

type ChaosConfig struct {
	Scenarios []ChaosScenario `yaml:"scenarios"`
}

type ChaosScenario struct {
	Name              string    `yaml:"name"`
	Description       string    `yaml:"description"`
	Target            string    `yaml:"target"`
	Fault             FaultSpec `yaml:"fault"`
	StartAfterSeconds int       `yaml:"start_after_seconds"`
	DurationSeconds   int       `yaml:"duration_seconds"`
}

type FaultSpec struct {
	Type           string  `yaml:"type"`
	ExtraLatencyMs int     `yaml:"extra_latency_ms"`
	FailureRate    float64 `yaml:"failure_rate"`
}

func Load(meshPath, chaosPath string) (*MeshConfig, *ChaosConfig, error) {
	meshData, err := os.ReadFile(meshPath)
	if err != nil {
		return nil, nil, fmt.Errorf("reading mesh config %s: %w", meshPath, err)
	}
	var mc MeshConfig
	if err := yaml.Unmarshal(meshData, &mc); err != nil {
		return nil, nil, fmt.Errorf("parsing mesh config: %w", err)
	}

	if err := validate(&mc); err != nil {
		return nil, nil, err
	}

	applyDefaults(&mc)

	var cc *ChaosConfig
	if chaosPath != "" {
		chaosData, err := os.ReadFile(chaosPath)
		if err != nil {
			return nil, nil, fmt.Errorf("reading chaos config %s: %w", chaosPath, err)
		}
		cc = &ChaosConfig{}
		if err := yaml.Unmarshal(chaosData, cc); err != nil {
			return nil, nil, fmt.Errorf("parsing chaos config: %w", err)
		}
	}

	return &mc, cc, nil
}

func validate(mc *MeshConfig) error {
	names := make(map[string]bool)
	for _, svc := range mc.Mesh.Services {
		if svc.Name == "" {
			return fmt.Errorf("service with empty name found")
		}
		if names[svc.Name] {
			return fmt.Errorf("duplicate service name: %q", svc.Name)
		}
		names[svc.Name] = true
	}

	for _, svc := range mc.Mesh.Services {
		for _, dep := range svc.Dependencies {
			if !names[dep] {
				return fmt.Errorf("service %q depends on %q, but no service named %q is defined",
					svc.Name, dep, dep)
			}
		}
	}

	// build adjacency list and check for cycles
	adj := make(map[string][]string)
	for _, svc := range mc.Mesh.Services {
		adj[svc.Name] = svc.Dependencies
	}
	if cycle := detectCycle(adj); cycle != nil {
		return fmt.Errorf("dependency cycle detected: %v", cycle)
	}

	if mc.Mesh.Traffic.EntryPoint != "" && !names[mc.Mesh.Traffic.EntryPoint] {
		return fmt.Errorf("entry_point %q is not a defined service", mc.Mesh.Traffic.EntryPoint)
	}

	return nil
}

func detectCycle(adj map[string][]string) []string {
	const (
		white = 0
		gray  = 1
		black = 2
	)
	color := make(map[string]int)
	parent := make(map[string]string)

	var dfs func(node string) []string
	dfs = func(node string) []string {
		color[node] = gray
		for _, neighbor := range adj[node] {
			if color[neighbor] == gray {
				// reconstruct cycle
				path := []string{neighbor, node}
				cur := node
				for cur != neighbor {
					cur = parent[cur]
					path = append(path, cur)
				}
				// reverse
				for i, j := 0, len(path)-1; i < j; i, j = i+1, j-1 {
					path[i], path[j] = path[j], path[i]
				}
				return path
			}
			if color[neighbor] == white {
				parent[neighbor] = node
				if cycle := dfs(neighbor); cycle != nil {
					return cycle
				}
			}
		}
		color[node] = black
		return nil
	}

	for node := range adj {
		if color[node] == white {
			if cycle := dfs(node); cycle != nil {
				return cycle
			}
		}
	}
	return nil
}

func applyDefaults(mc *MeshConfig) {
	if mc.Mesh.MaxHopCount == 0 {
		mc.Mesh.MaxHopCount = 10
	}
	if mc.Mesh.Metrics.Port == 0 {
		mc.Mesh.Metrics.Port = 9090
	}
	if mc.Mesh.CircuitBreaker.FailureThreshold == 0 {
		mc.Mesh.CircuitBreaker.FailureThreshold = 5
	}
	if mc.Mesh.CircuitBreaker.SuccessThreshold == 0 {
		mc.Mesh.CircuitBreaker.SuccessThreshold = 3
	}
	if mc.Mesh.CircuitBreaker.TimeoutSeconds == 0 {
		mc.Mesh.CircuitBreaker.TimeoutSeconds = 30
	}
	if mc.Mesh.Retry.MaxAttempts == 0 {
		mc.Mesh.Retry.MaxAttempts = 3
	}
	if mc.Mesh.Retry.InitialBackoffMs == 0 {
		mc.Mesh.Retry.InitialBackoffMs = 100
	}
	if mc.Mesh.Retry.MaxBackoffMs == 0 {
		mc.Mesh.Retry.MaxBackoffMs = 2000
	}
	if mc.Mesh.Retry.BackoffMultiplier == 0 {
		mc.Mesh.Retry.BackoffMultiplier = 2.0
	}
	if mc.Mesh.Retry.JitterFraction == 0 {
		mc.Mesh.Retry.JitterFraction = 0.1
	}
	if mc.Mesh.Retry.RetryBudgetPercent == 0 {
		mc.Mesh.Retry.RetryBudgetPercent = 20
	}
	if mc.Mesh.Traffic.RPS == 0 {
		mc.Mesh.Traffic.RPS = 50
	}
	if mc.Mesh.Traffic.DurationSeconds == 0 {
		mc.Mesh.Traffic.DurationSeconds = 120
	}
}
