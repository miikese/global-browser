// Package config reads and validates environment-based server settings.
package config

import (
	"fmt"
	"net"
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	RoutingMode, EgressGateways, RoutingVerifyURL string
	ListenAddr                                    string
	RegionsFile                                   string
	DefaultRegion                                 string
	DNSTimeout                                    time.Duration
	ShutdownTimeout                               time.Duration
	SessionTimeout                                time.Duration
	DisconnectTimeout                             time.Duration
	NavigationTimeout                             time.Duration
	MaxSessions                                   int
	BrowserPath                                   string
}

func Load() (Config, error) {
	c := Config{
		ListenAddr:    value("LISTEN_ADDR", "127.0.0.1:8080"),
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
	if c.SessionTimeout, err = duration("SESSION_TIMEOUT", "15m", 24*time.Hour); err != nil {
		return Config{}, err
	}
	if c.DisconnectTimeout, err = duration("DISCONNECT_TIMEOUT", "1m", 10*time.Minute); err != nil {
		return Config{}, err
	}
	if c.NavigationTimeout, err = duration("NAVIGATION_TIMEOUT", "30s", time.Minute); err != nil {
		return Config{}, err
	}
	c.MaxSessions, err = strconv.Atoi(value("MAX_SESSIONS", "4"))
	if err != nil || c.MaxSessions < 1 || c.MaxSessions > 32 {
		return Config{}, fmt.Errorf("MAX_SESSIONS must be between 1 and 32")
	}
	c.RoutingMode = value("ROUTING_MODE", "local")
	if c.RoutingMode != "local" && c.RoutingMode != "provider" {
		return Config{}, fmt.Errorf("ROUTING_MODE must be local or provider")
	}
	c.EgressGateways = os.Getenv("EGRESS_GATEWAYS")
	c.RoutingVerifyURL = value("ROUTING_VERIFY_URL", "https://ipapi.co/json/")
	c.BrowserPath = os.Getenv("BROWSER_PATH")
	return c, nil
}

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
