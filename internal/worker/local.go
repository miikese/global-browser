// Package worker implements a local Chromium worker behind a private Unix-socket
// protocol. Chromium and its controller run inside a per-session Linux sandbox.
package worker

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"global-browser/internal/browser"
	"global-browser/internal/egress"
	"global-browser/internal/routing"
	"global-browser/internal/security"
)

var ErrLaunch = errors.New("could not start isolated Chromium; check BROWSER_PATH, bubblewrap and user namespaces")
var ErrNavigation = browser.ErrNavigation

type Local struct {
	Routing                     routing.Provider
	RequestTimeout              time.Duration
	validator                   *security.Validator
	executable, chrome, sandbox string
	navigationTimeout           time.Duration
}

func NewLocal(validator *security.Validator, chrome string, navigationTimeout time.Duration) (*Local, error) {
	if runtime.GOOS != "linux" {
		return nil, fmt.Errorf("local Chromium workers require Linux and bubblewrap")
	}
	if os.Getuid() == 0 {
		return nil, fmt.Errorf("run the server as an unprivileged user so Chromium's sandbox stays enabled")
	}
	sandbox, err := exec.LookPath("bwrap")
	if err != nil {
		return nil, launchError("BWRAP_NOT_FOUND")
	}
	chrome, err = ResolveChromium(chrome)
	if err != nil {
		return nil, launchError("BROWSER_BINARY_NOT_FOUND")
	}
	executable, err := os.Executable()
	if err != nil {
		return nil, err
	}
	return &Local{validator: validator, executable: executable, chrome: chrome, sandbox: sandbox, navigationTimeout: navigationTimeout}, nil
}

func (l *Local) Open(ctx context.Context, request browser.Request) (browser.Handle, error) {
	route := routing.Route{Dial: l.validator.DialContext, Status: routing.Status{Mode: "local", Status: "local"}}
	var err error
	if l.Routing != nil {
		route, err = l.Routing.ConfigureSession(ctx, request.Region, request.GatewayID)
		if err != nil {
			return nil, err
		}
		if route.Status.Mode != l.Routing.Mode() || (route.Status.Mode != "local" && (route.Dial == nil || !route.Status.ProxyConfigured || route.VerificationURL == "")) {
			return nil, routing.ErrVerification
		}
	}
	dir, err := os.MkdirTemp("", "global-browser-")
	if err != nil {
		return nil, launchError("RUNTIME_DIRECTORY_UNWRITABLE")
	}
	life, cancel := context.WithCancel(ctx)
	proxy, err := egress.StartWithTimeout(life, filepath.Join(dir, "egress.sock"), l.validator, route.Dial, l.RequestTimeout)
	if err != nil {
		cancel()
		os.RemoveAll(dir)
		return nil, err
	}
	args := []string{"--unshare-all", "--die-with-parent", "--new-session", "--clearenv", "--setenv", "PATH", "/usr/bin:/bin", "--setenv", "HOME", "/tmp", "--setenv", "LANG", "C.UTF-8", "--ro-bind", "/usr", "/usr", "--symlink", "usr/bin", "/bin", "--symlink", "usr/sbin", "/sbin", "--ro-bind-try", "/lib", "/lib", "--ro-bind-try", "/lib64", "/lib64", "--proc", "/proc", "--dev", "/dev", "--tmpfs", "/tmp"}
	for _, path := range []string{"/etc/ld.so.cache", "/etc/fonts", "/etc/ssl/certs", "/etc/passwd", "/etc/group"} {
		args = append(args, "--ro-bind-try", path, path)
	}
	if strings.HasPrefix(l.chrome, "/opt/") {
		path := filepath.Dir(l.chrome)
		args = append(args, "--ro-bind", path, path)
	}
	args = append(args, "--bind", dir, "/run/worker", "--ro-bind", l.executable, "/app/worker", "--chdir", "/tmp", "/app/worker", "--browser-worker", l.chrome, l.navigationTimeout.String())
	cmd := exec.CommandContext(life, l.sandbox, args...)
	// The worker gets no parent secrets. Browser output may contain visited URLs;
	// return a stable launch error rather than forwarding it into API logs.
	cmd.Env = []string{"PATH=/usr/bin:/bin"}
	output := &launchOutput{}
	cmd.Stderr = output
	h := &localHandle{routing: route.Status, dir: dir, cancel: cancel, proxy: proxy, done: make(chan struct{})}
	transport := &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "unix", filepath.Join(dir, "control.sock"))
	}}
	h.client = &http.Client{Transport: transport, Timeout: l.navigationTimeout + 5*time.Second}
	if err := cmd.Start(); err != nil {
		h.cleanup()
		return nil, classifyLaunch(err.Error(), os.Getenv("GLOBAL_BROWSER_SERVICE") == "1")
	}
	go func() { _ = cmd.Wait(); close(h.done) }()
	startup, stop := context.WithTimeout(life, 25*time.Second)
	defer stop()
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()
	for {
		err = h.call(startup, "/ready", nil, nil)
		if err == nil {
			break
		}
		select {
		case <-h.done:
			_ = h.Close()
			return nil, output.diagnosis()
		case <-startup.Done():
			_ = h.Close()
			return nil, output.diagnosis()
		case <-ticker.C:
		}
	}
	// Verify in this actual Chromium process before visiting the requested site.
	// The gateway probe alone cannot make a browser session ready.
	if route.Status.Mode != "local" {
		endpoint, err := l.validator.Validate(ctx, route.VerificationURL)
		if err != nil {
			_ = h.Close()
			return nil, routing.ErrVerification
		}
		parsed, _ := url.Parse(endpoint)
		if parsed.Path == "" {
			parsed.Path = "/"
		}
		endpoint = parsed.String()
		var observed browserObservation
		err = h.call(ctx, "/verify", browser.Command{Type: "navigate", URL: endpoint}, &observed)
		if err == nil {
			h.routing, err = verifiedBrowserStatus(ctx, l.validator, route.Status.Mode, request.Region, observed)
		}
		if err != nil {
			_ = h.Close()
			if errors.Is(err, routing.ErrVerification) {
				return nil, err
			}
			return nil, routing.ErrVerification
		}
	}
	// Empty URL is internal-only for the offline runtime self-test. API URL
	// validation still rejects empty destinations before reaching the worker.
	if request.URL != "" {
		if err := h.Control(ctx, browser.Command{Type: "navigate", URL: request.URL}); err != nil && (!errors.Is(err, ErrNavigation) || ctx.Err() != nil) {
			_ = h.Close()
			return nil, err
		}
	}
	return h, nil
}

