package worker

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode/utf8"

	"global-browser/internal/browser"

	"github.com/chromedp/cdproto/cdp"
	"github.com/chromedp/cdproto/emulation"
	"github.com/chromedp/cdproto/fetch"
	"github.com/chromedp/cdproto/input"
	"github.com/chromedp/cdproto/inspector"
	"github.com/chromedp/cdproto/network"
	"github.com/chromedp/cdproto/page"
	"github.com/chromedp/cdproto/runtime"
	"github.com/chromedp/cdproto/target"
	"github.com/chromedp/chromedp"
)

// Run is called only by the re-executed server inside bubblewrap. No TCP control
// endpoint leaves that network namespace; the parent uses control.sock.
func Run(chrome string, navigationTimeout time.Duration) error {
	return run(chrome, navigationTimeout)
}

func run(chrome string, navigationTimeout time.Duration, extraOptions ...chromedp.ExecAllocatorOption) error {
	life, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	bridge, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return err
	}
	defer bridge.Close()
	go serveBridge(life, bridge)
	options := []chromedp.ExecAllocatorOption{
		chromedp.ExecPath(chrome), chromedp.Headless, chromedp.NoFirstRun, chromedp.NoDefaultBrowserCheck,
		chromedp.UserDataDir("/tmp/profile"),
		chromedp.Flag("no-sandbox", false), chromedp.Flag("disable-dev-shm-usage", true),
		chromedp.Flag("disable-background-networking", true), chromedp.Flag("disable-extensions", true),
		chromedp.Flag("disable-sync", true), chromedp.Flag("disable-quic", true),
		chromedp.Flag("force-webrtc-ip-handling-policy", "disable_non_proxied_udp"),
		chromedp.Flag("host-resolver-rules", "MAP * ~NOTFOUND, EXCLUDE 127.0.0.1"),
		chromedp.Flag("proxy-bypass-list", "<-loopback>"),
		chromedp.ProxyServer("http://" + bridge.Addr().String()),
	}
	allocator, cancelAllocator := chromedp.NewExecAllocator(life, append(options, extraOptions...)...)
	defer cancelAllocator()
	root, cancelRoot := chromedp.NewContext(allocator)
	defer cancelRoot()
	if err := chromedp.Run(root); err != nil {
		return err
	}
	// This process and its temporary default context belong to exactly one
	// session; no profile or context is ever reused across sessions.
	ctx := root
	if err := chromedp.Run(ctx, emulation.SetDeviceMetricsOverride(browser.Width, browser.Height, 1, false), network.Enable(), page.Enable(), fetch.Enable()); err != nil {
		return err
	}
	var mainFrame cdp.FrameID
	if err := chromedp.Run(ctx, chromedp.ActionFunc(func(ctx context.Context) error {
		tree, err := page.GetFrameTree().Do(ctx)
		if err == nil {
			mainFrame = tree.Frame.ID
		}
		return err
	})); err != nil {
		return err
	}
	controller := &chromium{onCrash: stop, ctx: ctx, timeout: navigationTimeout, mainFrame: mainFrame, state: browser.State{URL: "about:blank"}}
	chromedp.ListenTarget(ctx, controller.event)
	pages := newTabs(ctx, controller)
	if err := denyDownloads(ctx); err != nil {
		return err
	}
	chromedp.ListenBrowser(ctx, func(event any) {
		if created, ok := event.(*target.EventTargetCreated); ok && created.TargetInfo.Type == "page" {
			go pages.open(created.TargetInfo)
		}
		if attached, ok := event.(*target.EventAttachedToTarget); ok && attached.WaitingForDebugger && attached.TargetInfo.Type == "page" {
			go pages.open(attached.TargetInfo)
		}
		if destroyed, ok := event.(*target.EventTargetDestroyed); ok {
			pages.remove(destroyed.TargetID)
		}
	})
	listener, err := net.Listen("unix", "/run/worker/control.sock")
	if err != nil {
		return err
	}
	defer listener.Close()
	mux := http.NewServeMux()
	mux.HandleFunc("GET /ready", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(200) })
	mux.HandleFunc("GET /frame", pages.frame)
	mux.HandleFunc("POST /control", pages.control)
	mux.HandleFunc("POST /verify", controller.verify)
	mux.HandleFunc("GET /extract", controller.extract)
	server := &http.Server{Handler: mux, ReadHeaderTimeout: 3 * time.Second, MaxHeaderBytes: 4096}
	go server.Serve(listener)
	defer server.Close()
	select {
	case <-life.Done():
	case <-ctx.Done():
	case <-chromedp.FromContext(ctx).Browser.LostConnection:
	}
	return nil
}

