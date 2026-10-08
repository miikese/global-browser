package routing

import (
	"bufio"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
	"time"

	"global-browser/internal/security"
)

type multipleAddresses struct{ private bool }

func (m multipleAddresses) LookupNetIP(_ context.Context, _, host string) ([]netip.Addr, error) {
	ips := []netip.Addr{netip.MustParseAddr("2606:4700:10::6814:2c85"), netip.MustParseAddr("8.8.8.8")}
	if m.private && host == "website.example.com." {
		ips = append(ips, netip.MustParseAddr("127.0.0.1"))
	}
	return ips, nil
}

func TestWebshareRetriesValidatedAddressesThroughSameGateway(t *testing.T) {
	for _, authenticate := range []bool{true, false} {
		opts := webshareOptions()
		router, err := NewWithOptions(opts, security.NewValidator(multipleAddresses{}, time.Second))
		if err != nil {
			t.Fatal(err)
		}
		attempts := make(chan string, 2)
		router.gatewayDial = func(ctx context.Context, _, gateway string) (net.Conn, error) {
			if gateway != "proxy.example.com:8080" {
				t.Error("retry switched gateways")
			}
			client, server := net.Pipe()
			go func() {
				defer server.Close()
				req, err := http.ReadRequest(bufio.NewReader(server))
				if err != nil {
					return
				}
				attempts <- req.Host
				switch {
				case !authenticate:
					fmt.Fprint(server, "HTTP/1.1 407 Proxy Authentication Required\r\nContent-Length: 0\r\n\r\n")
				case strings.HasPrefix(req.Host, "["):
					fmt.Fprint(server, "HTTP/1.1 502 Bad Gateway\r\nContent-Length: 0\r\n\r\n")
				default:
					fmt.Fprint(server, "HTTP/1.1 200 Connection Established\r\n\r\n")
					io.Copy(io.Discard, server)
				}
			}()
			return client, nil
		}
		conn, err := router.dial(context.Background(), router.gateways["JP"], "website.example.com:443")
		if authenticate {
			if err != nil {
				t.Fatal("IPv4 retry failed", err)
			}
			conn.Close()
			if len(attempts) != 2 || <-attempts != "[2606:4700:10::6814:2c85]:443" || <-attempts != "8.8.8.8:443" {
				t.Fatal("retry did not use the checked IPs in order")
			}
		} else if !errors.Is(err, ErrAuthentication) || len(attempts) != 1 {
			t.Fatal("authentication failure retried or misclassified")
		}
	}
	// A private answer invalidates the complete DNS result before any dial.
	opts := webshareOptions()
	router, err := NewWithOptions(opts, security.NewValidator(multipleAddresses{private: true}, time.Second))
	if err != nil {
		t.Fatal(err)
	}
	router.gatewayDial = func(context.Context, string, string) (net.Conn, error) {
		t.Fatal("mixed public/private DNS response reached a gateway")
		return nil, nil
	}
	if _, err := router.dial(context.Background(), router.gateways["JP"], "website.example.com:443"); !errors.Is(err, security.ErrBlocked) {
		t.Fatal("unsafe DNS answer accepted", err)
	}
}

func webshareOptions() Options {
	return Options{
		Mode: "webshare", VerifyURL: "https://ipapi.co/json/",
		WebshareUsername: "proxy-user", WebsharePassword: "rotated:pass@word/?",
		ProxyServers: map[string]string{"JP": "http://proxy.example.com:8080"}, RequestTimeout: time.Second,
	}
}

func TestWebshareConfiguration(t *testing.T) {
	for _, tc := range []struct {
		name string
		edit func(*Options)
	}{
		{"missing username", func(o *Options) { o.WebshareUsername = "" }},
		{"missing password", func(o *Options) { o.WebsharePassword = "" }},
		{"placeholder username", func(o *Options) { o.WebshareUsername = "YOUR_CURRENT_WEBSHARE_USERNAME" }},
		{"placeholder password", func(o *Options) { o.WebsharePassword = "YOUR_NEW_ROTATED_PASSWORD" }},
		{"ambiguous username", func(o *Options) { o.WebshareUsername = "user:name" }},
		{"missing proxies", func(o *Options) { o.ProxyServers = nil }},
		{"invalid region", func(o *Options) { o.ProxyServers = map[string]string{"jp": "http://proxy.example.com:8080"} }},
		{"invalid verify endpoint", func(o *Options) { o.VerifyURL = "http://ipapi.co/json/" }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			opts := webshareOptions()
			tc.edit(&opts)
			if _, err := NewWithOptions(opts, validator()); err == nil {
				t.Fatal("invalid settings accepted")
			}
		})
	}
	for _, server := range []string{
		"http://CURRENT_JAPAN_IP:PORT", "http://CURRENT_JAPAN_IP:8080", "http://proxy.example.com", "http://proxy.example.com:0", "http://proxy.example.com:65536",
		"socks5://proxy.example.com:8080", "http://proxy.example.com:8080/", "http://proxy.example.com:8080/path", "http://proxy.example.com:8080?secret", "http://proxy.example.com:8080#secret", "http://user:secret@proxy.example.com:8080",
	} {
		opts := webshareOptions()
		opts.ProxyServers["JP"] = server
		if _, err := NewWithOptions(opts, validator()); err == nil || strings.Contains(err.Error(), server) || strings.Contains(err.Error(), opts.WebsharePassword) {
			t.Fatal("invalid proxy accepted or configuration leaked into error")
		}
	}
	for _, server := range []string{"http://proxy.example.com:8080", "https://proxy.example.com:443", "http://[2001:4860:4860::8888]:8080"} {
		opts := webshareOptions()
		opts.ProxyServers["JP"] = server
		if _, err := NewWithOptions(opts, validator()); err != nil {
			t.Fatal(err)
		}
	}
}

