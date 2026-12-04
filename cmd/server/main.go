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

	"global-browser/internal/accounts"
	"global-browser/internal/ai"
	"global-browser/internal/api"
	"global-browser/internal/config"
	"global-browser/internal/regions"
	"global-browser/internal/routing"
	"global-browser/internal/security"
	"global-browser/internal/sessions"
	"global-browser/internal/worker"
)

func main() {
	if len(os.Args) == 2 && (os.Args[1] == "--check-config" || os.Args[1] == "--initialize-storage") {
		if err := localMaintenance(os.Args[1]); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	if len(os.Args) == 2 && os.Args[1] == "--health-check" {
		address := os.Getenv("LISTEN_ADDR")
		if address == "" {
			address = "127.0.0.1:8080"
		}
		if err := healthCheck(address); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	if len(os.Args) == 2 && os.Args[1] == "--browser-self-test" {
		ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
		defer cancel()
		failed := false
		for _, check := range worker.SelfTest(ctx, os.Getenv("BROWSER_PATH")) {
			fmt.Printf("%s: %s", check.Name, check.Status)
			if check.Code != "" {
				fmt.Printf(" — %s", check.Code)
			}
			fmt.Println()
			failed = failed || check.Status != "PASS"
		}
		if failed {
			os.Exit(1)
		}
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "--browser-worker" {
		if len(os.Args) != 4 {
			os.Exit(2)
		}
		timeout, err := time.ParseDuration(os.Args[3])
		if err != nil || timeout <= 0 {
			os.Exit(2)
		}
		if err := worker.Run(os.Args[2], timeout); err != nil {
			os.Exit(1)
		}
		return
	}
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
	accountStore, err := accounts.Open(cfg.AccountDataDir, cfg.AuthSessionTimeout)
	if err != nil {
		return err
	}
	defer accountStore.Close()
	lease, err := accountStore.AcquireServerLease()
	if err != nil {
		return err
	}
	defer lease()
	if err := accountStore.RecoverUsage(); err != nil {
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
	router, err := routing.NewWithOptions(routing.Options{
		Mode: cfg.RoutingMode, EgressGateways: cfg.EgressGateways, VerifyURL: cfg.RoutingVerifyURL, FallbackVerifyURL: cfg.RoutingVerifyFallbackURL,
		WebshareUsername: cfg.WebshareUsername, WebsharePassword: cfg.WebsharePassword,
		ProxyServers: cfg.ProxyServers, RequestTimeout: cfg.RequestTimeout,
	}, validator)
	if err != nil {
		return err
	}
	localWorker, err := worker.NewLocal(validator, cfg.BrowserPath, cfg.NavigationTimeout)
	if err != nil {
		return err
	}
	localWorker.Routing = router
	localWorker.RequestTimeout = cfg.RequestTimeout
	service := sessions.New(registry, validator, localWorker, sessions.Options{Timeout: cfg.SessionTimeout, DisconnectTimeout: cfg.DisconnectTimeout, MaxSessions: cfg.MaxSessions, MaxGlobalSessions: cfg.MaxGlobalSessions, RoutingMode: cfg.RoutingMode})
	defer service.Close()
	var aiClient *ai.Client
	if cfg.AIEnabled {
		aiClient = ai.New(cfg.AIBaseURL, cfg.AIModel, cfg.AIAPIKey, cfg.AIMaxTokens, cfg.AITimeout)
	}
	server := &http.Server{
		Addr: cfg.ListenAddr, Handler: api.New(registry, service, cfg.DefaultRegion, api.Options{Accounts: accountStore, TrustedProxyCIDRs: cfg.TrustedProxyCIDRs, AllowedOrigins: cfg.AllowedOrigins, RateLimitPerMinute: cfg.RateLimitPerMinute, RateLimitBurst: cfg.RateLimitBurst, AI: aiClient, AIDailyLimit: cfg.AIDailyLimit, AITimeout: cfg.AITimeout}),
		ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second,
		WriteTimeout: 2*cfg.RequestTimeout + 2*cfg.NavigationTimeout + 30*time.Second, IdleTimeout: 60 * time.Second,
		MaxHeaderBytes: 16 << 10,
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go accountStore.RunNotifications(ctx)
	listener, err := net.Listen("tcp", cfg.ListenAddr)
	if err != nil {
		return err
	}
	serverErr := make(chan error, 1)
	go func() { serverErr <- server.Serve(listener) }()
	logger.Info("server listening", "address", cfg.ListenAddr, "mode", cfg.RoutingMode)
	select {
	case err := <-serverErr:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	case <-ctx.Done():
		logger.Info("shutting down")
		service.Close()
		accountStore.Close()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
		defer cancel()
		if err := server.Shutdown(shutdownCtx); err != nil {
			_ = server.Close()
			return err
		}
		return nil
	}
}