func serveBridge(ctx context.Context, listener net.Listener) {
	for {
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		go func() {
			defer conn.Close()
			upstream, err := (&net.Dialer{}).DialContext(ctx, "unix", "/run/worker/egress.sock")
			if err != nil {
				return
			}
			defer upstream.Close()
			done := make(chan struct{})
			go func() { _, _ = io.Copy(upstream, conn); _ = upstream.Close(); close(done) }()
			_, _ = io.Copy(conn, upstream)
			_ = conn.Close()
			<-done
		}()
	}
}

type chromium struct {
	tabs        *tabs
	closeTab    context.CancelFunc
	onCrash     func()
	ctx         context.Context
	timeout     time.Duration
	mu          sync.Mutex
	commandMu   sync.Mutex
	state       browser.State
	mainFrame   cdp.FrameID
	mainRequest network.RequestID
	buttons     int64
}

func (c *chromium) event(event any) {
	c.mu.Lock()
	defer c.mu.Unlock()
	switch event := event.(type) {
	case *runtime.EventExceptionThrown:
		c.diagnostic("FORM_ERROR", "JavaScript", 0)
	case *network.EventWebSocketFrameError:
		category := "NETWORK_ERROR"
		if strings.Contains(event.ErrorMessage, "ERR_PROXY") || strings.Contains(event.ErrorMessage, "ERR_TUNNEL") {
			category = "PROXY_ERROR"
		}
		c.diagnostic(category, "WebSocket", 0)
	case *inspector.EventTargetCrashed:
		c.onCrash()
	case *page.EventNavigatedWithinDocument:
		if event.FrameID == c.mainFrame {
			c.state.URL = event.URL
		}
	case *fetch.EventRequestPaused:
		// No filesystem, browser-internal or extension resources are exposed.
		allowed := strings.HasPrefix(event.Request.URL, "https://") || strings.HasPrefix(event.Request.URL, "http://")
		if event.ResourceType != network.ResourceTypeDocument && (strings.HasPrefix(event.Request.URL, "ws://") || strings.HasPrefix(event.Request.URL, "wss://")) {
			allowed = true
		}
		if event.ResourceType != network.ResourceTypeDocument && (strings.HasPrefix(event.Request.URL, "data:") || strings.HasPrefix(event.Request.URL, "blob:")) {
			allowed = true
		}
		go func() {
			_ = chromedp.Run(c.ctx, chromedp.ActionFunc(func(ctx context.Context) error {
				if allowed {
					return fetch.ContinueRequest(event.RequestID).Do(ctx)
				}
				return fetch.FailRequest(event.RequestID, network.ErrorReasonBlockedByClient).Do(ctx)
			}))
		}()
	case *page.EventFrameNavigated:
		if event.Frame.ParentID == "" {
			c.mainFrame = event.Frame.ID
			c.state.URL = event.Frame.URL
		}
	case *page.EventFrameStartedLoading:
		if event.FrameID == c.mainFrame {
			c.state.Loading = true
			c.state.Error = ""
			c.state.ErrorCode = ""
			c.state.Notice = ""
		}
	case *page.EventFrameStoppedLoading:
		if event.FrameID == c.mainFrame {
			c.state.Loading = false
		}
	case *network.EventLoadingFailed:
		category := "NETWORK_ERROR"
		if strings.Contains(event.ErrorText, "ERR_PROXY") || strings.Contains(event.ErrorText, "ERR_TUNNEL") {
			category = "PROXY_ERROR"
		}
		if event.CorsErrorStatus != nil || event.BlockedReason != "" {
			category = "BROWSER_ERROR"
		}
		if !event.Canceled {
			c.diagnostic(category, string(event.Type), 0)
		}
		if event.Type == network.ResourceTypeDocument && event.RequestID == c.mainRequest && !event.Canceled {
			failure := navigationFailure(errors.New(event.ErrorText))
			c.state.Error = failure.Message
			c.state.ErrorCode = failure.Code
			c.state.Loading = false
		}
	case *network.EventRequestWillBeSent:
		if event.Type == network.ResourceTypeDocument && event.FrameID == c.mainFrame {
			c.mainRequest = event.RequestID
		}
	case *network.EventResponseReceived:
		if event.Response.Status >= 400 {
			category := "SITE_HTTP_ERROR"
			if event.Response.Status == 401 || event.Response.Status == 403 || event.Response.Status == 429 {
				category = "SITE_REJECTED_CONNECTION"
			}
			c.diagnostic(category, string(event.Type), int(event.Response.Status))
		}
		if event.Type == network.ResourceTypeDocument && event.FrameID == c.mainFrame && event.Response.Status >= 400 {
			c.state.ErrorCode = "HTTP_ERROR"
			c.state.Error = "The website returned an HTTP error. Try another URL in this browser."
			if event.Response.Status == 401 || event.Response.Status == 403 || event.Response.Status == 429 {
				c.state.ErrorCode = "SITE_BLOCKED"
				c.state.Error = "The website rejected this request. Try another URL in this browser."
			}
			if event.Response.Status >= 500 {
				c.state.ErrorCode = "SITE_UNAVAILABLE"
				c.state.Error = "The website is temporarily unavailable. Try another URL."
			}
		}
	case *page.EventJavascriptDialogOpening:
		go chromedp.Run(c.ctx, page.HandleJavaScriptDialog(false))
	}
}
func (c *chromium) frame(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(c.ctx, 5*time.Second)
	defer cancel()
	stop := context.AfterFunc(r.Context(), cancel)
	defer stop()
	var image []byte
	var title string
	err := chromedp.Run(ctx, chromedp.ActionFunc(func(ctx context.Context) error {
		var err error
		image, err = page.CaptureScreenshot().WithFormat(page.CaptureScreenshotFormatJpeg).WithQuality(70).Do(ctx)
		return err
	}), chromedp.Title(&title))
	if err != nil {
		http.Error(w, "frame unavailable", 503)
		return
	}
	c.mu.Lock()
	state := c.state
	state.Diagnostics = append([]browser.Diagnostic(nil), state.Diagnostics...)
	c.mu.Unlock()
	state.Title = title
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(browser.Frame{Image: image, State: state})
}

