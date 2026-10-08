// Package routing selects a regional egress without changing the browser engine.
package routing

import (
	"bufio"
	"context"
	"crypto/tls"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"global-browser/internal/security"
)

var ErrUnavailable = errors.New("geographic routing for this region is not configured")
var ErrVerification = errors.New("routing verification failed; outbound IP and country could not be confirmed")
var ErrAuthentication = errors.New("proxy authentication failed (HTTP 407); check current Webshare Direct credentials locally")
var ErrConnection = errors.New("the configured proxy connection could not be established")

const LocalMessage = "Local routing mode — selected region does not change the external IP."
const BrowserVerifyURL = "https://ipwho.is/?fields=ip,country_code,success"

type DialFunc func(context.Context, string, string) (net.Conn, error)
type Status struct {
	Mode            string `json:"mode"`
	Status          string `json:"status"`
	IP              string `json:"observed_ip,omitempty"`
	Region          string `json:"observed_region,omitempty"`
	ProxyConfigured bool   `json:"proxy_configured"`
	VerifiedBy      string `json:"verified_by,omitempty"`
}
type Route struct {
	Dial            DialFunc
	Status          Status
	VerificationURL string
}
type Provider interface {
	ConfigureSession(context.Context, string, string) (Route, error)
	RegionAvailable(string) bool
	Mode() string
}
type Router struct {
	mode                    string
	gateways                map[string]*url.URL
	validator               *security.Validator
	verificationURL         string
	fallbackVerificationURL string
	gatewayDial             DialFunc
	requestTimeout          time.Duration
}

type Options struct {
	Mode, EgressGateways, VerifyURL, FallbackVerifyURL string
	WebshareUsername, WebsharePassword                 string
	ProxyServers                                       map[string]string
	RequestTimeout                                     time.Duration
}

// Gateway URLs and credentials are environment-only, never returned to clients
// or logged. Proxies must support IP-literal CONNECT on ports 80 and 443.
func New(mode, raw, verificationURL string, validator *security.Validator) (*Router, error) {
	return NewWithOptions(Options{Mode: mode, EgressGateways: raw, VerifyURL: verificationURL}, validator)
}

func NewWithOptions(opts Options, validator *security.Validator) (*Router, error) {
	if opts.RequestTimeout == 0 {
		opts.RequestTimeout = 30 * time.Second
	}
	if opts.RequestTimeout < 0 || opts.RequestTimeout > time.Minute {
		return nil, errors.New("request timeout must be positive and no greater than one minute")
	}
	r := &Router{mode: opts.Mode, validator: validator, gateways: make(map[string]*url.URL), verificationURL: opts.VerifyURL, fallbackVerificationURL: opts.FallbackVerifyURL, requestTimeout: opts.RequestTimeout}
	if opts.Mode == "local" {
		return r, nil
	}
	switch opts.Mode {
	case "provider":
		var config map[string]string
		if json.Unmarshal([]byte(opts.EgressGateways), &config) != nil || len(config) == 0 {
			return nil, errors.New("EGRESS_GATEWAYS must be a JSON object of gateway IDs to HTTPS proxy URLs")
		}
		for key, value := range config {
			u, err := proxyURL(value, false)
			if err != nil {
				return nil, errors.New("gateway URLs must use HTTPS and a valid port without a path, query or fragment")
			}
			r.gateways[key] = u
		}
	case "webshare":
		if strings.TrimSpace(opts.WebshareUsername) == "" || strings.TrimSpace(opts.WebsharePassword) == "" ||
			strings.ContainsAny(opts.WebshareUsername, ":\r\n\x00") || strings.ContainsAny(opts.WebsharePassword, "\r\n\x00") ||
			opts.WebshareUsername == "YOUR_CURRENT_WEBSHARE_USERNAME" || opts.WebsharePassword == "YOUR_NEW_ROTATED_PASSWORD" {
			return nil, errors.New("WEBSHARE_USERNAME and WEBSHARE_PASSWORD require real proxy credentials")
		}
		if len(opts.ProxyServers) == 0 {
			return nil, errors.New("webshare mode requires at least one country proxy, e.g. US_PROXY_SERVER")
		}
		for region, value := range opts.ProxyServers {
			if len(region) != 2 || region[0] < 'A' || region[0] > 'Z' || region[1] < 'A' || region[1] > 'Z' {
				return nil, errors.New("Webshare proxy keys must be two uppercase country letters")
			}
			u, err := proxyURL(value, true)
			if err != nil {
				return nil, fmt.Errorf("%s_PROXY_SERVER must be an HTTP or HTTPS proxy URL with an explicit valid port and no credentials, path, query or fragment", region)
			}
			u.User = url.UserPassword(opts.WebshareUsername, opts.WebsharePassword)
			r.gateways[region] = u
		}
	default:
		return nil, errors.New("ROUTING_MODE must be local, provider or webshare")
	}
	for i, endpoint := range []string{opts.VerifyURL, opts.FallbackVerifyURL} {
		if endpoint == "" && i == 1 {
			continue
		}
		u, err := url.Parse(endpoint)
		if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.Fragment != "" {
			return nil, errors.New("routing verification URLs must be public HTTPS JSON endpoints")
		}
		if _, err := validator.Validate(context.Background(), endpoint); err != nil {
			return nil, errors.New("routing verification URLs must resolve only to public addresses")
		}
	}
	return r, nil
}

