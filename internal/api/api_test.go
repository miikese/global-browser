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

	"global-browser/internal/browser"
	"global-browser/internal/regions"
	"global-browser/internal/routing"
	"global-browser/internal/security"
	"global-browser/internal/sessions"
)

type testResolver struct{}

func (testResolver) LookupNetIP(context.Context, string, string) ([]netip.Addr, error) {
	return []netip.Addr{netip.MustParseAddr("93.184.215.14")}, nil
}

type routedTestWorker struct {
	status routing.Status
	err    error
}
type routedTestHandle struct {
	browser.Handle
	status routing.Status
}

func (h routedTestHandle) RoutingStatus() routing.Status { return h.status }
func (w routedTestWorker) Open(ctx context.Context, req browser.Request) (browser.Handle, error) {
	if w.err != nil {
		return nil, w.err
	}
	h, err := (browser.Mock{}).Open(ctx, req)
	return routedTestHandle{Handle: h, status: w.status}, err
}

func TestRegionalModeAndFailures(t *testing.T) {
	for _, mode := range []string{"provider", "webshare"} {
		for _, tc := range []struct {
			name   string
			status routing.Status
			err    error
			want   int
		}{
			{"verified", routing.Status{Mode: mode, Status: "verified", IP: "8.8.8.8", Region: "US", ProxyConfigured: true, VerifiedBy: "chromium"}, nil, 201},
			{"missing proxy", routing.Status{}, routing.ErrUnavailable, 503},
			{"authentication failure", routing.Status{}, routing.ErrAuthentication, 503},
			{"connection failure", routing.Status{}, routing.ErrConnection, 503},
			{"failed verification", routing.Status{}, routing.ErrVerification, 503},
			{"gateway-only verification", routing.Status{Mode: mode, Status: "verified", IP: "8.8.8.8", Region: "US", ProxyConfigured: true, VerifiedBy: "gateway_probe"}, nil, 503},
			{"local fallback", routing.Status{Mode: "local", Status: "local"}, nil, 503},
			{"wrong country", routing.Status{Mode: mode, Status: "verified", IP: "8.8.8.8", Region: "GB"}, nil, 503},
		} {
			t.Run(mode+"/"+tc.name, func(t *testing.T) {
				registry, err := regions.Load("../../configs/regions.json")
				if err != nil {
					t.Fatal(err)
				}
				service := sessions.New(registry, security.NewValidator(testResolver{}, time.Second), routedTestWorker{status: tc.status, err: tc.err}, sessions.Options{
					Timeout: time.Minute, DisconnectTimeout: time.Minute, MaxSessions: 1, RoutingMode: mode,
				})
				defer service.Close()
				store, owner, password := accountStore(t)
				raw := New(registry, service, "US", Options{Accounts: store})
				h := loggedInTransport(raw, loginCookie(t, raw, owner.Email, password))
				for _, endpoint := range []string{"/api/health", "/api/regions"} {
					w := httptest.NewRecorder()
					h.ServeHTTP(w, httptest.NewRequest("GET", endpoint, nil))
					if w.Code != 200 || !strings.Contains(w.Body.String(), `"mode":"`+mode+`"`) {
						t.Fatal("routing mode not reported")
					}
				}
				req := httptest.NewRequest("POST", "/api/sessions", strings.NewReader(`{"url":"https://example.com","region":"US"}`))
				req.Header.Set("Content-Type", "application/json")
				w := httptest.NewRecorder()
				h.ServeHTTP(w, req)
				if w.Code != tc.want {
					t.Fatalf("got %d, expected %d", w.Code, tc.want)
				}
				code := "PROXY_VERIFICATION_FAILED"
				if tc.name == "missing proxy" {
					code = "PROXY_CONFIGURATION_ERROR"
				}
				if tc.name == "authentication failure" {
					code = "PROXY_AUTH_ERROR"
				}
				if tc.name == "connection failure" {
					code = "PROXY_CONNECTION_ERROR"
				}
				if tc.want == 503 && !strings.Contains(w.Body.String(), `"code":"`+code+`"`) {
					t.Fatal("routing error not reported")
				}
				if tc.want == 201 && (!strings.Contains(w.Body.String(), `"mode":"`+mode+`"`) || !strings.Contains(w.Body.String(), `"observed_region":"US"`)) {
					t.Fatal("verified session routing not reported")
				}
			})
		}
	}
}

func testHandler(t *testing.T, options ...Options) http.Handler {
	t.Helper()
	if len(options) == 0 {
		// Validation tables exercise many requests; rate limiting is tested
		// separately with the production limits and trusted client addresses.
		options = []Options{{RateLimitPerMinute: 600, RateLimitBurst: 100}}
	}
	r, err := regions.Load("../../configs/regions.json")
	if err != nil {
		t.Fatal(err)
	}
	s := sessions.New(r, security.NewValidator(testResolver{}, time.Second), browser.Mock{})
	t.Cleanup(s.Close)
	store, owner, password := accountStore(t)
	options[0].Accounts = store
	raw := New(r, s, "US", options...)
	return loggedInTransport(raw, loginCookie(t, raw, owner.Email, password))
}

