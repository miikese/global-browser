package main

import (
	"fmt"
	"net"
	"time"

	"global-browser/internal/accounts"
	"global-browser/internal/config"
	"global-browser/internal/regions"
	"global-browser/internal/routing"
	"global-browser/internal/security"
	"global-browser/internal/worker"
)

// Maintenance uses production validation and migrations, without starting a
// server, resetting usage, creating an owner, or printing private values.
func localMaintenance(action string) error {
	if action == "--initialize-storage" {
		s, err := accounts.Open(config.AccountDataDir(), 12*time.Hour)
		if err != nil {
			return err
		}
		s.Close()
		fmt.Println("PASS account database ready; existing records preserved")
		return nil
	}
	c, err := config.Load()
	if err != nil {
		// Some parsers include their input in errors; do not expose it here.
		return fmt.Errorf("FAIL environment configuration; check numeric settings, origins and routing invariants")
	}
	r, err := regions.Load(c.RegionsFile)
	if err != nil {
		return fmt.Errorf("FAIL region configuration; check REGIONS_FILE")
	}
	if _, ok := r.Enabled(c.DefaultRegion); !ok {
		return fmt.Errorf("FAIL DEFAULT_REGION must be enabled")
	}
	v := security.NewValidator(&net.Resolver{PreferGo: true, StrictErrors: true}, c.DNSTimeout)
	_, err = routing.NewWithOptions(routing.Options{
		Mode: c.RoutingMode, EgressGateways: c.EgressGateways,
		VerifyURL: c.RoutingVerifyURL, FallbackVerifyURL: c.RoutingVerifyFallbackURL,
		WebshareUsername: c.WebshareUsername, WebsharePassword: c.WebsharePassword,
		ProxyServers: c.ProxyServers, RequestTimeout: c.RequestTimeout,
	}, v)
	if err != nil {
		return fmt.Errorf("FAIL routing configuration; check credentials, proxy endpoints and public verification DNS with ./scripts/test-proxy.sh")
	}
	if _, err = worker.ResolveChromium(c.BrowserPath); err != nil {
		return fmt.Errorf("FAIL browser executable; install native Chrome/Chromium under /usr or /opt; leave BROWSER_PATH empty for detection")
	}
	fmt.Println("PASS environment, regions, routing configuration and browser detection")
	return nil
}
