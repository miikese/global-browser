// Package config reads and validates environment-based server settings.
package config

import (
	"fmt"
	"net"
	"net/netip"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"global-browser/internal/security"
)

type Config struct {
	RoutingMode, EgressGateways, RoutingVerifyURL string
	RoutingVerifyFallbackURL                      string
	WebshareUsername, WebsharePassword            string
	ProxyServers                                  map[string]string
	ListenAddr                                    string
	RegionsFile                                   string
	DefaultRegion                                 string
	DNSTimeout                                    time.Duration
	ShutdownTimeout                               time.Duration
	SessionTimeout                                time.Duration
	DisconnectTimeout                             time.Duration
	NavigationTimeout                             time.Duration
	RequestTimeout                                time.Duration
	MaxSessions                                   int
	MaxGlobalSessions                             int
	AccountDataDir                                string
	AuthSessionTimeout                            time.Duration
	BrowserPath                                   string
	TrustedProxyCIDRs                             []netip.Prefix
	AllowedOrigins                                []string
	RateLimitPerMinute, RateLimitBurst            int
	AIEnabled                                     bool
	AIBaseURL                                     string
	AIModel                                       string
	AIAPIKey                                      string
	AIMaxTokens                                   int
	AIDailyLimit                                  int
	AITimeout                                     time.Duration
}

