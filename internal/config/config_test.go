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
	for _, name := range []string{"LISTEN_ADDR", "REGIONS_FILE", "DEFAULT_REGION", "DNS_TIMEOUT", "SHUTDOWN_TIMEOUT", "SESSION_TIMEOUT", "DISCONNECT_TIMEOUT", "NAVIGATION_TIMEOUT", "MAX_SESSIONS", "BROWSER_PATH", "ROUTING_MODE", "EGRESS_GATEWAYS", "ROUTING_VERIFY_URL", "SESSION_TIMEOUT_MINUTES", "NAVIGATION_TIMEOUT_SECONDS", "REQUEST_TIMEOUT", "REQUEST_TIMEOUT_SECONDS", "MAX_BROWSER_SESSIONS", "WEBSHARE_USERNAME", "WEBSHARE_PASSWORD", "ALLOW_LOCAL_ROUTING_FALLBACK", "EGRESS_VERIFY_ENABLED", "PORT", "TRUSTED_PROXY_CIDRS", "RATE_LIMIT_PER_MINUTE", "RATE_LIMIT_BURST", "ROUTING_VERIFY_FALLBACK_URL", "MAX_GLOBAL_SESSIONS", "ACCOUNT_DATA_DIR", "AUTH_SESSION_TIMEOUT", "ALLOWED_ORIGINS", "AI_ENABLED", "AI_BASE_URL", "AI_MODEL", "AI_API_KEY", "AI_MAX_TOKENS", "AI_DAILY_LIMIT", "AI_TIMEOUT"} {
		t.Setenv(name, "")
	}
}

