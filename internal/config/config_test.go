package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadValidConfig(t *testing.T) {
	dir := t.TempDir()
	meshPath := filepath.Join(dir, "mesh.yaml")
	err := os.WriteFile(meshPath, []byte(`
mesh:
  services:
    - name: frontend
      failure_rate: 0.01
      latency_ms: 5
      dependencies:
        - backend
    - name: backend
      failure_rate: 0.02
      latency_ms: 10
      dependencies: []
  traffic:
    entry_point: frontend
`), 0644)
	if err != nil {
		t.Fatal(err)
	}

	mc, cc, err := Load(meshPath, "")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cc != nil {
		t.Fatal("expected nil chaos config")
	}
	if len(mc.Mesh.Services) != 2 {
		t.Fatalf("expected 2 services, got %d", len(mc.Mesh.Services))
	}
	// check defaults applied
	if mc.Mesh.MaxHopCount != 10 {
		t.Fatalf("expected default max_hop_count 10, got %d", mc.Mesh.MaxHopCount)
	}
	if mc.Mesh.Metrics.Port != 9090 {
		t.Fatalf("expected default metrics port 9090, got %d", mc.Mesh.Metrics.Port)
	}
}

func TestLoadRejectsDuplicateNames(t *testing.T) {
	dir := t.TempDir()
	meshPath := filepath.Join(dir, "mesh.yaml")
	os.WriteFile(meshPath, []byte(`
mesh:
  services:
    - name: svc
      dependencies: []
    - name: svc
      dependencies: []
`), 0644)

	_, _, err := Load(meshPath, "")
	if err == nil {
		t.Fatal("expected error for duplicate names")
	}
}

func TestLoadRejectsDanglingDependency(t *testing.T) {
	dir := t.TempDir()
	meshPath := filepath.Join(dir, "mesh.yaml")
	os.WriteFile(meshPath, []byte(`
mesh:
  services:
    - name: frontend
      dependencies:
        - nonexistent
`), 0644)

	_, _, err := Load(meshPath, "")
	if err == nil {
		t.Fatal("expected error for dangling dependency")
	}
}

func TestLoadRejectsCycle(t *testing.T) {
	dir := t.TempDir()
	meshPath := filepath.Join(dir, "mesh.yaml")
	os.WriteFile(meshPath, []byte(`
mesh:
  services:
    - name: a
      dependencies: [b]
    - name: b
      dependencies: [c]
    - name: c
      dependencies: [a]
`), 0644)

	_, _, err := Load(meshPath, "")
	if err == nil {
		t.Fatal("expected error for dependency cycle")
	}
}

func TestLoadRejectsInvalidEntryPoint(t *testing.T) {
	dir := t.TempDir()
	meshPath := filepath.Join(dir, "mesh.yaml")
	os.WriteFile(meshPath, []byte(`
mesh:
  services:
    - name: svc
      dependencies: []
  traffic:
    entry_point: missing
`), 0644)

	_, _, err := Load(meshPath, "")
	if err == nil {
		t.Fatal("expected error for invalid entry point")
	}
}

func TestLoadWithChaosConfig(t *testing.T) {
	dir := t.TempDir()
	meshPath := filepath.Join(dir, "mesh.yaml")
	chaosPath := filepath.Join(dir, "chaos.yaml")

	os.WriteFile(meshPath, []byte(`
mesh:
  services:
    - name: svc
      dependencies: []
  traffic:
    entry_point: svc
`), 0644)

	os.WriteFile(chaosPath, []byte(`
scenarios:
  - name: test-scenario
    target: svc
    fault:
      type: crash
    start_after_seconds: 5
    duration_seconds: 10
`), 0644)

	mc, cc, err := Load(meshPath, chaosPath)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if mc == nil || cc == nil {
		t.Fatal("expected both configs to be non-nil")
	}
	if len(cc.Scenarios) != 1 {
		t.Fatalf("expected 1 scenario, got %d", len(cc.Scenarios))
	}
	if cc.Scenarios[0].Fault.Type != "crash" {
		t.Fatalf("expected fault type 'crash', got %q", cc.Scenarios[0].Fault.Type)
	}
}
