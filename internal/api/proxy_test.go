package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
	"global-browser/internal/browser"
)

func TestForwardingTrustAndClientAddress(t *testing.T) {
	trusted := []netip.Prefix{netip.MustParsePrefix("127.0.0.1/32"), netip.MustParsePrefix("::1/128")}
	for _, tc := range []struct {
		name, peer, proto, chain, origin, client string
		allowed                                  bool
		status                                   int
	}{
		{"trusted TLS proxy", "127.0.0.1:1000", "https", "198.51.100.8", "https://browser.example.com", "198.51.100.8", true, 200},
		{"untrusted spoof", "198.51.100.8:1000", "https", "203.0.113.9", "https://browser.example.com", "198.51.100.8", false, 200},
		{"spoofed leftmost", "127.0.0.1:1000", "https", "203.0.113.9, 198.51.100.8, ::1", "https://browser.example.com", "198.51.100.8", true, 200},
		{"foreign origin", "127.0.0.1:1000", "https", "198.51.100.8", "https://evil.example.com", "198.51.100.8", false, 200},
		{"multiple protocols", "127.0.0.1:1000", "https,http", "", "https://browser.example.com", "", false, 400},
		{"invalid forwarded IP", "127.0.0.1:1000", "https", "garbage", "https://browser.example.com", "", false, 400},
	} {
		t.Run(tc.name, func(t *testing.T) {
			handler := forwarded(trusted, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				info := r.Context().Value(requestInfoKey{}).(requestInfo)
				if info.clientIP != tc.client || sameOrigin(r, true) != tc.allowed {
					t.Errorf("incorrect forwarded metadata: %+v", info)
				}
			}))
			r := httptest.NewRequest("POST", "http://browser.example.com/api/sessions", nil)
			r.RemoteAddr = tc.peer
			r.Header.Set("X-Forwarded-Proto", tc.proto)
			r.Header.Set("X-Forwarded-For", tc.chain)
			r.Header.Set("Origin", tc.origin)
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, r)
			if w.Code != tc.status {
				t.Fatalf("status %d want %d", w.Code, tc.status)
			}
		})
	}
}

func TestRateLimitsUseTrustedClientAndKeepHealthAvailable(t *testing.T) {
	handler := forwarded([]netip.Prefix{netip.MustParsePrefix("127.0.0.1/32")}, rateLimited(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(200) }), 1, 2))
	request := func(path, ip, method string) int {
		r := httptest.NewRequest(method, path, nil)
		r.RemoteAddr = "127.0.0.1:1234"
		r.Header.Set("X-Forwarded-For", ip)
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		return w.Code
	}
	if request("/api/sessions", "198.51.100.1", "POST") != 200 || request("/api/sessions/id/ws", "198.51.100.1", "GET") != 200 || request("/api/sessions", "198.51.100.1", "POST") != 429 {
		t.Fatal("rate limit not enforced")
	}
	if request("/api/sessions", "198.51.100.2", "POST") != 200 {
		t.Fatal("distinct client shared rate limit")
	}
	if request("/api/health", "198.51.100.1", "GET") != 200 {
		t.Fatal("health rate limited")
	}
}

func TestWebSocketBehindTrustedHTTPSProxy(t *testing.T) {
	server := httptest.NewServer(testHandler(t, Options{TrustedProxyCIDRs: []netip.Prefix{netip.MustParsePrefix("127.0.0.1/32")}, RateLimitPerMinute: 30, RateLimitBurst: 10}))
	defer server.Close()
	resp, err := http.Post(server.URL+"/api/sessions", "application/json", strings.NewReader(`{"url":"https://example.com","region":"US"}`))
	if err != nil {
		t.Fatal(err)
	}
	var session browser.Session
	err = json.NewDecoder(resp.Body).Decode(&session)
	resp.Body.Close()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	url := "ws" + strings.TrimPrefix(server.URL, "http") + "/api/sessions/" + session.ID + "/ws"
	conn, _, err := websocket.Dial(ctx, url, &websocket.DialOptions{HTTPHeader: http.Header{"Origin": []string{"https" + strings.TrimPrefix(server.URL, "http")}, "X-Forwarded-Proto": []string{"https"}, "X-Forwarded-For": []string{"198.51.100.8"}}})
	if err != nil {
		t.Fatal("HTTPS proxy origin rejected", err)
	}
	defer conn.CloseNow()
	if err = wsjson.Write(ctx, conn, map[string]string{"type": "authenticate", "token": session.AccessToken}); err != nil {
		t.Fatal(err)
	}
	var message map[string]any
	if err = wsjson.Read(ctx, conn, &message); err != nil || message["type"] != "ready" {
		t.Fatal("no authenticated stream", err)
	}
	if err = wsjson.Read(ctx, conn, &message); err != nil || message["type"] != "state" {
		t.Fatal("no stream state", err)
	}
	if kind, _, err := conn.Read(ctx); err != nil || kind != websocket.MessageBinary {
		t.Fatal("no remote frame", err)
	}
}

func TestForwardedHostAndProtocolRequireTrustedPeer(t *testing.T) {
	loopback := []netip.Prefix{netip.MustParsePrefix("127.0.0.1/32")}
	for _, tc := range []struct {
		name, peer, origin string
		trusted            []netip.Prefix
		proto, host        []string
		allowed            bool
		status             int
	}{
		{"trusted forwarded origin", "127.0.0.1:1000", cloudflareOrigin, loopback, []string{"https"}, []string{strings.TrimPrefix(cloudflareOrigin, "https://")}, true, 200},
		{"untrusted forwarded origin", "198.51.100.8:1000", cloudflareOrigin, loopback, []string{"https"}, []string{strings.TrimPrefix(cloudflareOrigin, "https://")}, false, 200},
		{"no proxy trust configured", "127.0.0.1:1000", cloudflareOrigin, nil, []string{"https"}, []string{strings.TrimPrefix(cloudflareOrigin, "https://")}, false, 200},
		{"untrusted malformed headers ignored", "198.51.100.8:1000", "http://localhost:8080", loopback, []string{"garbage"}, []string{"garbage/path"}, true, 200},
		{"duplicate host headers", "127.0.0.1:1000", cloudflareOrigin, loopback, []string{"https"}, []string{"one.example.com", "two.example.com"}, false, 400},
		{"duplicate protocol headers", "127.0.0.1:1000", cloudflareOrigin, loopback, []string{"https", "http"}, nil, false, 400},
		{"host contains credentials", "127.0.0.1:1000", cloudflareOrigin, loopback, []string{"https"}, []string{"user@browser.example.com"}, false, 400},
		{"host contains a path", "127.0.0.1:1000", cloudflareOrigin, loopback, []string{"https"}, []string{"browser.example.com/path"}, false, 400},
		{"host contains a wildcard", "127.0.0.1:1000", cloudflareOrigin, loopback, []string{"https"}, []string{"*.trycloudflare.com"}, false, 400},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := forwarded(tc.trusted, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if sameOrigin(r, true) != tc.allowed {
					t.Fatal("forwarding trust did not enforce the expected origin")
				}
			}))
			r := httptest.NewRequest("POST", "http://localhost:8080/api/auth/login", nil)
			r.RemoteAddr = tc.peer
			r.Header.Set("Origin", tc.origin)
			r.Header["X-Forwarded-Proto"] = tc.proto
			r.Header["X-Forwarded-Host"] = tc.host
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			if w.Code != tc.status {
				t.Fatalf("status %d want %d", w.Code, tc.status)
			}
		})
	}
}