func TestDefaultsAndOverrides(t *testing.T) {
	cleanEnvironment(t)
	cfg, err := Load()
	if err != nil || cfg.ListenAddr != "127.0.0.1:8080" || cfg.DefaultRegion != "US" || cfg.DNSTimeout != 3*time.Second || len(cfg.AllowedOrigins) != 0 || len(cfg.TrustedProxyCIDRs) != 0 {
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
		"PORT":                         {"0", "65536", "invalid"},
		"TRUSTED_PROXY_CIDRS":          {"localhost", "127.0.0.1", "0.0.0.0/0", "::/0"},
		"ALLOWED_ORIGINS":              {"*", "https://*.trycloudflare.com", "*.trycloudflare.com", "null", "trycloudflare.com", "ftp://example.com", "https://user:password@example.com", "https://example.com/", "https://example.com/path", "https://example.com?", "https://example.com#", "https://example.com:0", "https://example.com:65536", "https://example.com:", "https://example.com https://other.example.com", "https://[::1", "https://[localhost]", "https://example.com, https://*.trycloudflare.com"},
		"RATE_LIMIT_PER_MINUTE":        {"0", "601", "invalid"},
		"RATE_LIMIT_BURST":             {"0", "101", "invalid"},
		"MAX_GLOBAL_SESSIONS":          {"0", "33", "invalid"},
		"AUTH_SESSION_TIMEOUT":         {"0s", "-1s", "169h", "invalid"},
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

func TestDeploymentConfiguration(t *testing.T) {
	cleanEnvironment(t)
	t.Setenv("PORT", "9000")
	t.Setenv("TRUSTED_PROXY_CIDRS", "127.0.0.1/32, ::1/128")
	t.Setenv("ALLOWED_ORIGINS", " https://resolutions-chronicle-horses-specifics.trycloudflare.com, https://BROWSER.example.com:443, http://localhost:9000 ")
	cfg, err := Load()
	if err != nil || cfg.ListenAddr != "127.0.0.1:9000" || len(cfg.TrustedProxyCIDRs) != 2 || len(cfg.AllowedOrigins) != 3 {
		t.Fatal("deployment settings not loaded", err)
	}
	if cfg.AllowedOrigins[0] != "https://resolutions-chronicle-horses-specifics.trycloudflare.com" || cfg.AllowedOrigins[1] != "https://browser.example.com" || cfg.AllowedOrigins[2] != "http://localhost:9000" {
		t.Fatal("allowed origins were not normalized", cfg.AllowedOrigins)
	}
	t.Setenv("LISTEN_ADDR", "0.0.0.0:8081")
	cfg, err = Load()
	if err != nil || cfg.ListenAddr != "0.0.0.0:8081" {
		t.Fatal("explicit bind did not take precedence", err)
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
	for _, code := range []string{"JP", "US", "GB", "DE", "ES"} {
		t.Setenv(code+"_PROXY_SERVER", "http://proxy.example.com:8080")
	}
	t.Setenv("INVALID_PROXY_SERVER", "ignored")
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.RoutingMode != "webshare" || cfg.WebshareUsername != "proxy-user" || cfg.WebsharePassword != "rotated:pass@word" ||
		len(cfg.ProxyServers) != 5 || cfg.ProxyServers["ES"] == "" ||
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

func TestAIDefaultsDisabled(t *testing.T) {
	cleanEnvironment(t)
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.AIEnabled || cfg.AIBaseURL != "" || cfg.AIModel != "" || cfg.AIAPIKey != "" || cfg.AIMaxTokens != 1024 || cfg.AIDailyLimit != 50 || cfg.AITimeout != 30*time.Second {
		t.Fatalf("unexpected AI defaults: %+v", cfg)
	}
}

func TestAIEnabledConfiguration(t *testing.T) {
	cleanEnvironment(t)
	t.Setenv("AI_ENABLED", "true")
	t.Setenv("AI_BASE_URL", " https://api.example.com/v1/ ")
	t.Setenv("AI_MODEL", " some-model ")
	t.Setenv("AI_API_KEY", "sk-local-only")
	t.Setenv("AI_MAX_TOKENS", "512")
	t.Setenv("AI_DAILY_LIMIT", "7")
	t.Setenv("AI_TIMEOUT", "45s")
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.AIEnabled || cfg.AIBaseURL != "https://api.example.com/v1" || cfg.AIModel != "some-model" || cfg.AIAPIKey != "sk-local-only" || cfg.AIMaxTokens != 512 || cfg.AIDailyLimit != 7 || cfg.AITimeout != 45*time.Second {
		t.Fatalf("AI settings not loaded: %+v", cfg)
	}
}

func TestAIInvalidSettings(t *testing.T) {
	for key, values := range map[string][]string{
		"AI_ENABLED":     {"invalid"},
		"AI_MAX_TOKENS":  {"0", "8193", "invalid"},
		"AI_DAILY_LIMIT": {"0", "10001", "invalid"},
		"AI_TIMEOUT":     {"0s", "3m", "invalid"},
	} {
		for _, value := range values {
			t.Run(key+"="+value, func(t *testing.T) {
				cleanEnvironment(t)
				t.Setenv(key, value)
				if _, err := Load(); err == nil {
					t.Fatal("invalid AI setting accepted")
				}
			})
		}
	}
	// Enabled AI requires both base URL and model.
	t.Run("enabled-without-endpoint", func(t *testing.T) {
		cleanEnvironment(t)
		t.Setenv("AI_ENABLED", "true")
		if _, err := Load(); err == nil {
			t.Fatal("enabled AI without AI_BASE_URL/AI_MODEL accepted")
		}
	})
	// Reject non-http(s) schemes, credentials, query and fragment.
	for _, bad := range []string{
		"file:///etc/passwd",
		"ftp://example.com",
		"http://user:pass@example.com",
		"https://example.com/v1?api_key=x",
		"https://example.com/v1#frag",
		"http://",
		"example.com",
	} {
		t.Run("base="+bad, func(t *testing.T) {
			cleanEnvironment(t)
			t.Setenv("AI_ENABLED", "true")
			t.Setenv("AI_BASE_URL", bad)
			t.Setenv("AI_MODEL", "m")
			if _, err := Load(); err == nil {
				t.Fatalf("invalid AI_BASE_URL accepted: %s", bad)
			}
		})
	}
}