func proxyURL(raw string, webshare bool) (*url.URL, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" || u.Opaque != "" || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" ||
		(u.Path != "" && (webshare || u.Path != "/")) || (u.Scheme != "https" && !(webshare && u.Scheme == "http")) ||
		(webshare && u.User != nil) || strings.ContainsAny(u.Hostname(), "_ %\\") || strings.HasSuffix(u.Host, ":") {
		return nil, ErrUnavailable
	}
	if webshare || u.Port() != "" {
		port, err := strconv.Atoi(u.Port())
		if err != nil || port < 1 || port > 65535 {
			return nil, ErrUnavailable
		}
	}
	return u, nil
}
func (r *Router) Mode() string { return r.mode }
func (r *Router) RegionAvailable(gateway string) bool {
	return r.mode == "local" || r.gateways[gateway] != nil
}
func (r *Router) ConfigureSession(ctx context.Context, region, gateway string) (Route, error) {
	if r.mode == "local" {
		return Route{Dial: r.validator.DialContext, Status: Status{Mode: "local", Status: "local"}}, nil
	}
	if r.mode == "webshare" {
		gateway = region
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
		return Route{}, err
	}
	endpoint := r.verificationURL
	if r.mode == "webshare" {
		endpoint = BrowserVerifyURL
	}
	return Route{Dial: dial, Status: status, VerificationURL: endpoint}, nil
}

// HealthCheck uses the same pinned tunnel path as browser traffic and refuses
// redirects, malformed observations, private IPs and country mismatches.
func (r *Router) HealthCheck(ctx context.Context, dial DialFunc, region string) (Status, error) {
	status, retry, err := r.verifyAt(ctx, dial, region, r.verificationURL)
	if err != nil && retry && ctx.Err() == nil && r.fallbackVerificationURL != "" && r.fallbackVerificationURL != r.verificationURL {
		status, _, err = r.verifyAt(ctx, dial, region, r.fallbackVerificationURL)
	}
	return status, err
}

