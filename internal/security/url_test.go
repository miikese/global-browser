package security

import (
	"context"
	"errors"
	"net/netip"
	"strings"
	"testing"
	"time"
)

type resolverFunc func(context.Context, string, string) ([]netip.Addr, error)

func (f resolverFunc) LookupNetIP(ctx context.Context, network, host string) ([]netip.Addr, error) {
	return f(ctx, network, host)
}

func TestBlockedAndMalformedURLs(t *testing.T) {
	v := NewValidator(resolverFunc(func(context.Context, string, string) ([]netip.Addr, error) {
		t.Fatal("invalid literal or hostname must not reach DNS")
		return nil, nil
	}), time.Second)
	blocked := []string{
		"http://localhost", "http://sub.localhost.", "http://service.local", "http://metadata.google.internal",
		"http://router.home.arpa", "http://0.0.0.0", "http://0.1.2.3", "http://127.0.0.1", "http://127.255.1.1",
		"http://10.0.0.1", "http://172.16.0.1", "http://172.31.255.255", "http://192.168.1.1",
		"http://169.254.169.254/latest/meta-data/", "http://169.254.170.2", "http://100.100.100.200",
		"http://168.63.129.16", "http://100.64.0.1", "http://100.127.255.255", "http://192.0.0.1",
		"http://192.0.2.1", "http://192.88.99.1", "http://198.18.0.1", "http://198.51.100.1",
		"http://203.0.113.1", "http://224.0.0.1", "http://240.0.0.1", "http://255.255.255.255",
		"http://[::]", "http://[::1]", "http://[fc00::1]", "http://[fd00:ec2::254]", "http://[fe80::1]",
		"http://[fe80::1%25eth0]", "http://[ff02::1]", "http://[::ffff:127.0.0.1]", "http://[::ffff:10.0.0.1]",
		"http://[64:ff9b::a00:1]", "http://[2002:7f00:1::]", "http://[2001::1]",
		"http://[2001:db8::1]", "http://[3fff::1]", "http://[::127.0.0.1]",
	}
	for _, raw := range blocked {
		t.Run(raw, func(t *testing.T) {
			if _, err := v.Validate(context.Background(), raw); !errors.Is(err, ErrBlocked) {
				t.Fatalf("got %v, want ErrBlocked", err)
			}
		})
	}
	invalid := []string{
		"", "example.com", "//example.com", "file:///etc/passwd", "ftp://example.com", "javascript:alert(1)",
		"data:text/html,hello", "https://user:password@example.com", "https://example.com:8080",
		"https://example.com:80", "http://example.com:443", "https://example.com:", "https://example.com:abc",
		"https://example.com:0443", " https://example.com", "https://example.com\n", "https://example.com\\@127.0.0.1",
		"http://2130706433", "http://0x7f000001", "http://0177.0.0.1", "http://127.1", "http://127.0.0.01",
		"http://0x7f.0x0.0x0.0x1", "https://singlelabel", "https://-bad.example.com", "https://bad_.example.com",
		"https://example..com", "https://example.com..", "https://☃.com", "https://%65xample.com",
		"http://[example.com]", "http://2606:4700:4700::1111", "https://example.com/" + strings.Repeat("a", 2048),
	}
	for _, raw := range invalid {
		t.Run(raw[:min(len(raw), 80)], func(t *testing.T) {
			if _, err := v.Validate(context.Background(), raw); !errors.Is(err, ErrInvalidURL) {
				t.Fatalf("got %v, want ErrInvalidURL", err)
			}
		})
	}
}

func TestDNSAnswers(t *testing.T) {
	tests := []struct {
		name      string
		addresses []netip.Addr
		err       error
		want      error
	}{
		{"public IPv4", []netip.Addr{netip.MustParseAddr("93.184.215.14")}, nil, nil},
		{"public IPv6", []netip.Addr{netip.MustParseAddr("2606:4700:4700::1111")}, nil, nil},
		{"dual stack", []netip.Addr{netip.MustParseAddr("8.8.8.8"), netip.MustParseAddr("2606:4700:4700::1111")}, nil, nil},
		{"private answer", []netip.Addr{netip.MustParseAddr("10.0.0.1")}, nil, ErrBlocked},
		{"mixed answers", []netip.Addr{netip.MustParseAddr("8.8.8.8"), netip.MustParseAddr("::1")}, nil, ErrBlocked},
		{"mapped private", []netip.Addr{netip.MustParseAddr("::ffff:192.168.1.1")}, nil, ErrBlocked},
		{"invalid address", []netip.Addr{{}}, nil, ErrBlocked},
		{"empty answers", nil, nil, ErrDNS},
		{"DNS error", nil, errors.New("DNS failure"), ErrDNS},
		{"partial result with error", []netip.Addr{netip.MustParseAddr("8.8.8.8")}, errors.New("AAAA failed"), ErrDNS},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			v := NewValidator(resolverFunc(func(ctx context.Context, network, host string) ([]netip.Addr, error) {
				if network != "ip" || host != "example.com." {
					t.Fatalf("unexpected DNS lookup: %q %q", network, host)
				}
				if _, ok := ctx.Deadline(); !ok {
					t.Fatal("DNS lookup has no deadline")
				}
				return tt.addresses, tt.err
			}), time.Second)
			got, err := v.Validate(context.Background(), "https://EXAMPLE.com./path?q=1#section")
			if !errors.Is(err, tt.want) {
				t.Fatalf("got %v, want %v", err, tt.want)
			}
			if err == nil && got != "https://example.com/path?q=1#section" {
				t.Fatalf("unexpected normalized URL %q", got)
			}
		})
	}
}

func TestPublicLiterals(t *testing.T) {
	v := NewValidator(nil, time.Second)
	for _, raw := range []string{"http://8.8.8.8", "https://1.1.1.1:443", "http://8.8.8.8:80", "https://[2606:4700:4700::1111]", "http://[::ffff:8.8.8.8]"} {
		if got, err := v.Validate(context.Background(), raw); err != nil || got != raw {
			t.Errorf("%s: got %q, %v", raw, got, err)
		}
	}
}

func TestDNSDeadlineAndCancellation(t *testing.T) {
	v := NewValidator(resolverFunc(func(ctx context.Context, _, _ string) ([]netip.Addr, error) {
		<-ctx.Done()
		return nil, ctx.Err()
	}), time.Millisecond)
	if _, err := v.Validate(context.Background(), "https://example.com"); !errors.Is(err, ErrDNS) {
		t.Fatalf("got %v, want DNS timeout failure", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := v.Validate(ctx, "https://1.1.1.1"); !errors.Is(err, context.Canceled) {
		t.Fatalf("got %v, want cancellation", err)
	}
}

func TestConnectionRevalidatesAfterDNSRebinding(t *testing.T) {
	calls := 0
	validator := NewValidator(resolverFunc(func(context.Context, string, string) ([]netip.Addr, error) {
		calls++
		if calls == 1 {
			return []netip.Addr{netip.MustParseAddr("93.184.215.14")}, nil
		}
		return []netip.Addr{netip.MustParseAddr("169.254.169.254")}, nil
	}), time.Second)
	if _, err := validator.Validate(context.Background(), "https://example.com"); err != nil {
		t.Fatal(err)
	}
	if conn, err := validator.DialContext(context.Background(), "tcp", "example.com:443"); !errors.Is(err, ErrBlocked) {
		if conn != nil {
			conn.Close()
		}
		t.Fatalf("rebinding accepted: %v", err)
	}
	if calls != 2 {
		t.Fatalf("DNS lookups: %d", calls)
	}
}
