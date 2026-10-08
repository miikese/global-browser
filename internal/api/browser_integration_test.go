package api

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"sync/atomic"
	"testing"
	"time"

	"github.com/chromedp/cdproto/runtime"
	"github.com/chromedp/chromedp"
	"global-browser/internal/regions"
	"global-browser/internal/routing"
	"global-browser/internal/security"
	"global-browser/internal/sessions"
	"global-browser/internal/worker"
)

func TestMain(m *testing.M) {
	if len(os.Args) == 4 && os.Args[1] == "--browser-worker" {
		timeout, err := time.ParseDuration(os.Args[3])
		if err != nil {
			os.Exit(2)
		}
		if worker.Run(os.Args[2], timeout) != nil {
			os.Exit(1)
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}

// This dialer supplies controlled HTTP pages through the normal egress bridge.
// It is test-only; production still pins public destinations through real routes.
type uiFixtureRoute struct{ address string }

func (f uiFixtureRoute) Mode() string                { return "local" }
func (f uiFixtureRoute) RegionAvailable(string) bool { return true }
func (f uiFixtureRoute) ConfigureSession(context.Context, string, string) (routing.Route, error) {
	return routing.Route{Status: routing.Status{Mode: "local", Status: "local"}, Dial: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "tcp", f.address)
	}}, nil
}

