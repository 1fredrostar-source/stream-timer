package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"stream-timer/internal/config"
	"stream-timer/internal/donations"
	"stream-timer/internal/server"
	"stream-timer/internal/timer"
	"stream-timer/internal/widget"
)

var (
	version   = "dev"
	buildTime = "unknown"
)

func main() {
	var (
		configPath = flag.String("config", "", "Path to config file (default: ./config.yaml or %APPDATA%/stream-timer/config.yaml)")
		port       = flag.Int("port", 0, "HTTP port (overrides config)")
		showVer    = flag.Bool("version", false, "Show version and exit")
	)
	flag.Parse()

	if *showVer {
		fmt.Printf("stream-timer %s (built %s)\n", version, buildTime)
		return
	}

	// Load config
	cfg, err := config.Load(*configPath)
	if err != nil {
		log.Fatalf("Config error: %v", err)
	}

	if *port != 0 {
		cfg.Server.Port = *port
	}

	// Ensure data directory exists
	dataDir := filepath.Dir(cfg.Timer.StateFile)
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		log.Fatalf("Create data dir: %v", err)
	}

	// Initialize timer engine
	tm := timer.New(cfg.Timer)
	if err := tm.LoadState(); err != nil {
		log.Printf("Warning: load timer state: %v", err)
	}

	// Initialize donation pollers
	donationMgr := donations.NewManager(cfg.Donations, tm)

	// Initialize widget renderer
	widgetRenderer := widget.NewRenderer(cfg.Widget)

	// HTTP server with WebSocket
	srv := server.New(cfg.Server, tm, donationMgr, widgetRenderer)

	// Context for graceful shutdown
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// Start donation polling
	donationMgr.Start(ctx)

	// Auto-save timer state periodically
	go func() {
		ticker := time.NewTicker(5 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if err := tm.SaveState(); err != nil {
					log.Printf("Save state error: %v", err)
				}
			}
		}
	}()

	// Start HTTP server
	go func() {
		addr := fmt.Sprintf(":%d", cfg.Server.Port)
		log.Printf("Starting server on %s", addr)
		if err := srv.Start(addr); err != nil && err != http.ErrServerClosed {
			log.Fatalf("Server error: %v", err)
		}
	}()

	// Wait for shutdown signal
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	<-sigCh

	log.Println("Shutting down...")
	cancel()

	// Final save
	if err := tm.SaveState(); err != nil {
		log.Printf("Final save error: %v", err)
	}

	// Graceful server shutdown
	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer shutdownCancel()
	srv.Stop(shutdownCtx)

	log.Println("Bye!")
}