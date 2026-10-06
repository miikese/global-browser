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
	"global-browser/internal/regions"
	"global-browser/internal/security"
	"global-browser/internal/sessions"
)

const cloudflareOrigin = "https://resolutions-chronicle-horses-specifics.trycloudflare.com"

func TestLoginAllowedOriginsAndProxyCookies(t *testing.T) {
	registry, err := regions.Load("../../configs/regions.json")
	if err != nil {
		t.Fatal(err)
	}
	service := sessions.New(registry, security.NewValidator(testResolver{}, time.Second), browser.Mock{})
	defer service.Close()
	store, owner, password := accountStore(t)
	h := New(registry, service, "US", Options{
		Accounts: store, AllowedOrigins: []string{cloudflareOrigin},
		TrustedProxyCIDRs:  []netip.Prefix{netip.MustParsePrefix("127.0.0.1/32")},
		RateLimitPerMinute: 600, RateLimitBurst: 100,
	})
	body, _ := json.Marshal(map[string]string{"email": owner.Email, "password": password})
	for _, tc := range []struct {
		name, target, origin, peer, proto, forwardedHost string
		status                                           int
		secure                                           bool
	}{
		{"localhost", "http://localhost:8080", "http://localhost:8080", "127.0.0.1:1000", "", "", 200, false},
		{"loopback IPv4", "http://127.0.0.1:8080", "http://127.0.0.1:8080", "127.0.0.1:1000", "", "", 200, false},
		{"loopback IPv6", "http://[::1]:8080", "http://[::1]:8080", "[::1]:1000", "", "", 200, false},
		{"localhost wrong port", "http://localhost:8080", "http://localhost:8081", "127.0.0.1:1000", "", "", 403, false},
		{"localhost wrong scheme", "http://localhost:8080", "https://localhost:8080", "127.0.0.1:1000", "", "", 403, false},
		{"Cloudflare preserved host", cloudflareOrigin, cloudflareOrigin, "127.0.0.1:1000", "https", "", 200, true},
		{"Cloudflare rewritten host", "http://127.0.0.1:8080", cloudflareOrigin, "127.0.0.1:1000", "https", "", 200, true},
		{"Cloudflare forwarded host", "http://127.0.0.1:8080", cloudflareOrigin, "127.0.0.1:1000", "https", strings.TrimPrefix(cloudflareOrigin, "https://"), 200, true},
		{"equivalent default port", "http://127.0.0.1:8080", cloudflareOrigin + ":443", "127.0.0.1:1000", "https", "", 200, true},
		{"unknown origin", "http://127.0.0.1:8080", "https://evil.example.com", "127.0.0.1:1000", "https", "", 403, false},
		{"another Cloudflare tunnel", "http://127.0.0.1:8080", "https://other.trycloudflare.com", "127.0.0.1:1000", "https", "", 403, false},
		{"unlisted matching public host", "http://other.trycloudflare.com", "https://other.trycloudflare.com", "127.0.0.1:1000", "https", "", 403, false},
		{"unlisted forwarded public host", "http://127.0.0.1:8080", "https://other.trycloudflare.com", "127.0.0.1:1000", "https", "other.trycloudflare.com", 403, false},
		{"wrong Cloudflare scheme", "http://127.0.0.1:8080", strings.Replace(cloudflareOrigin, "https://", "http://", 1), "127.0.0.1:1000", "https", "", 403, false},
		{"wrong Cloudflare port", "http://127.0.0.1:8080", cloudflareOrigin + ":8443", "127.0.0.1:1000", "https", "", 403, false},
		{"untrusted HTTPS spoof cannot secure cookie", "http://127.0.0.1:8080", cloudflareOrigin, "198.51.100.8:1000", "https", "spoofed.example.com", 200, false},
		{"untrusted spoof cannot change local origin", "http://localhost:8080", "http://localhost:8080", "198.51.100.8:1000", "https", "spoofed.example.com", 200, false},
		{"malformed trusted host", "http://127.0.0.1:8080", cloudflareOrigin, "127.0.0.1:1000", "https", "one.example.com,two.example.com", 400, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest("POST", tc.target+"/api/auth/login", strings.NewReader(string(body)))
			// TLS terminates at cloudflared, so the upstream request is HTTP.
			r.TLS = nil
			r.RemoteAddr = tc.peer
			r.Header.Set("Content-Type", "application/json")
			r.Header.Set("Origin", tc.origin)
			r.Header.Set("X-Forwarded-Proto", tc.proto)
			r.Header.Set("X-Forwarded-Host", tc.forwardedHost)
			prepareCSRF(h, r)
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			if w.Code != tc.status {
				t.Fatalf("status %d want %d: %s", w.Code, tc.status, w.Body.String())
			}
			cookies := w.Result().Cookies()
			if tc.status != 200 {
				if len(cookies) != 0 {
					t.Fatal("rejected login set a cookie")
				}
				return
			}
			if len(cookies) != 1 || cookies[0].Secure != tc.secure || !cookies[0].HttpOnly || cookies[0].SameSite != http.SameSiteStrictMode {
				t.Fatal("incorrect login cookie protection")
			}
		})
	}
}