func TestRealViewerControlsAndFailedSiteRecovery(t *testing.T) {
	if os.Getenv("GLOBAL_BROWSER_INTEGRATION") != "1" {
		t.Skip("opt-in real frontend and isolated Chromium test")
	}
	var loads atomic.Int32
	fixture := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/second" {
			fmt.Fprintf(w, "<title>Second %d</title>Second", loads.Add(1))
			return
		}
		if r.URL.Path == "/blocked" {
			w.WriteHeader(403)
			w.Write([]byte("<title>Blocked fixture</title>Blocked"))
			return
		}
		if r.URL.Path == "/missing" {
			w.WriteHeader(404)
			w.Write([]byte("<title>Missing fixture</title>Missing"))
			return
		}
		w.Write([]byte(`<html><title>Interaction fixture</title><body style="margin:0;height:3000px" onscroll="document.title='Scrolled'"><input style="position:absolute;left:0;top:0;width:300px;height:60px" oninput="document.title='Typed '+this.value"><button style="position:absolute;left:0;top:100px;width:300px;height:60px" onclick="document.title='Clicked'">Click</button></body></html>`))
	}))
	defer fixture.Close()
	v := security.NewValidator(testResolver{}, time.Second)
	local, err := worker.NewLocal(v, os.Getenv("BROWSER_PATH"), 3*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	local.Routing = uiFixtureRoute{fixture.Listener.Addr().String()}
	registry, err := regions.Load("../../configs/regions.json")
	if err != nil {
		t.Fatal(err)
	}
	service := sessions.New(registry, v, local, sessions.Options{Timeout: 2 * time.Minute, DisconnectTimeout: 10 * time.Second, MaxSessions: 4})
	defer service.Close()
	store, owner, password := accountStore(t)
	server := httptest.NewServer(New(registry, service, "US", Options{Accounts: store}))
	defer server.Close()
	path, err := worker.ResolveChromium(os.Getenv("BROWSER_PATH"))
	if err != nil {
		t.Fatal(err)
	}
	opts := append([]chromedp.ExecAllocatorOption{}, chromedp.DefaultExecAllocatorOptions[:]...)
	opts = append(opts, chromedp.ExecPath(path))
	alloc, stop := chromedp.NewExecAllocator(context.Background(), opts...)
	defer stop()
	root, closeBrowser := chromedp.NewContext(alloc)
	defer closeBrowser()
	ctx, cancel := context.WithTimeout(root, 2*time.Minute)
	defer cancel()
	var exceptions atomic.Int32
	chromedp.ListenTarget(ctx, func(event any) {
		if _, ok := event.(*runtime.EventExceptionThrown); ok {
			exceptions.Add(1)
		}
	})
	poll := func(expression string) chromedp.Action {
		return chromedp.ActionFunc(func(ctx context.Context) error {
			if err := chromedp.Poll(expression, nil, chromedp.WithPollingTimeout(15*time.Second)).Do(ctx); err != nil {
				return fmt.Errorf("%s: %w", expression, err)
			}
			return nil
		})
	}
	title := func(text string) chromedp.Action {
		return poll(fmt.Sprintf("document.querySelector('#browser-title').textContent === %q", text))
	}
	navigate := func(url string) chromedp.Tasks {
		return chromedp.Tasks{chromedp.WaitEnabled("#browser-controls", chromedp.ByQuery), chromedp.Focus("#browser-url", chromedp.ByQuery), chromedp.SetValue("#browser-url", url, chromedp.ByQuery), chromedp.Click(`#navigation-form button[type="submit"]`, chromedp.ByQuery)}
	}
	click := func(x, y int) chromedp.Action {
		return chromedp.ActionFunc(func(ctx context.Context) error {
			var point struct{ X, Y float64 }
			if err := chromedp.Evaluate(fmt.Sprintf(`(()=>{const c=document.querySelector('#browser-screen');c.scrollIntoView({block:'center'});const r=c.getBoundingClientRect();return {X:r.left+%d*r.width/1280,Y:r.top+%d*r.height/800};})()`, x, y), &point).Do(ctx); err != nil {
				return err
			}
			return chromedp.MouseClickXY(point.X, point.Y).Do(ctx)
		})
	}
	var screenshot []byte
	err = chromedp.Run(ctx,
		chromedp.EmulateViewport(1440, 1000), chromedp.Navigate(server.URL),
		chromedp.WaitVisible("#login-form", chromedp.ByQuery),
		chromedp.SetValue("#login-email", owner.Email, chromedp.ByQuery),
		chromedp.SetValue("#login-password", password, chromedp.ByQuery),
		chromedp.Click("#login-button", chromedp.ByQuery),
		chromedp.WaitVisible("#session-form", chromedp.ByQuery), chromedp.WaitEnabled("#open-button", chromedp.ByQuery),
		chromedp.Navigate(server.URL+"/admin"),
		poll(`document.querySelectorAll('#admin-users tr').length === 1 && document.querySelector('#admin-account').textContent.includes('SUPER_ADMIN')`),
		chromedp.Navigate(server.URL), chromedp.WaitVisible("#session-form", chromedp.ByQuery), chromedp.WaitEnabled("#open-button", chromedp.ByQuery),
		chromedp.ActionFunc(func(context.Context) error { t.Log("frontend loaded"); return nil }),
		chromedp.Evaluate(`window.viewerSockets=[]; const NativeSocket=window.WebSocket; window.WebSocket=class extends NativeSocket { constructor(...args){super(...args); window.viewerSockets.push(this);} };`, nil),
		chromedp.SetValue("#url", "http://example.com/", chromedp.ByQuery), chromedp.Click("#open-button", chromedp.ByQuery), chromedp.Poll(`document.querySelector('#browser-title').textContent === 'Interaction fixture'`, nil, chromedp.WithPollingTimeout(35*time.Second)),
		chromedp.ActionFunc(func(context.Context) error { t.Log("session rendered"); return nil }),
		poll(`document.querySelector('#status-message').textContent === 'Local routing mode — selected region does not change the external IP.' && document.querySelector('#detail-proxy').textContent === 'No'`),
		poll(`document.querySelector('#browser-screen').getContext('2d').getImageData(10,110,1,1).data[0] < 250`),
		poll(`(()=>{const c=document.querySelector('#browser-screen').getBoundingClientRect();const s=document.querySelector('.workspace').getBoundingClientRect();return c.width > innerWidth/2 && c.height > innerHeight/2 && s.right < c.left;})()`),
		poll(`Array.from(document.querySelector('#region').options).filter(o=>!o.disabled).map(o=>o.value).join(',') === 'US,GB,DE,ES,JP'`),
		chromedp.Click("#browser-fullscreen", chromedp.ByQuery),
		poll(`document.fullscreenElement === document.querySelector('#browser-view') && document.querySelector('#browser-fullscreen').getAttribute('aria-pressed') === 'true'`),
		click(100, 130), title("Clicked"),
		chromedp.Click("#browser-fullscreen", chromedp.ByQuery), poll(`!document.fullscreenElement`),
		click(100, 30), chromedp.KeyEvent("Hello"), title("Typed Hello"),
		chromedp.Evaluate(`document.querySelector('#browser-screen').dispatchEvent(new WheelEvent('wheel',{deltaY:600,clientX:300,clientY:300}))`, nil), title("Scrolled"),
		navigate("http://example.com/second"), title("Second 1"),
		chromedp.Click("#browser-back", chromedp.ByQuery), title("Scrolled"),
		chromedp.Click("#browser-forward", chromedp.ByQuery), title("Second 1"),
		chromedp.Click("#browser-reload", chromedp.ByQuery), title("Second 2"),
		navigate("http://example.com/blocked"), title("Blocked fixture"), poll(`document.querySelector('#browser-status').textContent.includes('SITE_BLOCKED')`),
		navigate("http://example.com/missing"), title("Missing fixture"), poll(`document.querySelector('#browser-status').textContent.includes('HTTP_ERROR')`),
		poll(`!document.querySelector('#browser-controls').disabled && document.querySelector('#status-badge').textContent !== 'Closed'`),
		navigate("http://example.com/"), title("Interaction fixture"),
		chromedp.Evaluate(`window.beforeDrop=JSON.parse(sessionStorage.getItem('global-browser-session')).id; window.viewerSockets.at(-1).close();`, nil),
		poll(`window.viewerSockets.length >= 2 && !document.querySelector('#browser-controls').disabled && JSON.parse(sessionStorage.getItem('global-browser-session')).id === window.beforeDrop`),
		click(100, 130), title("Clicked"),
		navigate("http://127.0.0.1"), poll(`document.querySelector('#browser-status').textContent.includes('blocked')`),
		chromedp.Reload(), title("Clicked"),
		poll(`!document.querySelector('#session-details').hidden && document.querySelector('#detail-id').textContent === JSON.parse(sessionStorage.getItem('global-browser-session')).id && document.querySelector('#region').value === JSON.parse(sessionStorage.getItem('global-browser-session')).region`),
		chromedp.CaptureScreenshot(&screenshot),
		chromedp.ActionFunc(func(context.Context) error {
			return os.WriteFile("/tmp/global-browser-viewer-desktop.png", screenshot, 0600)
		}),
		chromedp.EmulateViewport(390, 844),
		poll(`document.documentElement.scrollWidth <= innerWidth && (()=>{const r=document.querySelector('#browser-screen').getBoundingClientRect();return Math.abs(r.width/r.height - 1.6) < .01;})()`),
		click(100, 130), title("Clicked"), click(100, 30), chromedp.KeyEvent("Phone"), title("Typed Phone"),
		navigate("http://example.com/second"), title("Second 3"),
		chromedp.Click("#browser-back", chromedp.ByQuery), title("Typed Phone"),
		chromedp.CaptureScreenshot(&screenshot),
		chromedp.ActionFunc(func(context.Context) error {
			return os.WriteFile("/tmp/global-browser-viewer-mobile.png", screenshot, 0600)
		}),
		chromedp.Click("#browser-fullscreen", chromedp.ByQuery), poll(`document.fullscreenElement === document.querySelector('#browser-view')`),
		chromedp.Click("#end-session", chromedp.ByQuery), poll(`document.querySelector('#status-badge').textContent === 'Closed'`),
		poll(`!document.body.classList.contains('browser-active') && !document.fullscreenElement`),
		poll(`document.querySelector('#browser-view').hidden && document.querySelector('#browser-title').textContent === 'Your browser' && document.querySelector('#browser-url').value === '' && document.querySelector('#browser-controls').disabled && !sessionStorage.getItem('global-browser-session')`),
	)
	if err != nil {
		var status string
		diagnostic, stopDiagnostic := context.WithTimeout(root, 3*time.Second)
		_ = chromedp.Run(diagnostic, chromedp.Evaluate(`document.querySelector('#status-message').textContent + ' / ' + document.querySelector('#browser-status').textContent`, &status), chromedp.CaptureScreenshot(&screenshot))
		stopDiagnostic()
		_ = os.WriteFile("/tmp/global-browser-viewer-failure.png", screenshot, 0600)
		t.Fatalf("viewer: %v (%s)", err, status)
	}
	if exceptions.Load() != 0 {
		t.Fatal("frontend JavaScript exceptions", exceptions.Load())
	}
	if len(screenshot) == 0 {
		t.Fatal("frontend screenshot was empty")
	}
	if err := os.WriteFile("/tmp/global-browser-viewer-integration.png", screenshot, 0600); err != nil {
		t.Fatal(err)
	}
	service.Close()
	t.Log("PASS main UI, large browser layout, fullscreen interaction, mobile controls, rendered frames, click, typing, scroll, address, Back, Forward, Reload, failed-site recovery, SSRF, reconnect, End Session and cleanup")
}
