package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"global-browser/internal/api"
	"global-browser/internal/browser"
	"global-browser/internal/config"
	"global-browser/internal/regions"
	"global-browser/internal/security"
	"global-browser/internal/sessions"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if err := run(logger); err != nil {
		logger.Error("server stopped", "error", err)
		os.Exit(1)
	}
}

func run(logger *slog.Logger) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	registry, err := regions.Load(cfg.RegionsFile)
	if err != nil {
		return err
	}
	if _, ok := registry.Enabled(cfg.DefaultRegion); !ok {
		return fmt.Errorf("DEFAULT_REGION must refer to an enabled configured region")
	}
	// Prefer the Go resolver; strict errors prevent acceptance of partial A/AAAA
	// results when one query encounters a temporary failure.
	resolver := &net.Resolver{PreferGo: true, StrictErrors: true}
	validator := security.NewValidator(resolver, cfg.DNSTimeout)
	service := sessions.New(registry, validator, browser.Mock{})
	server := &http.Server{
		Addr: cfg.ListenAddr, Handler: api.New(registry, service, cfg.DefaultRegion),
		ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second,
		WriteTimeout: 15 * time.Second, IdleTimeout: 60 * time.Second,
		MaxHeaderBytes: 16 << 10,
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	listener, err := net.Listen("tcp", cfg.ListenAddr)
	if err != nil {
		return err
	}
	serverErr := make(chan error, 1)
	go func() { serverErr <- server.Serve(listener) }()
	logger.Info("server listening", "address", cfg.ListenAddr, "mode", "mock")
	select {
	case err := <-serverErr:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	case <-ctx.Done():
		logger.Info("shutting down")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
		defer cancel()
		if err := server.Shutdown(shutdownCtx); err != nil {
			_ = server.Close()
			return err
		}
		return nil
	}
}