func Load() (Config, error) {
	portSetting := value("PORT", "8080")
	if n, err := strconv.Atoi(portSetting); err != nil || n < 1 || n > 65535 {
		return Config{}, fmt.Errorf("PORT must be between 1 and 65535")
	}
	c := Config{
		ListenAddr:    value("LISTEN_ADDR", net.JoinHostPort("127.0.0.1", portSetting)),
		RegionsFile:   value("REGIONS_FILE", "configs/regions.json"),
		DefaultRegion: strings.ToUpper(value("DEFAULT_REGION", "US")),
	}
	host, port, err := net.SplitHostPort(c.ListenAddr)
	if err != nil || net.ParseIP(host) == nil {
		return Config{}, fmt.Errorf("LISTEN_ADDR must be an IP address and port, e.g. 127.0.0.1:8080")
	}
	n, err := strconv.Atoi(port)
	if err != nil || n < 1 || n > 65535 {
		return Config{}, fmt.Errorf("LISTEN_ADDR port must be between 1 and 65535")
	}
	if c.DNSTimeout, err = duration("DNS_TIMEOUT", "3s", 10*time.Second); err != nil {
		return Config{}, err
	}
	if c.ShutdownTimeout, err = duration("SHUTDOWN_TIMEOUT", "5s", time.Minute); err != nil {
		return Config{}, err
	}
	if c.SessionTimeout, err = durationAlias("SESSION_TIMEOUT", "SESSION_TIMEOUT_MINUTES", "15m", time.Minute, 24*time.Hour); err != nil {
		return Config{}, err
	}
	if c.DisconnectTimeout, err = duration("DISCONNECT_TIMEOUT", "1m", 10*time.Minute); err != nil {
		return Config{}, err
	}
	if c.NavigationTimeout, err = durationAlias("NAVIGATION_TIMEOUT", "NAVIGATION_TIMEOUT_SECONDS", "30s", time.Second, time.Minute); err != nil {
		return Config{}, err
	}
	if c.RequestTimeout, err = durationAlias("REQUEST_TIMEOUT", "REQUEST_TIMEOUT_SECONDS", "30s", time.Second, time.Minute); err != nil {
		return Config{}, err
	}
	c.MaxSessions, err = integerAlias("MAX_SESSIONS", "MAX_BROWSER_SESSIONS", "4")
	if err != nil || c.MaxSessions < 1 || c.MaxSessions > 32 {
		return Config{}, fmt.Errorf("MAX_SESSIONS / MAX_BROWSER_SESSIONS must agree and be between 1 and 32")
	}
	c.MaxGlobalSessions, err = strconv.Atoi(value("MAX_GLOBAL_SESSIONS", "4"))
	if err != nil || c.MaxGlobalSessions < 1 || c.MaxGlobalSessions > 32 {
		return Config{}, fmt.Errorf("MAX_GLOBAL_SESSIONS must be between 1 and 32")
	}
	c.AccountDataDir = AccountDataDir()
	if c.AuthSessionTimeout, err = duration("AUTH_SESSION_TIMEOUT", "12h", 7*24*time.Hour); err != nil {
		return Config{}, err
	}
	c.RoutingMode = value("ROUTING_MODE", "local")
	if c.RoutingMode != "local" && c.RoutingMode != "provider" && c.RoutingMode != "webshare" {
		return Config{}, fmt.Errorf("ROUTING_MODE must be local, provider or webshare")
	}
	// These are explicit invariants: operators cannot silently disable checks or
	// turn a failed regional route into a direct connection.
	for key, want := range map[string]bool{"ALLOW_LOCAL_ROUTING_FALLBACK": false, "EGRESS_VERIFY_ENABLED": true} {
		setting, parseErr := strconv.ParseBool(value(key, strconv.FormatBool(want)))
		if parseErr != nil || setting != want {
			return Config{}, fmt.Errorf("%s must be %t", key, want)
		}
	}
	c.EgressGateways = os.Getenv("EGRESS_GATEWAYS")
	c.RoutingVerifyURL = value("ROUTING_VERIFY_URL", "https://ipapi.co/json/")
	c.RoutingVerifyFallbackURL = value("ROUTING_VERIFY_FALLBACK_URL", "https://ipwho.is/?fields=ip,country_code,success")
	for _, raw := range strings.Split(os.Getenv("ALLOWED_ORIGINS"), ",") {
		if strings.TrimSpace(raw) == "" {
			continue
		}
		origin, err := security.ParseOrigin(strings.TrimSpace(raw))
		if err != nil {
			return Config{}, fmt.Errorf("ALLOWED_ORIGINS: %w", err)
		}
		c.AllowedOrigins = append(c.AllowedOrigins, origin)
	}
	for _, raw := range strings.Split(os.Getenv("TRUSTED_PROXY_CIDRS"), ",") {
		if strings.TrimSpace(raw) == "" {
			continue
		}
		prefix, err := netip.ParsePrefix(strings.TrimSpace(raw))
		if err != nil || prefix.Bits() == 0 || prefix.Addr().Is4In6() {
			return Config{}, fmt.Errorf("TRUSTED_PROXY_CIDRS must contain explicit IPv4/IPv6 CIDRs; trusting all peers is forbidden")
		}
		c.TrustedProxyCIDRs = append(c.TrustedProxyCIDRs, prefix.Masked())
	}
	if c.RateLimitPerMinute, err = strconv.Atoi(value("RATE_LIMIT_PER_MINUTE", "30")); err != nil || c.RateLimitPerMinute < 1 || c.RateLimitPerMinute > 600 {
		return Config{}, fmt.Errorf("RATE_LIMIT_PER_MINUTE must be between 1 and 600")
	}
	if c.RateLimitBurst, err = strconv.Atoi(value("RATE_LIMIT_BURST", "10")); err != nil || c.RateLimitBurst < 1 || c.RateLimitBurst > 100 {
		return Config{}, fmt.Errorf("RATE_LIMIT_BURST must be between 1 and 100")
	}
	if c.RoutingMode == "webshare" {
		c.WebshareUsername = os.Getenv("WEBSHARE_USERNAME")
		c.WebsharePassword = os.Getenv("WEBSHARE_PASSWORD")
		c.ProxyServers = make(map[string]string)
		for _, entry := range os.Environ() {
			key, server, _ := strings.Cut(entry, "=")
			if len(key) == len("US_PROXY_SERVER") && strings.HasSuffix(key, "_PROXY_SERVER") &&
				key[0] >= 'A' && key[0] <= 'Z' && key[1] >= 'A' && key[1] <= 'Z' && server != "" {
				c.ProxyServers[key[:2]] = server
			}
		}
	}
	c.BrowserPath = os.Getenv("BROWSER_PATH")
	if err := c.loadAI(); err != nil {
		return Config{}, err
	}
	return c, nil
}

