package main

import (
	"context"
	"flag"
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/saimanojdogiparthi/mesh-sim/internal/chaos"
	"github.com/saimanojdogiparthi/mesh-sim/internal/config"
	"github.com/saimanojdogiparthi/mesh-sim/internal/mesh"
	"github.com/saimanojdogiparthi/mesh-sim/internal/metrics"
)

func main() {
	meshCfgPath := flag.String("config", "configs/default.yaml", "path to mesh config")
	chaosCfgPath := flag.String("chaos", "", "path to chaos scenarios config (optional)")
	flag.Parse()

	log.SetFlags(log.Ltime | log.Lmicroseconds)

	meshCfg, chaosCfg, err := config.Load(*meshCfgPath, *chaosCfgPath)
	if err != nil {
		log.Fatalf("failed to load config: %v", err)
	}

	go metrics.StartServer(meshCfg.Mesh.Metrics.Port)

	m := mesh.New(meshCfg)
	if err := m.Boot(); err != nil {
		log.Fatalf("failed to boot mesh: %v", err)
	}
	defer m.Shutdown()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	go func() {
		sig := <-sigCh
		log.Printf("received signal %v, shutting down...", sig)
		cancel()
	}()

	if chaosCfg != nil && len(chaosCfg.Scenarios) > 0 {
		engine := chaos.NewEngine(chaosCfg.Scenarios, m.Nodes())
		engine.Run(ctx)
		log.Printf("chaos engine started with %d scenarios", len(chaosCfg.Scenarios))
	}

	if err := m.RunTraffic(ctx); err != nil && err != context.Canceled {
		log.Fatalf("traffic generation failed: %v", err)
	}
}