// extract returns only bounded visible text for AI summarization. It never
// returns HTML, attributes, cookies, headers or script contents.
func (c *chromium) extract(w http.ResponseWriter, r *http.Request) {
	c.commandMu.Lock()
	defer c.commandMu.Unlock()
	ctx, cancel := context.WithTimeout(c.ctx, 5*time.Second)
	defer cancel()
	stop := context.AfterFunc(r.Context(), cancel)
	defer stop()
	var result struct {
		URL   string `json:"url"`
		Title string `json:"title"`
		Text  string `json:"text"`
	}
	// innerText is rendered text only; slice bounds the worker-side payload.
	if err := chromedp.Run(ctx, chromedp.Evaluate(`({url:location.href,title:document.title,text:(document.body?.innerText||'').slice(0,49152)})`, &result)); err != nil {
		http.Error(w, "page text unavailable", 503)
		return
	}
	if len(result.Text) > 49152 {
		result.Text = result.Text[:49152]
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(browser.Extracted{URL: result.URL, Title: result.Title, Text: result.Text})
}
func (c *chromium) control(w http.ResponseWriter, r *http.Request) {
	var command browser.Command
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&command); err != nil || command.Validate() != nil {
		http.Error(w, "invalid command", 400)
		return
	}
	c.commandMu.Lock()
	defer c.commandMu.Unlock()
	ctx, cancel := context.WithTimeout(c.ctx, c.timeout)
	defer cancel()
	stop := context.AfterFunc(r.Context(), cancel)
	defer stop()
	if err := c.execute(ctx, command); err != nil {
		// A navigation timeout must not destroy the browser context.
		if errors.Is(err, context.DeadlineExceeded) {
			stopCtx, stopLoading := context.WithTimeout(c.ctx, 2*time.Second)
			_ = chromedp.Run(stopCtx, page.StopLoading())
			stopLoading()
		}
		failure := navigationFailure(err)
		c.mu.Lock()
		c.state.Loading = false
		c.state.Error = failure.Message
		c.state.ErrorCode = failure.Code
		c.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnprocessableEntity)
		_ = json.NewEncoder(w).Encode(failure)
		return
	}
	w.WriteHeader(200)
}
func (c *chromium) execute(ctx context.Context, command browser.Command) error {
	switch command.Type {
	case "tab_next", "tab_close":
		return c.tabs.change(command.Type)
	case "navigate":
		if !strings.HasPrefix(command.URL, "http://") && !strings.HasPrefix(command.URL, "https://") {
			return browser.ErrCommand
		}
		c.mu.Lock()
		c.state.Loading = true
		c.state.Error = ""
		c.state.ErrorCode = ""
		c.state.Notice = ""
		c.mu.Unlock()
		return navigateDocument(ctx, command.URL)
	case "reload":
		return chromedp.Run(ctx, chromedp.Reload())
	case "back", "forward":
		return chromedp.Run(ctx, chromedp.ActionFunc(func(ctx context.Context) error {
			index, entries, err := page.GetNavigationHistory().Do(ctx)
			if err != nil {
				return err
			}
			if command.Type == "back" {
				index--
			} else {
				index++
			}
			if index < 0 || index >= int64(len(entries)) {
				return nil
			}
			return page.NavigateToHistoryEntry(entries[index].ID).Do(ctx)
		}))
	case "text":
		return chromedp.Run(ctx, input.InsertText(command.Text))
	case "keydown", "keyup":
		kind := input.KeyDown
		if command.Type == "keyup" {
			kind = input.KeyUp
		}
		event := input.DispatchKeyEvent(kind).WithKey(command.Key).WithCode(command.Code).WithModifiers(input.Modifier(command.Modifiers)).WithWindowsVirtualKeyCode(keyCode(command.Key))
		if command.Type == "keydown" && utf8.RuneCountInString(command.Key) == 1 && command.Modifiers&7 == 0 {
			event = event.WithText(command.Key)
		}
		return chromedp.Run(ctx, event)
	default:
		kind := input.MouseMoved
		button := input.None
		if command.Button != "" {
			button = input.MouseButton(command.Button)
		}
		mask := int64(1)
		if button == input.Right {
			mask = 2
		}
		if button == input.Middle {
			mask = 4
		}
		if command.Type == "mousedown" {
			kind = input.MousePressed
			c.buttons |= mask
		}
		if command.Type == "mouseup" {
			kind = input.MouseReleased
			c.buttons &^= mask
		}
		if command.Type == "scroll" {
			kind = input.MouseWheel
		}
		event := input.DispatchMouseEvent(kind, command.X, command.Y).WithButton(button).WithButtons(c.buttons).WithModifiers(input.Modifier(command.Modifiers))
		if kind == input.MousePressed || kind == input.MouseReleased {
			event = event.WithClickCount(1)
		}
		if kind == input.MouseWheel {
			event = event.WithDeltaX(command.DeltaX).WithDeltaY(command.DeltaY)
		}
		return chromedp.Run(ctx, event)
	}
}