func (r *Router) verifyAt(ctx context.Context, dial DialFunc, region, endpoint string) (Status, bool, error) {
	transport := &http.Transport{DialContext: dial}
	defer transport.CloseIdleConnections()
	client := &http.Client{Transport: transport, Timeout: r.requestTimeout, CheckRedirect: func(*http.Request, []*http.Request) error { return ErrVerification }}
	req, err := http.NewRequestWithContext(ctx, "GET", endpoint, nil)
	if err != nil {
		return Status{}, false, ErrVerification
	}
	resp, err := client.Do(req)
	if err != nil {
		if errors.Is(err, ErrAuthentication) {
			return Status{}, false, errors.Join(ErrVerification, ErrAuthentication)
		}
		if errors.Is(err, ErrConnection) {
			return Status{}, false, ErrConnection
		}
		var networkError net.Error
		retry := errors.As(err, &networkError) && (networkError.Timeout() || networkError.Temporary())
		return Status{}, retry, ErrVerification
	}
	defer resp.Body.Close()
	var observed struct {
		IP      string `json:"ip"`
		Country string `json:"country_code"`
		Success *bool  `json:"success"`
	}
	if resp.StatusCode != http.StatusOK {
		return Status{}, resp.StatusCode == 429 || resp.StatusCode >= 500 && resp.StatusCode <= 599, ErrVerification
	}
	decoder := json.NewDecoder(io.LimitReader(resp.Body, 16384))
	if decoder.Decode(&observed) != nil || net.ParseIP(observed.IP) == nil ||
		len(observed.Country) != 2 || observed.Country[0] < 'A' || observed.Country[0] > 'Z' || observed.Country[1] < 'A' || observed.Country[1] > 'Z' {
		return Status{}, true, ErrVerification
	}
	if _, err := r.validator.Validate(ctx, "https://"+net.JoinHostPort(observed.IP, "443")); err != nil {
		return Status{}, false, ErrVerification
	}
	if observed.Country != region {
		return Status{}, false, fmt.Errorf("%w: MISMATCH (selected %s, observed %s)", ErrVerification, region, observed.Country)
	}
	if decoder.Decode(new(any)) != io.EOF || observed.Success != nil && !*observed.Success {
		return Status{}, true, ErrVerification
	}
	return Status{Mode: r.mode, Status: "verified", IP: observed.IP, Region: observed.Country, ProxyConfigured: true, VerifiedBy: "gateway_probe"}, false, nil
}
func (r *Router) dial(ctx context.Context, proxy *url.URL, address string) (net.Conn, error) {
	connectCtx, cancel := context.WithTimeout(ctx, r.requestTimeout)
	defer cancel()
	ctx = connectCtx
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
	// DNS can prefer IPv6 even when the configured proxy only supports IPv4.
	// Retry only previously validated IPs through the same selected gateway.
	// Never ask the proxy to resolve a hostname or switch to a direct route.
	var last error
	for _, ip := range ips {
		conn, err := r.connectPinned(ctx, proxy, net.JoinHostPort(ip.String(), port))
		if err == nil {
			return conn, nil
		}
		last = err
		if errors.Is(err, ErrAuthentication) || ctx.Err() != nil {
			break
		}
	}
	if last == nil {
		last = ErrUnavailable
	}
	return nil, last
}

func (r *Router) connectPinned(ctx context.Context, proxy *url.URL, target string) (net.Conn, error) {
	proxyAddr := proxy.Host
	if proxy.Port() == "" {
		proxyAddr = net.JoinHostPort(proxy.Hostname(), "443")
	}
	// The configured infrastructure is trusted; page-controlled destinations are
	// always validated separately and sent to it as exact IP literals.
	dialGateway := r.gatewayDial
	if dialGateway == nil {
		d := &net.Dialer{Timeout: r.requestTimeout}
		dialGateway = d.DialContext
		if proxy.Scheme == "https" {
			tlsDialer := &tls.Dialer{NetDialer: d, Config: &tls.Config{ServerName: proxy.Hostname(), MinVersion: tls.VersionTLS12}}
			dialGateway = tlsDialer.DialContext
		}
	}
	conn, err := dialGateway(ctx, "tcp", proxyAddr)
	if err != nil {
		return nil, ErrConnection
	}
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	ok := false
	defer func() {
		stop()
		if !ok {
			conn.Close()
		}
	}()
	deadline, _ := ctx.Deadline()
	conn.SetDeadline(deadline)
	req := &http.Request{Method: "CONNECT", URL: &url.URL{Opaque: target}, Host: target, Header: make(http.Header)}
	if proxy.User != nil {
		password, _ := proxy.User.Password()
		req.Header.Set("Proxy-Authorization", "Basic "+base64.StdEncoding.EncodeToString([]byte(proxy.User.Username()+":"+password)))
	}
	if req.Write(conn) != nil {
		return nil, ErrConnection
	}
	reader := bufio.NewReader(io.LimitReader(conn, 32768))
	resp, err := http.ReadResponse(reader, req)
	if err == nil && resp.StatusCode == http.StatusProxyAuthRequired {
		return nil, ErrAuthentication
	}
	if err != nil || resp.StatusCode != 200 {
		return nil, ErrConnection
	}
	// No application bytes have been sent yet; a proxy must not inject any.
	if reader.Buffered() != 0 {
		return nil, ErrConnection
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	conn.SetDeadline(time.Time{})
	ok = true
	return conn, nil
}