func TestReadEndpointsAndEmbeddedAssets(t *testing.T) {
	h := testHandler(t)
	for _, tc := range []struct{ path, content string }{
		{"/api/health", `"status":"ok"`}, {"/api/regions", `"code":"NG"`},
		{"/", "Set your destination"}, {"/styles.css", ":root"}, {"/app.js", "suggestRegion"}, {"/country.js", "Intl.Locale"},
		{"/ai.js", "createAIPanel"},
	} {
		t.Run(tc.path, func(t *testing.T) {
			w := httptest.NewRecorder()
			h.ServeHTTP(w, httptest.NewRequest("GET", tc.path, nil))
			if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), tc.content) {
				t.Fatalf("unexpected response: %d %s", w.Code, w.Body.String())
			}
			if w.Header().Get("Content-Security-Policy") == "" || w.Header().Get("X-Content-Type-Options") != "nosniff" || w.Header().Get("Cache-Control") != "no-store" {
				t.Fatal("missing security headers")
			}
		})
	}
	for _, path := range []string{"/configs/regions.json", "/go.mod", "/missing", "/api/missing"} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		if w.Code != http.StatusNotFound {
			t.Errorf("%s: expected 404, got %d", path, w.Code)
		}
	}
}

func TestSessionCreation(t *testing.T) {
	h := testHandler(t)
	for _, tc := range []struct {
		name, body, contentType, origin string
		status                          int
	}{
		{"valid", `{"url":"https://example.com","region":"US"}`, "application/json", "http://example.com", 201},
		{"lowercase region", `{"url":"https://example.com","region":"jp"}`, "application/json; charset=utf-8", "", 201},
		{"unknown region", `{"url":"https://example.com","region":"XX"}`, "application/json", "", 400},
		{"missing url", `{"region":"US"}`, "application/json", "", 400},
		{"missing region", `{"url":"https://example.com"}`, "application/json", "", 400},
		{"null", `null`, "application/json", "", 400},
		{"private URL", `{"url":"http://127.0.0.1","region":"US"}`, "application/json", "", 400},
		{"metadata URL", `{"url":"http://169.254.169.254","region":"US"}`, "application/json", "", 400},
		{"malformed", `{`, "application/json", "", 400},
		{"unknown field", `{"url":"https://example.com","region":"US","proxy":"bad"}`, "application/json", "", 400},
		{"wrong type", `{"url":42,"region":"US"}`, "application/json", "", 400},
		{"trailing JSON", `{"url":"https://example.com","region":"US"} {}`, "application/json", "", 400},
		{"oversized", `{"url":"` + strings.Repeat("a", 5000) + `","region":"US"}`, "application/json", "", 413},
		{"oversized trailing whitespace", `{"url":"https://example.com","region":"US"}` + strings.Repeat(" ", 5000), "application/json", "", 413},
		{"wrong content type", `{}`, "text/plain", "", 415},
		{"foreign origin", `{}`, "application/json", "https://evil.example", 403},
		{"opaque origin", `{}`, "application/json", "null", 403},
		{"cross-scheme origin", `{}`, "application/json", "https://example.com", 403},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest("POST", "/api/sessions", strings.NewReader(tc.body))
			r.Header.Set("Content-Type", tc.contentType)
			r.Header.Set("Origin", tc.origin)
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			if w.Code != tc.status {
				t.Fatalf("got %d: %s, want %d", w.Code, w.Body.String(), tc.status)
			}
			if tc.status == 201 {
				var session browser.Session
				if err := json.Unmarshal(w.Body.Bytes(), &session); err != nil || session.Mode != "local" || session.ID == "" || session.Status != "ready" {
					t.Fatalf("invalid session: %+v %v", session, err)
				}
			} else {
				var payload struct {
					Error struct {
						Code string `json:"code"`
					} `json:"error"`
				}
				if err := json.Unmarshal(w.Body.Bytes(), &payload); err != nil || payload.Error.Code == "" {
					t.Fatalf("invalid error response: %s", w.Body.String())
				}
			}
		})
	}
}

func TestMethodRestrictions(t *testing.T) {
	h := testHandler(t)
	for _, tc := range []struct{ method, path string }{{"GET", "/api/sessions"}, {"POST", "/api/health"}, {"OPTIONS", "/api/sessions"}, {"POST", "/"}} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(tc.method, tc.path, nil))
		if w.Code != http.StatusMethodNotAllowed || w.Header().Get("Access-Control-Allow-Origin") != "" {
			t.Fatalf("unexpected method/CORS response for %s %s: %d", tc.method, tc.path, w.Code)
		}
	}
}
