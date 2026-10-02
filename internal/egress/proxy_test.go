package egress

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"global-browser/internal/security"
)

type resolver struct{ addresses []netip.Addr }

func (r resolver) LookupNetIP(context.Context, string, string) ([]netip.Addr, error) {
	return r.addresses, nil
}
func TestProxyRejectsInternalAndUnsupportedDestinations(t *testing.T) {
	validator := security.NewValidator(resolver{[]netip.Addr{netip.MustParseAddr("127.0.0.1")}}, time.Second)
	proxy, err := Start(context.Background(), filepath.Join(t.TempDir(), "egress.sock"), validator)
	if err != nil {
		t.Fatal(err)
	}
	defer proxy.Close()
	for _, tc := range []struct{ method, url string }{
		{"GET", "http://127.0.0.1/"}, {"GET", "http://169.254.169.254/latest/meta-data/"}, {"GET", "http://public.example.com/"}, {"GET", "file:///etc/passwd"},
		{"CONNECT", "127.0.0.1:443"}, {"CONNECT", "[::1]:443"}, {"CONNECT", "example.com:22"}, {"CONNECT", "public.example.com:443"},
	} {
		t.Run(tc.method+tc.url, func(t *testing.T) {
			req := httptest.NewRequest(tc.method, tc.url, nil)
			w := httptest.NewRecorder()
			proxy.ServeHTTP(w, req)
			if w.Code != 403 {
				t.Fatalf("got %d for blocked destination", w.Code)
			}
		})
	}
}
func TestRedirectIsReturnedForIndependentValidation(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Proxy-Authorization") != "" || r.Header.Get("X-Remove") != "" {
			t.Error("proxy header leaked")
		}
		http.Redirect(w, r, "http://169.254.169.254/", 302)
	}))
	defer upstream.Close()
	validator := security.NewValidator(resolver{[]netip.Addr{netip.MustParseAddr("93.184.215.14")}}, time.Second)
	proxy, err := Start(context.Background(), filepath.Join(t.TempDir(), "egress.sock"), validator)
	if err != nil {
		t.Fatal(err)
	}
	defer proxy.Close()
	// The test transport points at a local fixture; production always uses the validator's pinned dialer.
	proxy.transport.DialContext = func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "tcp", strings.TrimPrefix(upstream.URL, "http://"))
	}
	req := httptest.NewRequest("GET", "http://public.example.com/", nil)
	req.Header.Set("Proxy-Authorization", "secret")
	req.Header.Set("Connection", "X-Remove")
	req.Header.Set("X-Remove", "value")
	w := httptest.NewRecorder()
	proxy.ServeHTTP(w, req)
	if w.Code != 302 || w.Header().Get("Location") != "http://169.254.169.254/" {
		t.Fatal("redirect was followed or lost")
	}
	req = httptest.NewRequest("GET", w.Header().Get("Location"), nil)
	w = httptest.NewRecorder()
	proxy.ServeHTTP(w, req)
	if w.Code != 403 {
		t.Fatal("redirect target was not blocked")
	}
}
func TestPrivateUnixListener(t *testing.T) {
	socket := filepath.Join(t.TempDir(), "egress.sock")
	p, err := Start(context.Background(), socket, security.NewValidator(resolver{}, time.Second))
	if err != nil {
		t.Fatal(err)
	}
	client := http.Client{Transport: &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "unix", socket)
	}}}
	response, err := client.Get("http://proxy/")
	if err != nil {
		t.Fatal(err)
	}
	io.Copy(io.Discard, response.Body)
	response.Body.Close()
	if response.StatusCode != 403 {
		t.Fatal(response.StatusCode)
	}
	p.Close()
	client.CloseIdleConnections()
	if conn, err := net.Dial("unix", socket); err == nil {
		conn.Close()
		t.Fatal("proxy listener survived cleanup")
	}
}

func TestRequestTimeoutBoundsOutboundSetup(t *testing.T) {
	for _, tc := range []struct {
		method, url string
		status      int
	}{
		{"GET", "http://website.example.com/", http.StatusBadGateway},
		{"CONNECT", "website.example.com:443", http.StatusForbidden},
	} {
		t.Run(tc.method, func(t *testing.T) {
			validator := security.NewValidator(resolver{[]netip.Addr{netip.MustParseAddr("93.184.215.14")}}, time.Second)
			dial := func(ctx context.Context, _, _ string) (net.Conn, error) {
				select {
				case <-ctx.Done():
					return nil, ctx.Err()
				case <-time.After(time.Second):
					return nil, context.DeadlineExceeded
				}
			}
			proxy, err := StartWithTimeout(context.Background(), filepath.Join(t.TempDir(), "egress.sock"), validator, dial, 40*time.Millisecond)
			if err != nil {
				t.Fatal(err)
			}
			defer proxy.Close()
			w := httptest.NewRecorder()
			start := time.Now()
			proxy.ServeHTTP(w, httptest.NewRequest(tc.method, tc.url, nil))
			if w.Code != tc.status || time.Since(start) > 500*time.Millisecond {
				t.Fatal("configured timeout did not bound outbound setup")
			}
		})
	}
}
