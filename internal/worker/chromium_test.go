package worker

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"strconv"
	"testing"
	"time"

	"github.com/chromedp/chromedp"
	"global-browser/internal/browser"
	"global-browser/internal/routing"
	"global-browser/internal/security"
)

// The test executable is re-used inside the same worker sandbox as the server.
func TestMain(m *testing.M) {
	if len(os.Args) == 4 && os.Args[1] == "--browser-worker" {
		timeout, err := time.ParseDuration(os.Args[3])
		if err != nil {
			os.Exit(2)
		}
		// Offline HTTP fixtures have no TLS certificate. Disable automatic HTTPS
		// upgrades only in this test executable; production Run keeps its defaults.
		if run(os.Args[2], timeout, chromedp.Flag("disable-features", "HttpsUpgrades")) != nil {
			os.Exit(1)
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}

type fixtureResolver struct{}

func (fixtureResolver) LookupNetIP(context.Context, string, string) ([]netip.Addr, error) {
	return []netip.Addr{netip.MustParseAddr("93.184.215.14")}, nil
}

type fixtureRouting struct{ address string }

func (f fixtureRouting) Mode() string                { return "local" }
func (f fixtureRouting) RegionAvailable(string) bool { return true }
func (f fixtureRouting) ConfigureSession(context.Context, string, string) (routing.Route, error) {
	return routing.Route{Status: routing.Status{Mode: "local", Status: "local"}, Dial: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "tcp", f.address)
	}}, nil
}

func TestChromiumNavigationControlsRecoveryAndCleanup(t *testing.T) {
	if os.Getenv("GLOBAL_BROWSER_INTEGRATION") != "1" {
		t.Skip("opt-in isolated Chromium test")
	}
	fixture := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/blocked":
			w.WriteHeader(403)
			w.Write([]byte("<title>Blocked fixture</title>Blocked"))
		case "/missing":
			w.WriteHeader(404)
			w.Write([]byte("<title>Missing fixture</title>Missing"))
		case "/slow":
			<-r.Context().Done()
		case "/image":
			<-r.Context().Done()
		case "/slow-resource":
			w.Write([]byte(`<title>Document ready</title><img src="/image">`))
		case "/second":
			w.Write([]byte("<title>Second page</title>Second"))
		default:
			w.Write([]byte(`<html><title>Interaction fixture</title><body style="margin:0;height:3000px" onscroll="document.title='Scrolled'"><input style="position:absolute;left:0;top:0;width:300px;height:60px" oninput="document.title='Typed '+this.value"><button style="position:absolute;left:0;top:100px;width:300px;height:60px" onclick="document.title='Clicked'">Click</button></body></html>`))
		}
	}))
	defer fixture.Close()
	v := security.NewValidator(fixtureResolver{}, time.Second)
	worker, err := NewLocal(v, os.Getenv("BROWSER_PATH"), 2*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	worker.Routing = fixtureRouting{address: fixture.Listener.Addr().String()}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	h, err := worker.Open(ctx, browser.Request{URL: "http://example.com/", Region: "US"})
	if err != nil {
		t.Fatal("isolated Chromium launch", err)
	}
	defer h.Close()
	command := func(c browser.Command) {
		t.Helper()
		if err := h.Control(ctx, c); err != nil {
			t.Fatalf("%s: %v", c.Type, err)
		}
	}
	wait := func(title, code string) {
		t.Helper()
		until := time.Now().Add(5 * time.Second)
		for time.Now().Before(until) {
			frame, err := h.Frame(ctx)
			if err == nil && len(frame.Image) > 100 && frame.State.Title == title && frame.State.ErrorCode == code {
				return
			}
			time.Sleep(50 * time.Millisecond)
		}
		frame, err := h.Frame(ctx)
		t.Fatalf("frame want %q/%q, got %+v, image bytes %d: %v", title, code, frame.State, len(frame.Image), err)
	}
	wait("Interaction fixture", "")
	command(browser.Command{Type: "mousedown", X: 100, Y: 130, Button: "left"})
	command(browser.Command{Type: "mouseup", X: 100, Y: 130, Button: "left"})
	wait("Clicked", "")
	command(browser.Command{Type: "mousedown", X: 100, Y: 30, Button: "left"})
	command(browser.Command{Type: "mouseup", X: 100, Y: 30, Button: "left"})
	for _, key := range "Hello" {
		command(browser.Command{Type: "keydown", Key: string(key), Code: "Key" + string(key)})
		command(browser.Command{Type: "keyup", Key: string(key), Code: "Key" + string(key)})
	}
	wait("Typed Hello", "")
	command(browser.Command{Type: "scroll", X: 400, Y: 300, DeltaY: 600})
	wait("Scrolled", "")
	command(browser.Command{Type: "navigate", URL: "http://example.com/second"})
	wait("Second page", "")
	command(browser.Command{Type: "back"})
	wait("Scrolled", "")
	command(browser.Command{Type: "forward"})
	wait("Second page", "")
	command(browser.Command{Type: "reload"})
	wait("Second page", "")
	command(browser.Command{Type: "navigate", URL: "http://example.com/blocked"})
	wait("Blocked fixture", "SITE_BLOCKED")
	command(browser.Command{Type: "navigate", URL: "http://example.com/missing"})
	wait("Missing fixture", "HTTP_ERROR")
	err = h.Control(ctx, browser.Command{Type: "navigate", URL: "http://example.com/slow"})
	var failure *browser.NavigationError
	if !errors.As(err, &failure) || failure.Code != "NAVIGATION_TIMEOUT" {
		t.Fatal("timeout not classified", err)
	}
	command(browser.Command{Type: "navigate", URL: "http://example.com/second"})
	wait("Second page", "")
	start := time.Now()
	command(browser.Command{Type: "navigate", URL: "http://example.com/slow-resource"})
	wait("Document ready", "")
	if time.Since(start) > 2*time.Second {
		t.Fatal("address navigation waited for a stalled image")
	}
	if err := h.Close(); err != nil {
		t.Fatal(err)
	}
	select {
	case <-h.Done():
	case <-time.After(5 * time.Second):
		t.Fatal("worker cleanup hung")
	}
	if _, err := os.Stat(h.(*localHandle).dir); !os.IsNotExist(err) {
		t.Fatal("IPC directory not removed", err)
	}
	t.Log("real isolated Chromium frames, click, typing, scroll, navigation, history, reload, failed-site recovery and cleanup passed")
}

func TestNavigationErrorCategories(t *testing.T) {
	for _, tc := range []struct {
		err  error
		code string
	}{{context.DeadlineExceeded, "NAVIGATION_TIMEOUT"}, {errors.New("net::ERR_NAME_NOT_RESOLVED"), "DNS_FAILED"}, {errors.New("net::ERR_TUNNEL_CONNECTION_FAILED"), "PROXY_ERROR"}, {errors.New("net::ERR_CONNECTION_RESET"), "NETWORK_ERROR"}, {errors.New("connection refused"), "SITE_UNAVAILABLE"}} {
		t.Run(tc.code, func(t *testing.T) {
			if got := navigationFailure(tc.err); got.Code != tc.code {
				t.Fatal(got)
			}
		})
	}
	// Unknown error details are not returned to the controller.
	if failure := navigationFailure(errors.New("secret=" + strconv.Itoa(123456))); failure.Message == "secret=123456" {
		t.Fatal("raw internal error exposed")
	}
}