// Caller holds c.mu. Repeated errors are collapsed and only the latest 20
// distinct safe summaries remain inside this session; nothing is logged.
func (c *chromium) diagnostic(category, resource string, status int) {
	d := browser.Diagnostic{Category: category, Resource: resource, Status: status}
	for _, existing := range c.state.Diagnostics {
		if existing == d {
			return
		}
	}
	c.state.Diagnostics = append(c.state.Diagnostics, d)
	if len(c.state.Diagnostics) > 20 {
		c.state.Diagnostics = c.state.Diagnostics[len(c.state.Diagnostics)-20:]
	}
}

// A usable document is ready at DOMContentLoaded. Waiting for every image,
// advertisement or third-party resource can hold the address command open even
// after the page is visible. Match the new loader so old page events cannot
// complete this navigation, and keep its deadline separate from browser life.
func navigateDocument(ctx context.Context, url string) error {
	listening, stop := context.WithCancel(ctx)
	defer stop()
	events := make(chan *page.EventLifecycleEvent, 16)
	chromedp.ListenTarget(listening, func(event any) {
		if event, ok := event.(*page.EventLifecycleEvent); ok && (event.Name == "DOMContentLoaded" || event.Name == "load") {
			select {
			case events <- event:
			default:
			}
		}
	})
	var frame cdp.FrameID
	var loader cdp.LoaderID
	err := chromedp.Run(ctx, chromedp.ActionFunc(func(ctx context.Context) error {
		var text string
		var err error
		frame, loader, text, _, err = page.Navigate(url).Do(ctx)
		if err == nil && text != "" {
			err = fmt.Errorf("page load error %s", text)
		}
		return err
	}))
	if err != nil || loader == "" {
		return err
	}
	for {
		select {
		case event := <-events:
			if event.FrameID == frame && event.LoaderID == loader {
				return nil
			}
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}

func navigationFailure(err error) *browser.NavigationError {
	failure := &browser.NavigationError{Code: "SITE_UNAVAILABLE", Message: "The website could not load. Try another URL in this browser."}
	text := err.Error()
	switch {
	case errors.Is(err, context.DeadlineExceeded), strings.Contains(text, "ERR_TIMED_OUT"):
		failure.Code, failure.Message = "NAVIGATION_TIMEOUT", "The website took too long to load. Try another URL in this browser."
	case strings.Contains(text, "ERR_NAME_NOT_RESOLVED"), strings.Contains(text, "ERR_DNS"):
		failure.Code, failure.Message = "DNS_FAILED", "The website hostname could not be resolved. Check the address or try another URL."
	case strings.Contains(text, "ERR_PROXY"), strings.Contains(text, "ERR_TUNNEL_CONNECTION_FAILED"):
		failure.Code, failure.Message = "PROXY_ERROR", "The proxy connection could not be established. A verified country does not guarantee that every website accepts the route."
	case strings.Contains(text, "ERR_BLOCKED"):
		failure.Code, failure.Message = "SITE_BLOCKED", "The destination rejected the connection. Try another URL; this does not change the routing verification."
	case strings.Contains(text, "ERR_CONNECTION"), strings.Contains(text, "ERR_SSL"):
		failure.Code, failure.Message = "NETWORK_ERROR", "The website connection failed. Try another URL in this browser."
	}
	return failure
}
func keyCode(key string) int64 {
	codes := map[string]int64{"Backspace": 8, "Tab": 9, "Enter": 13, "Shift": 16, "Control": 17, "Alt": 18, "Escape": 27, " ": 32, "PageUp": 33, "PageDown": 34, "End": 35, "Home": 36, "ArrowLeft": 37, "ArrowUp": 38, "ArrowRight": 39, "ArrowDown": 40, "Delete": 46, "Meta": 91}
	if code, ok := codes[key]; ok {
		return code
	}
	if len(key) == 1 {
		ch := strings.ToUpper(key)[0]
		if ch >= 'A' && ch <= 'Z' || ch >= '0' && ch <= '9' {
			return int64(ch)
		}
	}
	return 0
}
