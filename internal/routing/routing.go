// Package routing selects a regional egress without changing the browser engine.
package routing

import (
	"bufio"
	"context"
	"crypto/tls"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"time"

	"global-browser/internal/security"
)

var ErrUnavailable = errors.New("regional routing unavailable; configure a gateway for the selected region")
var ErrVerification = errors.New("routing verification failed; outbound IP and country could not be confirmed")

const LocalMessage = "Local routing mode — selected region does not change the external IP."

type DialFunc func(context.Context, string, string) (net.Conn, error)
type Status struct {
	Mode   string `json:"mode"`
	Status string `json:"status"`
	IP     string `json:"observed_ip,omitempty"`
	Region string `json:"observed_region,omitempty"`
}
type Route struct {
	Dial   DialFunc
	Status Status
}
type Provider interface {
	ConfigureSession(context.Context, string, string) (Route, error)
	RegionAvailable(string) bool
	Mode() string
}
type Router struct {
	mode            string
	gateways        map[string]*url.URL
	validator       *security.Validator
	verificationURL string
	gatewayDial     DialFunc
}

// Gateway URLs are environment-only, never returned to clients or logged.
// HTTPS CONNECT proxies must support IP-literal targets on ports 80 and 443.
func New(mode, raw, verificationURL string, validator *security.Validator) (*Router, error) {
	r := &Router{mode: mode, validator: validator, gateways: make(map[string]*url.URL), verificationURL: verificationURL}
	if mode == "local" {
		return r, nil
	}
	if mode != "provider" {
		return nil, errors.New("ROUTING_MODE must be local or provider")
	}
	var config map[string]string
	if json.Unmarshal([]byte(raw), &config) != nil || len(config) == 0 {
		return nil, errors.New("EGRESS_GATEWAYS must be a JSON object of gateway IDs to HTTPS proxy URLs")
	}
	for key, value := range config {
		u, err := url.Parse(value)
		if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.RawQuery != "" || u.Fragment != "" || (u.Path != "" && u.Path != "/") {
			return nil, errors.New("gateway URLs must use HTTPS without a path, query or fragment")
		}
		r.gateways[key] = u
	}
	u, err := url.Parse(verificationURL)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil {
		return nil, errors.New("ROUTING_VERIFY_URL must be a public HTTPS JSON endpoint")
	}
	return r, nil
}
func (r *Router) Mode() string { return r.mode }
func (r *Router) RegionAvailable(gateway string) bool {
	return r.mode == "local" || r.gateways[gateway] != nil
}
func (r *Router) ConfigureSession(ctx context.Context, region, gateway string) (Route, error) {
	if r.mode == "local" {
		return Route{r.validator.DialContext, Status{Mode: "local", Status: "local"}}, nil
	}
	proxy := r.gateways[gateway]
	if proxy == nil {
		return Route{}, ErrUnavailable
	}
	dial := func(ctx context.Context, network, address string) (net.Conn, error) {
		return r.dial(ctx, proxy, address)
	}
	status, err := r.HealthCheck(ctx, dial, region)
	if err != nil {
		return Route{}, ErrVerification
	}
	return Route{dial, status}, nil
}

// HealthCheck uses the same pinned tunnel path as browser traffic and refuses
// redirects, malformed observations, private IPs and country mismatches.
func (r *Router) HealthCheck(ctx context.Context, dial DialFunc, region string) (Status, error) {
	transport := &http.Transport{DialContext: dial}
	defer transport.CloseIdleConnections()
	client := &http.Client{Transport: transport, Timeout: 15 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return ErrVerification }}
	req, err := http.NewRequestWithContext(ctx, "GET", r.verificationURL, nil)
	if err != nil {
		return Status{}, ErrVerification
	}
	resp, err := client.Do(req)
	if err != nil {
		return Status{}, ErrVerification
	}
	defer resp.Body.Close()
	var observed struct {
		IP      string `json:"ip"`
		Country string `json:"country_code"`
	}
	if resp.StatusCode != 200 || json.NewDecoder(io.LimitReader(resp.Body, 16384)).Decode(&observed) != nil || net.ParseIP(observed.IP) == nil || observed.Country != region {
		return Status{}, ErrVerification
	}
	if _, err := r.validator.Validate(ctx, "https://"+net.JoinHostPort(observed.IP, "443")); err != nil {
		return Status{}, ErrVerification
	}
	return Status{Mode: "provider", Status: "verified", IP: observed.IP, Region: observed.Country}, nil
}
func (r *Router) dial(ctx context.Context, proxy *url.URL, address string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(address)
	if err != nil || (port != "80" && port != "443") {
		return nil, security.ErrInvalidURL
	}
	scheme := "http"
	if port == "443" {
		scheme = "https"
	}
	_, ips, err := r.validator.Resolve(ctx, scheme+"://"+net.JoinHostPort(host, port))
	if err != nil {
		return nil, err
	}
	proxyAddr := proxy.Host
	if proxy.Port() == "" {
		proxyAddr = net.JoinHostPort(proxy.Hostname(), "443")
	}
	// The configured infrastructure is trusted; page-controlled destinations are
	// always validated separately and sent to it as exact IP literals.
	d := tls.Dialer{NetDialer: &net.Dialer{Timeout: 10 * time.Second}, Config: &tls.Config{ServerName: proxy.Hostname(), MinVersion: tls.VersionTLS12}}
	dialGateway := r.gatewayDial
	if dialGateway == nil {
		dialGateway = d.DialContext
	}
	conn, err := dialGateway(ctx, "tcp", proxyAddr)
	if err != nil {
		return nil, ErrUnavailable
	}
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	ok := false
	defer func() {
		stop()
		if !ok {
			conn.Close()
		}
	}()
	conn.SetDeadline(time.Now().Add(15 * time.Second))
	target := net.JoinHostPort(ips[0].String(), port)
	req := &http.Request{Method: "CONNECT", URL: &url.URL{Opaque: target}, Host: target, Header: make(http.Header)}
	if proxy.User != nil {
		password, _ := proxy.User.Password()
		req.Header.Set("Proxy-Authorization", "Basic "+base64.StdEncoding.EncodeToString([]byte(proxy.User.Username()+":"+password)))
	}
	if req.Write(conn) != nil {
		return nil, ErrUnavailable
	}
	reader := bufio.NewReader(io.LimitReader(conn, 32768))
	resp, err := http.ReadResponse(reader, req)
	if err != nil || resp.StatusCode != 200 {
		return nil, ErrUnavailable
	}
	// No application bytes have been sent yet; a proxy must not inject any.
	if reader.Buffered() != 0 {
		return nil, ErrUnavailable
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	conn.SetDeadline(time.Time{})
	ok = true
	return conn, nil
}
