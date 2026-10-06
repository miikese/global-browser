package routing

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"reflect"
	"sync"
	"testing"
	"time"
)

func TestVerificationFallback(t *testing.T) {
	for _, tc := range []struct {
		name, body           string
		status               int
		slow, fallback, pass bool
	}{
		{"primary success", `{"ip":"8.8.8.8","country_code":"JP"}`, 200, false, false, true},
		{"ipwhois primary success", `{"ip":"8.8.8.8","success":true,"country":"Japan","country_code":"JP"}`, 200, false, false, true},
		{"rate limited", "", 429, false, true, true},
		{"temporary bad gateway", "", 502, false, true, true},
		{"temporary unavailable", "", 503, false, true, true},
		{"timeout", "", 200, true, true, true},
		{"unusable response", "broken", 200, false, true, true},
		{"unsuccessful response", `{"success":false}`, 200, false, true, true},
		{"unsuccessful matching observation", `{"ip":"8.8.8.8","success":false,"country":"Japan","country_code":"JP"}`, 200, false, true, true},
		{"missing country code", `{"ip":"8.8.8.8","success":true,"country":"Japan"}`, 200, false, true, true},
		{"trailing JSON", `{"ip":"8.8.8.8","country_code":"JP"} {}`, 200, false, true, true},
		{"mismatch", `{"ip":"8.8.8.8","country_code":"US"}`, 200, false, false, false},
		{"mismatch with provider failure", `{"success":false,"ip":"8.8.8.8","country_code":"US"}`, 200, false, false, false},
		{"private observation", `{"ip":"127.0.0.1","country_code":"JP"}`, 200, false, false, false},
		{"permanent http error", "", 403, false, false, false},
		{"redirect", "", 302, false, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var mu sync.Mutex
			var called []string
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				mu.Lock()
				called = append(called, r.URL.Path)
				mu.Unlock()
				if r.URL.Path == "/fallback" {
					w.Write([]byte(`{"success":true,"ip":"8.8.8.8","country":"Japan","country_code":"JP"}`))
					return
				}
				if tc.slow {
					<-r.Context().Done()
					return
				}
				if tc.status == 302 {
					w.Header().Set("Location", "/fallback")
				}
				w.WriteHeader(tc.status)
				w.Write([]byte(tc.body))
			}))
			defer server.Close()
			router := &Router{mode: "webshare", validator: validator(), verificationURL: "http://inspection.example.com/primary", fallbackVerificationURL: "http://inspection.example.com/fallback", requestTimeout: 200 * time.Millisecond}
			dial := func(ctx context.Context, _, _ string) (net.Conn, error) {
				return (&net.Dialer{}).DialContext(ctx, "tcp", server.Listener.Addr().String())
			}
			result, err := router.HealthCheck(context.Background(), dial, "JP")
			if (err == nil) != tc.pass {
				t.Fatalf("unexpected verification: %+v %v", result, err)
			}
			if tc.pass && (result.Region != "JP" || result.IP == "") {
				t.Fatal("missing verified routing", result)
			}
			want := []string{"/primary"}
			if tc.fallback {
				want = append(want, "/fallback")
			}
			mu.Lock()
			defer mu.Unlock()
			if !reflect.DeepEqual(called, want) {
				t.Fatalf("called %v, want %v", called, want)
			}
		})
	}
}

func TestVerificationFallbackFailure(t *testing.T) {
	for _, tc := range []struct {
		name, body string
		status     int
	}{
		{"rate limited", "", 429},
		{"unusable response", "broken", 200},
		{"unsuccessful response", `{"success":false}`, 200},
		{"unsuccessful matching observation", `{"success":false,"ip":"8.8.8.8","country":"Japan","country_code":"JP"}`, 200},
		{"country mismatch", `{"success":true,"ip":"8.8.8.8","country":"Japan","country_code":"US"}`, 200},
		{"private observation", `{"success":true,"ip":"127.0.0.1","country":"Japan","country_code":"JP"}`, 200},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var mu sync.Mutex
			var called []string
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				mu.Lock()
				called = append(called, r.URL.Path)
				mu.Unlock()
				if r.URL.Path == "/primary" {
					w.WriteHeader(http.StatusTooManyRequests)
					return
				}
				w.WriteHeader(tc.status)
				w.Write([]byte(tc.body))
			}))
			defer server.Close()
			router := &Router{mode: "webshare", validator: validator(), verificationURL: "http://inspection.example.com/primary", fallbackVerificationURL: "http://inspection.example.com/fallback", requestTimeout: time.Second}
			dial := func(ctx context.Context, _, _ string) (net.Conn, error) {
				return (&net.Dialer{}).DialContext(ctx, "tcp", server.Listener.Addr().String())
			}
			result, err := router.HealthCheck(context.Background(), dial, "JP")
			if !errors.Is(err, ErrVerification) || result.Status == "verified" {
				t.Fatalf("failed fallback verified: %+v %v", result, err)
			}
			mu.Lock()
			defer mu.Unlock()
			if !reflect.DeepEqual(called, []string{"/primary", "/fallback"}) {
				t.Fatalf("called %v, want primary then fallback", called)
			}
		})
	}
}

func TestVerificationAuthDoesNotFallback(t *testing.T) {
	calls := 0
	router := &Router{validator: validator(), verificationURL: "https://inspection.example.com/primary", fallbackVerificationURL: "https://inspection.example.com/fallback", requestTimeout: time.Second}
	dial := func(context.Context, string, string) (net.Conn, error) { calls++; return nil, ErrAuthentication }
	_, err := router.HealthCheck(context.Background(), dial, "JP")
	if !errors.Is(err, ErrAuthentication) || calls != 1 {
		t.Fatal("auth failure used fallback", err, calls)
	}
}