func TestOriginlessCrossSiteRequestsRejected(t *testing.T) {
	h := testHandler(t, Options{AllowedOrigins: []string{cloudflareOrigin}, RateLimitPerMinute: 600, RateLimitBurst: 100})
	for _, tc := range []struct {
		name, site string
		origins    []string
		status     int
	}{
		{"non-browser client", "", nil, 200},
		{"same-origin browser", "same-origin", nil, 200},
		{"cross-site browser without origin", "cross-site", nil, 403},
		{"multiple origins", "same-origin", []string{cloudflareOrigin, "https://evil.example.com"}, 403},
		{"multiple origins in one header", "same-origin", []string{cloudflareOrigin + " https://evil.example.com"}, 403},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest("GET", "http://localhost:8080/api/auth/me", nil)
			r.Header.Set("Sec-Fetch-Site", tc.site)
			r.Header["Origin"] = tc.origins
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			if w.Code != tc.status {
				t.Fatalf("status %d want %d", w.Code, tc.status)
			}
		})
	}
}

func TestAPIAllowedOrigins(t *testing.T) {
	for _, origin := range []string{cloudflareOrigin, "http://localhost:8080", "https://unknown.trycloudflare.com"} {
		t.Run(origin, func(t *testing.T) {
			h := testHandler(t, Options{AllowedOrigins: []string{cloudflareOrigin}, RateLimitPerMinute: 600, RateLimitBurst: 100})
			for _, endpoint := range []struct {
				method, path, body string
				status             int
			}{
				{"GET", "/api/auth/me", "", 200},
				{"GET", "/api/admin/users", "", 200},
				{"POST", "/api/sessions", `{"url":"https://example.com","region":"US"}`, 201},
				{"POST", "/api/auth/logout", "", 204},
			} {
				t.Run(endpoint.method+endpoint.path, func(t *testing.T) {
					r := httptest.NewRequest(endpoint.method, "http://localhost:8080"+endpoint.path, strings.NewReader(endpoint.body))
					r.Header.Set("Content-Type", "application/json")
					r.Header.Set("Origin", origin)
					w := httptest.NewRecorder()
					h.ServeHTTP(w, r)
					if origin == "https://unknown.trycloudflare.com" {
						if w.Code != 403 || !strings.Contains(w.Body.String(), `"code":"origin_denied"`) {
							t.Fatalf("unknown origin accepted: %d %s", w.Code, w.Body.String())
						}
					} else if w.Code != endpoint.status {
						t.Fatalf("allowed origin rejected: %d %s", w.Code, w.Body.String())
					}
				})
			}
		})
	}
}

func TestWebSocketConfiguredOriginWithRewrittenHost(t *testing.T) {
	server := httptest.NewServer(testHandler(t, Options{
		AllowedOrigins:     []string{cloudflareOrigin, "http://[::1]:8080"},
		TrustedProxyCIDRs:  []netip.Prefix{netip.MustParsePrefix("127.0.0.1/32")},
		RateLimitPerMinute: 600, RateLimitBurst: 100,
	}))
	defer server.Close()
	r, _ := http.NewRequest("POST", server.URL+"/api/sessions", strings.NewReader(`{"url":"https://example.com","region":"US"}`))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Origin", cloudflareOrigin)
	r.Header.Set("X-Forwarded-Proto", "https")
	response, err := server.Client().Do(r)
	if err != nil {
		t.Fatal(err)
	}
	var session browser.Session
	err = json.NewDecoder(response.Body).Decode(&session)
	response.Body.Close()
	if response.StatusCode != 201 || err != nil || session.ID == "" {
		t.Fatalf("session creation failed: %d %v", response.StatusCode, err)
	}
	for _, tc := range []struct {
		name    string
		origins []string
		proto   string
		allowed bool
	}{
		{"localhost", []string{server.URL}, "", true},
		{"configured Cloudflare", []string{cloudflareOrigin}, "https", true},
		{"configured IPv6 origin", []string{"http://[::1]:8080"}, "", true},
		{"unknown Cloudflare", []string{"https://other.trycloudflare.com"}, "https", false},
		{"unknown origin", []string{"https://evil.example.com"}, "https", false},
		{"missing origin", nil, "https", false},
		{"opaque origin", []string{"null"}, "https", false},
		{"duplicate origins", []string{cloudflareOrigin, "https://evil.example.com"}, "https", false},
		{"origin URL with path", []string{cloudflareOrigin + "/path"}, "https", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			wsURL := "ws" + strings.TrimPrefix(server.URL, "http") + "/api/sessions/" + session.ID + "/ws"
			conn, response, err := websocket.Dial(ctx, wsURL, &websocket.DialOptions{HTTPHeader: http.Header{"Origin": tc.origins, "X-Forwarded-Proto": {tc.proto}}})
			if !tc.allowed {
				if conn != nil {
					conn.CloseNow()
				}
				if err == nil || response == nil || response.StatusCode != 403 {
					t.Fatalf("origin was not rejected: %v", err)
				}
				return
			}
			if err != nil {
				t.Fatal("allowed WebSocket origin rejected", err)
			}
			defer conn.CloseNow()
			if tc.name == "configured Cloudflare" {
				if err := wsjson.Write(ctx, conn, map[string]string{"type": "authenticate", "token": session.AccessToken}); err != nil {
					t.Fatal(err)
				}
				var message map[string]any
				if err := wsjson.Read(ctx, conn, &message); err != nil || message["type"] != "ready" {
					t.Fatal("stream authentication failed", err)
				}
			}
		})
	}
}
