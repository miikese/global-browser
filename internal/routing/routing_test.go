package routing

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"global-browser/internal/security"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"testing"
	"time"
)

type resolver struct{}

func (resolver) LookupNetIP(context.Context, string, string) ([]netip.Addr, error) {
	return []netip.Addr{netip.MustParseAddr("93.184.216.34")}, nil
}
func validator() *security.Validator { return security.NewValidator(resolver{}, time.Second) }
func TestConfigurationAndLocal(t *testing.T) {
	for _, raw := range []string{"", `{}`, `{"a":"http://proxy.example.com"}`, `{"a":"https://proxy.example.com/path"}`} {
		if _, err := New("provider", raw, "https://ipapi.co/json/", validator()); err == nil {
			t.Fatalf("accepted %s", raw)
		}
	}
	r, err := New("local", "", "", validator())
	if err != nil {
		t.Fatal(err)
	}
	route, err := r.ConfigureSession(context.Background(), "JP", "missing")
	if err != nil || route.Status.Status != "local" {
		t.Fatal(route, err)
	}
	r, err = New("provider", `{"a":"https://proxy.example.com"}`, "https://ipapi.co/json/", validator())
	if err != nil {
		t.Fatal(err)
	}
	if r.RegionAvailable("missing") {
		t.Fatal("missing gateway available")
	}
	if _, err = r.ConfigureSession(context.Background(), "JP", "missing"); !errors.Is(err, ErrUnavailable) {
		t.Fatal(err)
	}
	for _, address := range []string{"127.0.0.1:443", "169.254.169.254:80", "10.0.0.1:443", "example.com:22"} {
		if _, err = r.dial(context.Background(), r.gateways["a"], address); err == nil {
			t.Fatalf("accepted %s", address)
		}
	}
}
func TestVerification(t *testing.T) {
	for _, tc := range []struct {
		body  string
		valid bool
	}{
		{`{"ip":"8.8.8.8","country_code":"JP"}`, true},
		{`{"ip":"8.8.8.8","country_code":"US"}`, false},
		{`{"ip":"127.0.0.1","country_code":"JP"}`, false},
		{`{"ip":"garbage","country_code":"JP"}`, false},
		{`broken`, false},
	} {
		t.Run(tc.body, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(tc.body)) }))
			defer server.Close()
			router := &Router{mode: "provider", validator: validator(), verificationURL: "http://inspection.example.com", requestTimeout: time.Second}
			dial := func(ctx context.Context, _, _ string) (net.Conn, error) {
				return (&net.Dialer{}).DialContext(ctx, "tcp", server.Listener.Addr().String())
			}
			result, err := router.HealthCheck(context.Background(), dial, "JP")
			if (err == nil) != tc.valid {
				t.Fatalf("result %+v error %v", result, err)
			}
		})
	}
}

func TestPinnedConnectAndCredentialBoundary(t *testing.T) {
	r, err := New("provider", `{"a":"https://user:secret@proxy.example.com"}`, "https://ipapi.co/json/", validator())
	if err != nil {
		t.Fatal(err)
	}
	observed := make(chan *http.Request, 1)
	r.gatewayDial = func(ctx context.Context, network, address string) (net.Conn, error) {
		client, server := net.Pipe()
		go func() {
			defer server.Close()
			req, err := http.ReadRequest(bufio.NewReader(server))
			if err != nil {
				return
			}
			observed <- req
			fmt.Fprint(server, "HTTP/1.1 200 Connection Established\r\n\r\n")
			io.Copy(server, server)
		}()
		return client, nil
	}
	conn, err := r.dial(context.Background(), r.gateways["a"], "website.example.com:443")
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	req := <-observed
	if req.Host != "93.184.216.34:443" || req.Method != "CONNECT" || req.Header.Get("Proxy-Authorization") != "Basic dXNlcjpzZWNyZXQ=" {
		t.Fatalf("incorrect CONNECT target or authentication")
	}
	conn.SetDeadline(time.Now().Add(time.Second))
	if _, err = conn.Write([]byte("hello")); err != nil {
		t.Fatal(err)
	}
	data := make([]byte, 5)
	if _, err = io.ReadFull(conn, data); err != nil || string(data) != "hello" {
		t.Fatal("tunnel did not carry bytes", err)
	}
}
