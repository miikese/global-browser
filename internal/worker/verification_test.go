package worker

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"sync/atomic"
	"testing"
	"time"

	"global-browser/internal/browser"
	"global-browser/internal/routing"
	"global-browser/internal/security"
)

type verificationFixtureRoute struct{ fixtureRouting }

func (verificationFixtureRoute) Mode() string { return "webshare" }
func (f verificationFixtureRoute) ConfigureSession(ctx context.Context, region, gateway string) (routing.Route, error) {
	route, err := f.fixtureRouting.ConfigureSession(ctx, region, gateway)
	route.Status = routing.Status{Mode: "webshare", Status: "verified", Region: "US", IP: "1.1.1.1", ProxyConfigured: true, VerifiedBy: "gateway_probe"}
	// An offline HTTP fixture exercises Chromium's actual network path. The
	// production Webshare router always supplies routing.BrowserVerifyURL.
	route.VerificationURL = "http://93.184.215.14/verify"
	return route, err
}

func TestChromiumVerificationBeforeDestination(t *testing.T) {
	if os.Getenv("GLOBAL_BROWSER_INTEGRATION") != "1" {
		t.Skip("opt-in isolated Chromium routing verification")
	}
	for _, tc := range []struct {
		name, body     string
		status         int
		redirect, pass bool
	}{
		{"verified US", `{"success":true,"ip":"8.8.8.8","country_code":"US"}`, 200, false, true},
		{"wrong country", `{"success":true,"ip":"8.8.8.8","country_code":"GB"}`, 200, false, false},
		{"private IP", `{"success":true,"ip":"127.0.0.1","country_code":"US"}`, 200, false, false},
		{"unsuccessful", `{"success":false,"ip":"8.8.8.8","country_code":"US"}`, 200, false, false},
		{"missing success", `{"ip":"8.8.8.8","country_code":"US"}`, 200, false, false},
		{"malformed JSON", `invalid`, 200, false, false},
		{"redirect", `{"success":true,"ip":"8.8.8.8","country_code":"US"}`, 200, true, false},
		{"HTTP failure", `{"success":true,"ip":"8.8.8.8","country_code":"US"}`, 503, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var inspected, destinations atomic.Int32
			fixture := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/verify" || r.URL.Path == "/redirected" {
					inspected.Add(1)
					if tc.redirect && r.URL.Path == "/verify" {
						http.Redirect(w, r, "/redirected", 302)
						return
					}
					w.Header().Set("Content-Type", "application/json")
					w.WriteHeader(tc.status)
					fmt.Fprint(w, tc.body)
					return
				}
				if r.URL.Path == "/destination" {
					destinations.Add(1)
					fmt.Fprint(w, "<title>Destination through selected route</title>")
					return
				}
				http.NotFound(w, r)
			}))
			defer fixture.Close()
			local, err := NewLocal(security.NewValidator(fixtureResolver{}, time.Second), os.Getenv("BROWSER_PATH"), 5*time.Second)
			if err != nil {
				t.Fatal(err)
			}
			local.Routing = verificationFixtureRoute{fixtureRouting{fixture.Listener.Addr().String()}}
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()
			h, err := local.Open(ctx, browser.Request{Region: "US", URL: "http://example.com/destination"})
			if !tc.pass {
				if h != nil {
					h.Close()
					t.Fatal("unverified browser returned")
				}
				if !errors.Is(err, routing.ErrVerification) || destinations.Load() != 0 {
					t.Fatalf("failed route visited destination: %v, requests=%d", err, destinations.Load())
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			defer h.Close()
			status := h.(*localHandle).RoutingStatus()
			if status.Mode != "webshare" || status.Region != "US" || status.IP != "8.8.8.8" || status.VerifiedBy != "chromium" || !status.ProxyConfigured || inspected.Load() == 0 || destinations.Load() == 0 {
				t.Fatalf("browser did not verify and navigate through selected route: %+v", status)
			}
			frame, err := h.Frame(ctx)
			if err != nil || frame.State.Title != "Destination through selected route" {
				t.Fatalf("browser destination: %+v %v", frame.State, err)
			}
		})
	}
}

func TestBrowserObservationFailsClosed(t *testing.T) {
	v := security.NewValidator(fixtureResolver{}, time.Second)
	for _, observed := range []browserObservation{
		{IP: "8.8.8.8", Country: "GB"}, {IP: "127.0.0.1", Country: "US"}, {IP: "invalid", Country: "US"},
	} {
		if _, err := verifiedBrowserStatus(context.Background(), v, "webshare", "US", observed); !errors.Is(err, routing.ErrVerification) {
			t.Fatal("invalid observation accepted", observed)
		}
	}
}
