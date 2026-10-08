package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"time"
)

// The image's liveness probe needs no shell, curl, accounts or proxy secrets.
// It always contacts loopback, never an environment-supplied remote hostname.
func healthCheck(address string) error {
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return fmt.Errorf("invalid health-check listen address")
	}
	client := &http.Client{Timeout: 3 * time.Second, Transport: &http.Transport{Proxy: nil}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	defer client.CloseIdleConnections()
	loopback := "127.0.0.1"
	if ip := net.ParseIP(host); ip != nil && ip.To4() == nil {
		loopback = "::1"
	}
	response, err := client.Get("http://" + net.JoinHostPort(loopback, port) + "/api/health")
	if err != nil {
		return fmt.Errorf("health endpoint unavailable")
	}
	defer response.Body.Close()
	var body struct {
		Status string `json:"status"`
	}
	if response.StatusCode != 200 || json.NewDecoder(io.LimitReader(response.Body, 4096)).Decode(&body) != nil || body.Status != "ok" {
		return fmt.Errorf("health endpoint not healthy")
	}
	return nil
}
