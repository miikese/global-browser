package config

import (
	"os"
	"strings"
	"testing"
	"time"
)

func cleanEnvironment(t *testing.T) {
	t.Helper()
	for _, entry := range os.Environ() {
		name, _, _ := strings.Cut(entry, "=")
		if strings.HasSuffix(name, "_PROXY_SERVER") {
			t.Setenv(name, "")
		}
	}
	for _, name := range []string{"LISTEN_ADDR", "REGIONS_FILE", "DEFAULT_REGION", "DNS_TIMEOUT", "SHUTDOWN_TIMEOUT", "SESSION_TIMEOUT", "DISCONNECT_TIMEOUT", "NAVIGATION_TIMEOUT", "MAX_SESSIONS", "BROWSER_PATH", "ROUTING_MODE", "EGRESS_GATEWAYS", "ROUTING_VERIFY_URL", "SESSION_TIMEOUT_MINUTES", "NAVIGATION_TIMEOUT_SECONDS", "REQUEST_TIMEOUT", "REQUEST_TIMEOUT_SECONDS", "MAX_BROWSER_SESSIONS", "WEBSHARE_USERNAME", "WEBSHARE_PASSWORD", "ALLOW_LOCAL_ROUTING_FALLBACK", "EGRESS_VERIFY_ENABLED"} {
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
		"LISTEN_ADDR":                  {":8080", "localhost:8080", "127.0.0.1:0", "127.0.0.1:65536", "invalid"},
		"DNS_TIMEOUT":                  {"0s", "-1s", "11s", "invalid"},
		"SHUTDOWN_TIMEOUT":             {"0s", "61s", "invalid"},
		"SESSION_TIMEOUT":              {"0s", "25h", "invalid"},
		"DISCONNECT_TIMEOUT":           {"-1s", "11m"},
		"NAVIGATION_TIMEOUT":           {"0s", "61s"},
		"ROUTING_MODE":                 {"invalid"},
		"MAX_SESSIONS":                 {"0", "33", "invalid"},
		"MAX_BROWSER_SESSIONS":         {"0", "33", "invalid"},
		"SESSION_TIMEOUT_MINUTES":      {"0", "1441", "1.5", "invalid", "9223372036854775807"},
		"NAVIGATION_TIMEOUT_SECONDS":   {"0", "61", "1.5", "invalid"},
		"REQUEST_TIMEOUT":              {"0s", "61s", "invalid"},
		"REQUEST_TIMEOUT_SECONDS":      {"0", "61", "invalid"},
		"ALLOW_LOCAL_ROUTING_FALLBACK": {"true", "invalid"},
		"EGRESS_VERIFY_ENABLED":        {"false", "invalid"},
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

func TestWebshareEnvironmentAndNumericAliases(t *testing.T) {
	cleanEnvironment(t)
	for key, value := range map[string]string{
		"ROUTING_MODE": "webshare", "WEBSHARE_USERNAME": "proxy-user", "WEBSHARE_PASSWORD": "rotated:pass@word",
		"SESSION_TIMEOUT_MINUTES": "15", "MAX_BROWSER_SESSIONS": "5", "NAVIGATION_TIMEOUT_SECONDS": "30", "REQUEST_TIMEOUT_SECONDS": "30",
		"ALLOW_LOCAL_ROUTING_FALLBACK": "false", "EGRESS_VERIFY_ENABLED": "true",
	} {
		t.Setenv(key, value)
	}
	for _, code := range []string{"JP", "US", "GB", "DE", "ES", "PL", "CA"} {
		t.Setenv(code+"_PROXY_SERVER", "http://proxy.example.com:8080")
	}
	t.Setenv("INVALID_PROXY_SERVER", "ignored")
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.RoutingMode != "webshare" || cfg.WebshareUsername != "proxy-user" || cfg.WebsharePassword != "rotated:pass@word" ||
		len(cfg.ProxyServers) != 7 || cfg.ProxyServers["ES"] == "" || cfg.ProxyServers["PL"] == "" ||
		cfg.SessionTimeout != 15*time.Minute || cfg.MaxSessions != 5 || cfg.NavigationTimeout != 30*time.Second || cfg.RequestTimeout != 30*time.Second {
		t.Fatal("Webshare settings or numeric aliases were not loaded")
	}
}

func TestAliasConflicts(t *testing.T) {
	for _, tc := range []struct{ key, alias, original, equal, conflict string }{
		{"SESSION_TIMEOUT", "SESSION_TIMEOUT_MINUTES", "15m", "15", "16"},
		{"NAVIGATION_TIMEOUT", "NAVIGATION_TIMEOUT_SECONDS", "30s", "30", "31"},
		{"REQUEST_TIMEOUT", "REQUEST_TIMEOUT_SECONDS", "30s", "30", "31"},
		{"MAX_SESSIONS", "MAX_BROWSER_SESSIONS", "5", "5", "6"},
	} {
		t.Run(tc.alias, func(t *testing.T) {
			cleanEnvironment(t)
			t.Setenv(tc.key, tc.original)
			t.Setenv(tc.alias, tc.equal)
			if _, err := Load(); err != nil {
				t.Fatal(err)
			}
			t.Setenv(tc.alias, tc.conflict)
			if _, err := Load(); err == nil {
				t.Fatal("conflicting settings accepted")
			}
		})
	}
}