// The proxy really accepts a TCP CONNECT, then forwards the tunnel to a local
// fixture. This exercises HTTP proxy transport without live provider credentials.
func TestWebshareVerificationAndBrowserUseSameProxy(t *testing.T) {
	for _, country := range []string{"US", "GB", "DE", "ES", "JP"} {
		t.Run(country, func(t *testing.T) {
			origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Header.Get("Proxy-Authorization") != "" {
					t.Error("proxy credentials reached the destination")
				}
				if r.Host == "inspection.example.com" {
					fmt.Fprintf(w, `{"ip":"8.8.8.8","country_code":%q}`, country)
				} else {
					fmt.Fprint(w, "website response")
				}
			}))
			defer origin.Close()
			requests := make(chan *http.Request, 4)
			proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				requests <- r.Clone(context.Background())
				upstream, err := net.Dial("tcp", origin.Listener.Addr().String())
				if err != nil {
					t.Error(err)
					return
				}
				defer upstream.Close()
				client, buffered, err := w.(http.Hijacker).Hijack()
				if err != nil {
					t.Error(err)
					return
				}
				defer client.Close()
				fmt.Fprint(buffered, "HTTP/1.1 200 Connection Established\r\n\r\n")
				buffered.Flush()
				done := make(chan struct{})
				go func() { io.Copy(upstream, buffered); upstream.Close(); close(done) }()
				io.Copy(client, upstream)
				client.Close()
				<-done
			}))
			defer proxy.Close()
			opts := webshareOptions()
			opts.ProxyServers = map[string]string{country: proxy.URL}
			router, err := NewWithOptions(opts, validator())
			if err != nil {
				t.Fatal(err)
			}
			// The HTTP fixture allows deterministic verification; production
			// construction always requires a public HTTPS inspection endpoint.
			router.verificationURL = "http://inspection.example.com/"
			route, err := router.ConfigureSession(context.Background(), country, "unrelated-registry-gateway")
			if err != nil || route.Status != (Status{Mode: "webshare", Status: "verified", IP: "8.8.8.8", Region: country, ProxyConfigured: true, VerifiedBy: "gateway_probe"}) {
				t.Fatalf("verification failed: %+v %v", route.Status, err)
			}
			if route.VerificationURL != BrowserVerifyURL {
				t.Fatal("Webshare did not require the independent Chromium ipwho.is check")
			}
			transport := &http.Transport{DialContext: route.Dial}
			defer transport.CloseIdleConnections()
			client := &http.Client{Transport: transport, Timeout: time.Second}
			response, err := client.Get("http://website.example.com/")
			if err != nil {
				t.Fatal(err)
			}
			body, err := io.ReadAll(response.Body)
			response.Body.Close()
			if err != nil || string(body) != "website response" {
				t.Fatal("browser route did not reach fixture", err)
			}
			// HTTPS destinations also use a pinned CONNECT; payload TLS remains
			// Chromium's responsibility after this tunnel has been established.
			conn, err := route.Dial(context.Background(), "tcp", "website.example.com:443")
			if err != nil {
				t.Fatal(err)
			}
			conn.Close()
			auth := "Basic " + base64.StdEncoding.EncodeToString([]byte(opts.WebshareUsername+":"+opts.WebsharePassword))
			for _, target := range []string{"93.184.216.34:80", "93.184.216.34:80", "93.184.216.34:443"} {
				select {
				case request := <-requests:
					if request.Method != "CONNECT" || request.Host != target || request.Header.Get("Proxy-Authorization") != auth {
						t.Fatal("proxy authentication or pinned destination incorrect")
					}
				case <-time.After(time.Second):
					t.Fatal("missing CONNECT")
				}
			}
		})
	}
}

