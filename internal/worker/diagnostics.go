package worker

import (
	"context"
	"fmt"
	"net/netip"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"

	"global-browser/internal/browser"
	"global-browser/internal/security"
)

// LaunchError exposes only an allowlisted diagnosis, never browser stderr,
// visited URLs, environment values or proxy credentials.
type LaunchError struct {
	Code    string
	Message string
}

func (e *LaunchError) Error() string { return e.Code + ": " + e.Message }
func (e *LaunchError) Unwrap() error { return ErrLaunch }

func launchError(code string) *LaunchError {
	messages := map[string]string{
		"BROWSER_BINARY_NOT_FOUND":     "Install native Chrome/Chromium or check BROWSER_PATH; the configured binary is never silently replaced.",
		"BWRAP_NOT_FOUND":              "Install bubblewrap to provide browser isolation.",
		"USER_NAMESPACE_UNAVAILABLE":   "Unprivileged user namespaces are unavailable. Ask the host operator to review the runtime policy.",
		"SANDBOX_PERMISSION_DENIED":    "The host denied browser sandbox creation. Review its scoped sandbox policy; do not disable the Chromium sandbox.",
		"SERVICE_SANDBOX_RESTRICTION":  "The service environment denied sandbox creation. Compare the user service policy with the foreground environment.",
		"RUNTIME_DIRECTORY_UNWRITABLE": "The browser runtime/temp directory is not writable by this user.",
		"BROWSER_LAUNCH_FAILED":        "Isolated Chromium could not start. Run scripts/browser-self-test.sh for a safe runtime diagnosis.",
	}
	message, ok := messages[code]
	if !ok {
		code, message = "BROWSER_LAUNCH_FAILED", messages["BROWSER_LAUNCH_FAILED"]
	}
	return &LaunchError{Code: code, Message: message}
}

func classifyLaunch(output string, service bool) *LaunchError {
	text := strings.ToLower(output)
	switch {
	case strings.Contains(text, "no space left on device"), strings.Contains(text, "read-only file system"):
		return launchError("RUNTIME_DIRECTORY_UNWRITABLE")
	case strings.Contains(text, "operation not permitted"), strings.Contains(text, "permission denied"), strings.Contains(text, "no usable sandbox"):
		if service {
			return launchError("SERVICE_SANDBOX_RESTRICTION")
		}
		return launchError("SANDBOX_PERMISSION_DENIED")
	case strings.Contains(text, "user namespaces are not enabled"), strings.Contains(text, "user namespaces are not supported"), strings.Contains(text, "namespace limit"):
		return launchError("USER_NAMESPACE_UNAVAILABLE")
	default:
		return launchError("BROWSER_LAUNCH_FAILED")
	}
}

// Subprocess output is bounded and retained privately only until diagnosis.
type launchOutput struct {
	mu   sync.Mutex
	text []byte
}

func (b *launchOutput) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if remaining := 8192 - len(b.text); remaining > 0 {
		b.text = append(b.text, p[:min(remaining, len(p))]...)
	}
	return len(p), nil
}
func (b *launchOutput) diagnosis() *LaunchError {
	b.mu.Lock()
	defer b.mu.Unlock()
	return classifyLaunch(string(b.text), os.Getenv("GLOBAL_BROWSER_SERVICE") == "1" || os.Getenv("INVOCATION_ID") != "")
}

type RuntimeCheck struct{ Name, Status, Code string }

type offlineResolver struct{}

func (offlineResolver) LookupNetIP(context.Context, string, string) ([]netip.Addr, error) {
	return nil, security.ErrBlocked
}

// SelfTest starts the same worker as production, without accounts, proxy
// credentials or external destinations, and verifies a real browser frame.
func SelfTest(ctx context.Context, configured string) []RuntimeCheck {
	checks := []RuntimeCheck{}
	add := func(name string, err error) {
		check := RuntimeCheck{Name: name, Status: "PASS"}
		if err != nil {
			check.Status = "FAIL"
			check.Code = err.Error()
		}
		checks = append(checks, check)
	}
	chrome, browserErr := ResolveChromium(configured)
	if browserErr != nil {
		browserErr = launchError("BROWSER_BINARY_NOT_FOUND")
	}
	add("Browser binary", browserErr)
	bwrap, bwrapErr := exec.LookPath("bwrap")
	if bwrapErr != nil {
		bwrapErr = launchError("BWRAP_NOT_FOUND")
	}
	add("Bubblewrap", bwrapErr)
	var namespaceErr error
	if bwrapErr != nil {
		namespaceErr = bwrapErr
	} else {
		probe, cancel := context.WithTimeout(ctx, 5*time.Second)
		cmd := exec.CommandContext(probe, bwrap, "--unshare-all", "--die-with-parent", "--ro-bind", "/usr", "/usr", "--ro-bind-try", "/lib", "/lib", "--ro-bind-try", "/lib64", "/lib64", "--", "/usr/bin/true")
		cmd.Env = []string{"PATH=/usr/bin:/bin"}
		output := &launchOutput{}
		cmd.Stderr = output
		if cmd.Run() != nil {
			namespaceErr = output.diagnosis()
		}
		cancel()
	}
	add("User namespaces", namespaceErr)
	dir, directoryErr := os.MkdirTemp("", "global-browser-self-test-")
	if directoryErr != nil {
		directoryErr = launchError("RUNTIME_DIRECTORY_UNWRITABLE")
	} else {
		defer os.RemoveAll(dir)
	}
	add("Runtime directory", directoryErr)
	if browserErr != nil || bwrapErr != nil || namespaceErr != nil || directoryErr != nil {
		checks = append(checks, RuntimeCheck{Name: "Sandbox launch", Status: "NOT TESTED", Code: "A prerequisite failed"})
		return checks
	}
	local, err := NewLocal(security.NewValidator(offlineResolver{}, time.Second), chrome, 5*time.Second)
	if err == nil {
		var handle browser.Handle
		handle, err = local.Open(ctx, browser.Request{})
		if err == nil {
			frame, frameErr := handle.Frame(ctx)
			if frameErr != nil || len(frame.Image) < 100 {
				err = launchError("BROWSER_LAUNCH_FAILED")
			}
			if closeErr := handle.Close(); err == nil && closeErr != nil {
				err = fmt.Errorf("browser cleanup failed")
			}
		}
	}
	add("Sandbox launch", err)
	return checks
}