func (l *Local) RegionAvailable(code, gateway string) bool {
	if l.Routing == nil {
		return true
	}
	if l.Routing.Mode() == "webshare" {
		gateway = code
	}
	return l.Routing.RegionAvailable(gateway)
}

func (h *localHandle) RoutingStatus() routing.Status { return h.routing }

type localHandle struct {
	routing routing.Status
	dir     string
	cancel  context.CancelFunc
	proxy   *egress.Proxy
	client  *http.Client
	done    chan struct{}
	once    sync.Once
}

func (h *localHandle) call(ctx context.Context, path string, payload any, result any) error {
	var body io.Reader
	method := http.MethodGet
	if payload != nil {
		data, err := json.Marshal(payload)
		if err != nil {
			return err
		}
		body = bytes.NewReader(data)
		method = http.MethodPost
	}
	req, err := http.NewRequestWithContext(ctx, method, "http://worker"+path, body)
	if err != nil {
		return err
	}
	response, err := h.client.Do(req)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode != 200 {
		if path == "/verify" {
			var failure struct {
				Code string `json:"code"`
			}
			if json.NewDecoder(io.LimitReader(response.Body, 8192)).Decode(&failure) == nil {
				switch failure.Code {
				case "BROWSER_VERIFICATION_NAVIGATION_FAILED", "BROWSER_VERIFICATION_READ_FAILED", "BROWSER_VERIFICATION_REDIRECTED", "BROWSER_VERIFICATION_HTTP_FAILED", "BROWSER_VERIFICATION_URL_CHANGED", "BROWSER_VERIFICATION_BODY_TOO_LARGE", "BROWSER_VERIFICATION_JSON_FAILED":
					return fmt.Errorf("%w: %s", routing.ErrVerification, failure.Code)
				}
			}
			return routing.ErrVerification
		}
		if response.StatusCode == http.StatusUnprocessableEntity {
			var failure browser.NavigationError
			if json.NewDecoder(io.LimitReader(response.Body, 8192)).Decode(&failure) == nil && failure.Code != "" {
				return &failure
			}
		}
		return ErrNavigation
	}
	if result != nil {
		return json.NewDecoder(io.LimitReader(response.Body, 8<<20)).Decode(result)
	}
	_, _ = io.Copy(io.Discard, response.Body)
	return nil
}
func (h *localHandle) Frame(ctx context.Context) (browser.Frame, error) {
	var frame browser.Frame
	err := h.call(ctx, "/frame", nil, &frame)
	return frame, err
}
func (h *localHandle) Control(ctx context.Context, command browser.Command) error {
	return h.call(ctx, "/control", command, nil)
}
func (h *localHandle) Extract(ctx context.Context) (browser.Extracted, error) {
	var page browser.Extracted
	err := h.call(ctx, "/extract", nil, &page)
	return page, err
}
func (h *localHandle) Done() <-chan struct{} { return h.done }
func (h *localHandle) cleanup() {
	h.cancel()
	h.proxy.Close()
	if h.client != nil {
		h.client.CloseIdleConnections()
	}
	_ = os.RemoveAll(h.dir)
}
func (h *localHandle) Close() error {
	h.once.Do(func() { h.cancel(); <-h.done; h.cleanup() })
	return nil
}
