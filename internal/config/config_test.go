package config

import (
	"testing"
	"time"
)

func cleanEnvironment(t *testing.T) {
	t.Helper()
	for _, name := range []string{"LISTEN_ADDR", "REGIONS_FILE", "DEFAULT_REGION", "DNS_TIMEOUT", "SHUTDOWN_TIMEOUT", "SESSION_TIMEOUT", "DISCONNECT_TIMEOUT", "NAVIGATION_TIMEOUT", "MAX_SESSIONS", "BROWSER_PATH", "ROUTING_MODE", "EGRESS_GATEWAYS", "ROUTING_VERIFY_URL"} {
		t.Setenv(name, "")
	}
}

func TestDefaultsAndOverrides(t *testing.T) {
	cleanEnvironment(t)
	cfg, err := Load()
	if err != nil || cfg.ListenAddr != "127.0.0.1:8080" || cfg.DefaultRegion != "US" || cfg.DNSTimeout != 3*time.Second {
		t.Fatalf("unexpected defaults: %+v, %v", cfg, err)
	}
	t.Setenv("DEFAULT_REGION", "gb")
	t.Setenv("LISTEN_ADDR", "[::1]:9000")
	t.Setenv("DNS_TIMEOUT", "2s")
	t.Setenv("REGIONS_FILE", "/tmp/regions.json")
	cfg, err = Load()
	if err != nil || cfg.DefaultRegion != "GB" || cfg.ListenAddr != "[::1]:9000" || cfg.DNSTimeout != 2*time.Second || cfg.RegionsFile != "/tmp/regions.json" {
		t.Fatalf("environment overrides failed: %+v, %v", cfg, err)
	}
}

func TestInvalidSettings(t *testing.T) {
	for key, values := range map[string][]string{
		"LISTEN_ADDR":        {":8080", "localhost:8080", "127.0.0.1:0", "127.0.0.1:65536", "invalid"},
		"DNS_TIMEOUT":        {"0s", "-1s", "11s", "invalid"},
		"SHUTDOWN_TIMEOUT":   {"0s", "61s", "invalid"},
		"SESSION_TIMEOUT":    {"0s", "25h", "invalid"},
		"DISCONNECT_TIMEOUT": {"-1s", "11m"},
		"NAVIGATION_TIMEOUT": {"0s", "61s"},
		"ROUTING_MODE":       {"invalid"},
		"MAX_SESSIONS":       {"0", "33", "invalid"},
	} {
		for _, value := range values {
			t.Run(key+"="+value, func(t *testing.T) {
				cleanEnvironment(t)
				t.Setenv(key, value)
				if _, err := Load(); err == nil {
					t.Fatal("invalid setting accepted")
				}
			})
		}
	}
}
