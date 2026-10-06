// Package security validates destinations before navigation and at connection time.
package security

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"net/url"
	"strings"
	"time"
	"unicode"
)

var (
	ErrInvalidURL = errors.New("use a valid http:// or https:// URL with a public hostname or IP and its standard port")
	ErrBlocked    = errors.New("destination is not allowed; local, private, reserved and metadata addresses are blocked")
	ErrDNS        = errors.New("destination DNS could not be safely resolved; check the hostname and try again")
)

type Resolver interface {
	LookupNetIP(context.Context, string, string) ([]netip.Addr, error)
}

type Validator struct {
	resolver Resolver
	timeout  time.Duration
}

func NewValidator(resolver Resolver, timeout time.Duration) *Validator {
	return &Validator{resolver: resolver, timeout: timeout}
}

func (v *Validator) Validate(ctx context.Context, raw string) (string, error) {
	normalized, _, err := v.Resolve(ctx, raw)
	return normalized, err
}

// Resolve returns the exact checked addresses. Callers must dial these IPs,
// never resolve the hostname again between validation and connection.
func (v *Validator) Resolve(ctx context.Context, raw string) (string, []netip.Addr, error) {
	if err := ctx.Err(); err != nil {
		return "", nil, err
	}
	if len(raw) == 0 || len(raw) > 2048 || strings.ContainsRune(raw, '\\') || strings.IndexFunc(raw, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }) >= 0 {
		return "", nil, ErrInvalidURL
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.Opaque != "" || u.User != nil {
		return "", nil, ErrInvalidURL
	}
	port := u.Port()
	if strings.HasSuffix(u.Host, ":") || (port != "" && !((u.Scheme == "http" && port == "80") || (u.Scheme == "https" && port == "443"))) {
		return "", nil, ErrInvalidURL
	}
	host := strings.ToLower(u.Hostname())
	var addresses []netip.Addr
	if strings.Contains(host, "%") {
		return "", nil, ErrBlocked // Includes scoped IPv6 addresses.
	}
	if addr, err := netip.ParseAddr(host); err == nil {
		if !isPublic(addr) {
			return "", nil, ErrBlocked
		}
		// Reject ambiguous unbracketed IPv6 authorities.
		if addr.Is6() && !strings.HasPrefix(u.Host, "[") {
			return "", nil, ErrInvalidURL
		}
		addresses = []netip.Addr{addr.Unmap()}
		host = addr.String()
		if addr.Is6() {
			host = "[" + host + "]"
		}
	} else {
		if strings.ContainsAny(u.Host, "[]") {
			return "", nil, ErrInvalidURL
		}
		host = strings.TrimSuffix(host, ".")
		for _, suffix := range []string{"localhost", "local", "internal", "lan", "home", "arpa", "onion", "invalid", "test", "example"} {
			if host == suffix || strings.HasSuffix(host, "."+suffix) {
				return "", nil, ErrBlocked
			}
		}
		if !validHostname(host) {
			return "", nil, ErrInvalidURL
		}
		lookupCtx, cancel := context.WithTimeout(ctx, v.timeout)
		defer cancel()
		// The terminal dot prevents expansion using local DNS search suffixes.
		addresses, err = v.resolver.LookupNetIP(lookupCtx, "ip", host+".")
		if err != nil || len(addresses) == 0 {
			return "", nil, ErrDNS
		}
		// Fail closed if ANY A/AAAA answer is unsafe, including mixed answers.
		for _, addr := range addresses {
			if !isPublic(addr) {
				return "", nil, ErrBlocked
			}
		}
	}
	u.Host = host
	if port != "" {
		u.Host += ":" + port
	}
	return u.String(), addresses, nil
}

func validHostname(host string) bool {
	if len(host) > 253 {
		return false
	}
	labels := strings.Split(host, ".")
	if len(labels) < 2 {
		return false
	}
	for _, label := range labels {
		if len(label) == 0 || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return false
		}
		for _, c := range label {
			if !(c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '-') {
				return false
			}
		}
	}
	// WHATWG browsers interpret numeric final labels as legacy IPv4 forms.
	// Require a letter-led TLD to exclude decimal/octal/hex IP ambiguities.
	last := labels[len(labels)-1]
	return last[0] >= 'a' && last[0] <= 'z'
}

// The standard library handles private, loopback, link-local, unspecified and
// multicast addresses. Keep the additional reserved/metadata exclusions here.
var blockedPrefixes = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"),
	netip.MustParsePrefix("100.64.0.0/10"),
	netip.MustParsePrefix("192.0.0.0/24"),
	netip.MustParsePrefix("192.0.2.0/24"),
	netip.MustParsePrefix("192.88.99.0/24"),
	netip.MustParsePrefix("198.18.0.0/15"),
	netip.MustParsePrefix("198.51.100.0/24"),
	netip.MustParsePrefix("203.0.113.0/24"),
	netip.MustParsePrefix("240.0.0.0/4"),
	netip.MustParsePrefix("168.63.129.16/32"), // Azure platform virtual IP.
	netip.MustParsePrefix("2001::/23"),        // Includes Teredo and benchmarking.
	netip.MustParsePrefix("2001:db8::/32"),
	netip.MustParsePrefix("2002::/16"), // 6to4 can embed private IPv4 destinations.
	netip.MustParsePrefix("3fff::/20"),
}

var publicIPv6 = netip.MustParsePrefix("2000::/3")

func isPublic(addr netip.Addr) bool {
	if !addr.IsValid() || addr.Zone() != "" {
		return false
	}
	addr = addr.Unmap()
	// IsPrivate covers 10/8, 172.16/12, 192.168/16 and IPv6 unique-local;
	// IsGlobalUnicast alone does not exclude those private addresses.
	if !addr.IsGlobalUnicast() || addr.IsPrivate() || (addr.Is6() && !publicIPv6.Contains(addr)) {
		return false
	}
	for _, prefix := range blockedPrefixes {
		if prefix.Contains(addr) {
			return false
		}
	}
	return true
}

// DialContext enforces the same policy for every outbound TCP connection.
// Only the egress service calls this method; ambient HTTP proxies are not used.
func (v *Validator) DialContext(ctx context.Context, network, address string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return nil, ErrInvalidURL
	}
	scheme := "http"
	if port == "443" {
		scheme = "https"
	} else if port != "80" {
		return nil, ErrInvalidURL
	}
	_, addresses, err := v.Resolve(ctx, scheme+"://"+net.JoinHostPort(host, port))
	if err != nil {
		return nil, err
	}
	dialer := net.Dialer{Timeout: 10 * time.Second, KeepAlive: 30 * time.Second}
	var last error
	for _, address := range addresses {
		conn, err := dialer.DialContext(ctx, "tcp", net.JoinHostPort(address.String(), port))
		if err == nil {
			return conn, nil
		}
		last = err
	}
	return nil, last
}