func TestWebshareFailsClosed(t *testing.T) {
	for _, tc := range []struct {
		name, body, location  string
		status, connectStatus int
	}{
		{"country mismatch", `{"ip":"8.8.8.8","country_code":"US"}`, "", 200, 200},
		{"private IP", `{"ip":"127.0.0.1","country_code":"JP"}`, "", 200, 200},
		{"invalid JSON", `broken`, "", 200, 200},
		{"trailing JSON", `{"ip":"8.8.8.8","country_code":"JP"} {}`, "", 200, 200},
		{"inspection unavailable", `unavailable`, "", 503, 200},
		{"redirect", "", "https://elsewhere.example.com/", 302, 200},
		{"bad credentials", "", "", 200, 407},
		{"proxy rejected tunnel", "", "", 200, 403},
	} {
		t.Run(tc.name, func(t *testing.T) {
			proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if tc.connectStatus != 200 {
					w.WriteHeader(tc.connectStatus)
					return
				}
				conn, buffered, err := w.(http.Hijacker).Hijack()
				if err != nil {
					t.Error(err)
					return
				}
				defer conn.Close()
				fmt.Fprint(buffered, "HTTP/1.1 200 Connection Established\r\n\r\n")
				buffered.Flush()
				if _, err := http.ReadRequest(buffered.Reader); err != nil {
					return
				}
				fmt.Fprintf(conn, "HTTP/1.1 %d Response\r\nContent-Length: %d\r\nLocation: %s\r\nConnection: close\r\n\r\n%s", tc.status, len(tc.body), tc.location, tc.body)
			}))
			defer proxy.Close()
			opts := webshareOptions()
			opts.ProxyServers["JP"] = proxy.URL
			router, err := NewWithOptions(opts, validator())
			if err != nil {
				t.Fatal(err)
			}
			router.verificationURL = "http://inspection.example.com/"
			route, err := router.ConfigureSession(context.Background(), "JP", "gateway-c")
			want := ErrVerification
			if tc.connectStatus == 403 {
				want = ErrConnection
			}
			if !errors.Is(err, want) || route.Dial != nil || router.Mode() != "webshare" {
				t.Fatal("verification failure did not block route")
			}
			if errors.Is(err, ErrAuthentication) != (tc.connectStatus == 407) {
				t.Fatal("HTTP 407 authentication failure was not classified correctly")
			}
			if strings.Contains(err.Error(), "MISMATCH") != (tc.name == "country mismatch") {
				t.Fatal("country mismatch was not reported accurately")
			}
			if router.RegionAvailable("US") {
				t.Fatal("unconfigured country marked available")
			}
			if route, err := router.ConfigureSession(context.Background(), "US", "JP"); !errors.Is(err, ErrUnavailable) || route.Dial != nil {
				t.Fatal("missing country used another country or local route")
			}
			for _, address := range []string{"127.0.0.1:443", "169.254.169.254:80", "10.0.0.1:443", "website.example.com:22"} {
				if conn, err := router.dial(context.Background(), router.gateways["JP"], address); err == nil {
					conn.Close()
					t.Fatal("unsafe destination accepted")
				}
			}
		})
	}
}

func TestWebshareConnectTimeout(t *testing.T) {
	opts := webshareOptions()
	opts.RequestTimeout = 40 * time.Millisecond
	router, err := NewWithOptions(opts, validator())
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	router.gatewayDial = func(context.Context, string, string) (net.Conn, error) {
		client, server := net.Pipe()
		go func() {
			defer close(done)
			defer server.Close()
			http.ReadRequest(bufio.NewReader(server))
			io.Copy(io.Discard, server) // never acknowledge CONNECT
		}()
		return client, nil
	}
	start := time.Now()
	if conn, err := router.dial(context.Background(), router.gateways["JP"], "website.example.com:443"); err == nil {
		conn.Close()
		t.Fatal("stalled proxy did not time out")
	}
	if time.Since(start) > time.Second {
		t.Fatal("configured request timeout ignored")
	}
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("timed-out connection leaked")
	}
}

func TestWebshareHTTPSProxyRequiresTrustedTLS(t *testing.T) {
	proxy := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("untrusted HTTPS proxy received credentials")
	}))
	defer proxy.Close()
	opts := webshareOptions()
	opts.ProxyServers["JP"] = proxy.URL
	router, err := NewWithOptions(opts, validator())
	if err != nil {
		t.Fatal(err)
	}
	if conn, err := router.dial(context.Background(), router.gateways["JP"], "website.example.com:443"); err == nil {
		conn.Close()
		t.Fatal("untrusted TLS proxy accepted")
	}
}
