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
	ListenAddr      string
	RegionsFile     string
	DefaultRegion   string
	DNSTimeout      time.Duration
	ShutdownTimeout time.Duration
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