// loadAI keeps AI off by default. When enabled, the base URL must be an
// explicit HTTP(S) origin (path like /v1 allowed) so a misconfigured value
// cannot aim the server at arbitrary schemes or leak credentials in the URL.
// The API key stays environment-only.
func (c *Config) loadAI() error {
	enabled, err := strconv.ParseBool(value("AI_ENABLED", "false"))
	if err != nil {
		return fmt.Errorf("AI_ENABLED must be true or false")
	}
	c.AIEnabled = enabled
	c.AIBaseURL = strings.TrimRight(strings.TrimSpace(os.Getenv("AI_BASE_URL")), "/")
	c.AIModel = strings.TrimSpace(os.Getenv("AI_MODEL"))
	c.AIAPIKey = os.Getenv("AI_API_KEY")
	if c.AIMaxTokens, err = strconv.Atoi(value("AI_MAX_TOKENS", "1024")); err != nil || c.AIMaxTokens < 1 || c.AIMaxTokens > 8192 {
		return fmt.Errorf("AI_MAX_TOKENS must be between 1 and 8192")
	}
	if c.AIDailyLimit, err = strconv.Atoi(value("AI_DAILY_LIMIT", "50")); err != nil || c.AIDailyLimit < 1 || c.AIDailyLimit > 10000 {
		return fmt.Errorf("AI_DAILY_LIMIT must be between 1 and 10000")
	}
	if c.AITimeout, err = duration("AI_TIMEOUT", "30s", 2*time.Minute); err != nil {
		return err
	}
	if !c.AIEnabled {
		return nil
	}
	if c.AIBaseURL == "" || c.AIModel == "" {
		return fmt.Errorf("AI_ENABLED requires AI_BASE_URL and AI_MODEL")
	}
	parsed, err := url.Parse(c.AIBaseURL)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" || parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" {
		return fmt.Errorf("AI_BASE_URL must be an http(s) origin without query, fragment or credentials")
	}
	return nil
}

// Owner setup must not depend on browser/proxy settings being complete.
func AccountDataDir() string { return value("ACCOUNT_DATA_DIR", "data") }

func value(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func duration(key, fallback string, max time.Duration) (time.Duration, error) {
	d, err := time.ParseDuration(value(key, fallback))
	if err != nil || d <= 0 || d > max {
		return 0, fmt.Errorf("%s must be a positive duration no greater than %s", key, max)
	}
	return d, nil
}

// Numeric aliases accept whole units. Reject conflicting settings instead of
// silently ignoring one of the operator's values.
func durationAlias(key, alias, fallback string, unit, max time.Duration) (time.Duration, error) {
	if raw := os.Getenv(alias); raw != "" {
		n, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || n < 1 || n > int64(max/unit) {
			return 0, fmt.Errorf("%s must be a positive integer no greater than %d", alias, max/unit)
		}
		d := time.Duration(n) * unit
		if os.Getenv(key) != "" {
			other, err := duration(key, fallback, max)
			if err != nil {
				return 0, err
			}
			if other != d {
				return 0, fmt.Errorf("%s and %s must agree when both are set", key, alias)
			}
		}
		return d, nil
	}
	return duration(key, fallback, max)
}

func integerAlias(key, alias, fallback string) (int, error) {
	n, err := strconv.Atoi(value(alias, value(key, fallback)))
	if err == nil && os.Getenv(key) != "" && os.Getenv(alias) != "" {
		other, parseErr := strconv.Atoi(os.Getenv(key))
		if parseErr != nil || other != n {
			return 0, fmt.Errorf("%s and %s must agree when both are set", key, alias)
		}
	}
	return n, err
}
