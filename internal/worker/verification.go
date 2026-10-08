package worker

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"sync/atomic"

	"github.com/chromedp/cdproto/network"
	"github.com/chromedp/chromedp"
	"global-browser/internal/browser"
	"global-browser/internal/routing"
	"global-browser/internal/security"
)

// Only these safe fields cross the worker boundary. The response body, headers,
// credentials and other location details are never returned or logged.
type browserObservation struct {
	IP      string `json:"ip"`
	Country string `json:"country_code"`
	Success *bool  `json:"success,omitempty"`
}

func verifiedBrowserStatus(ctx context.Context, validator *security.Validator, mode, region string, observed browserObservation) (routing.Status, error) {
	if (mode != "webshare" && mode != "provider") || observed.Country != region || len(region) != 2 || net.ParseIP(observed.IP) == nil || observed.Success != nil && !*observed.Success || mode == "webshare" && observed.Success == nil {
		return routing.Status{}, routing.ErrVerification
	}
	if _, err := validator.Validate(ctx, "https://"+net.JoinHostPort(observed.IP, "443")); err != nil {
		return routing.Status{}, routing.ErrVerification
	}
	return routing.Status{Mode: mode, Status: "verified", IP: observed.IP, Region: observed.Country, ProxyConfigured: true, VerifiedBy: "chromium"}, nil
}

func (c *chromium) verify(w http.ResponseWriter, r *http.Request) {
	var command browser.Command
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&command) != nil || command.Type != "navigate" || command.Validate() != nil {
		http.Error(w, "invalid verification request", 400)
		return
	}
	c.commandMu.Lock()
	defer c.commandMu.Unlock()
	ctx, cancel := context.WithTimeout(c.ctx, c.timeout)
	defer cancel()
	stop := context.AfterFunc(r.Context(), cancel)
	defer stop()
	var status atomic.Int64
	var redirected atomic.Bool
	listening, stopListening := context.WithCancel(c.ctx)
	defer stopListening()
	chromedp.ListenTarget(listening, func(event any) {
		switch event := event.(type) {
		case *network.EventRequestWillBeSent:
			if event.FrameID == c.mainFrame && event.Type == network.ResourceTypeDocument && event.RedirectResponse != nil {
				redirected.Store(true)
			}
		case *network.EventResponseReceived:
			if event.FrameID == c.mainFrame && event.Type == network.ResourceTypeDocument {
				status.Store(event.Response.Status)
			}
		}
	})
	fail := func(stage string) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusServiceUnavailable)
		_ = json.NewEncoder(w).Encode(map[string]string{"code": "BROWSER_VERIFICATION_" + stage})
	}
	if err := c.execute(ctx, command); err != nil {
		fail("NAVIGATION_FAILED")
		return
	}
	var result struct {
		URL  string `json:"url"`
		Body string `json:"body"`
	}
	// Wait for the document body as navigation may finish at DOMContentLoaded.
	if err := chromedp.Run(ctx, chromedp.Evaluate(`({url:location.href,body:(document.body?.innerText || '').slice(0,16385)})`, &result)); err != nil {
		fail("READ_FAILED")
		return
	}
	if redirected.Load() {
		fail("REDIRECTED")
		return
	}
	if status.Load() != 200 {
		fail("HTTP_FAILED")
		return
	}
	if result.URL != command.URL {
		fail("URL_CHANGED")
		return
	}
	if len(result.Body) > 16384 {
		fail("BODY_TOO_LARGE")
		return
	}
	var observed browserObservation
	if json.Unmarshal([]byte(result.Body), &observed) != nil {
		fail("JSON_FAILED")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(observed)
}
