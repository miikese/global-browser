package worker

import (
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

var errBrowserPath = errors.New("BROWSER_PATH must identify native Chromium/Chrome installed under /usr or /opt; Snap launchers are unsupported")

// ResolveChromium selects the native executable, rather than a desktop launcher
// which may redirect standard streams or start a separate Snap process.
// Test frontends and sandboxed workers share the same selection policy.
func ResolveChromium(configured string) (string, error) {
	candidates := []string{configured}
	if configured == "" {
		candidates = []string{"google-chrome-stable", "google-chrome", "chromium", "/opt/google/chrome/chrome", "/usr/lib/chromium/chromium"}
	}
	for _, candidate := range candidates {
		path, err := exec.LookPath(candidate)
		if err != nil {
			continue
		}
		path, err = filepath.EvalSymlinks(path)
		if err != nil || (!strings.HasPrefix(path, "/usr/") && !strings.HasPrefix(path, "/opt/")) || filepath.Base(path) == "snap" {
			continue
		}
		path, err = nativeExecutable(path)
		if err == nil && (strings.HasPrefix(path, "/usr/") || strings.HasPrefix(path, "/opt/")) {
			return path, nil
		}
	}
	return "", errBrowserPath
}

func nativeExecutable(path string) (string, error) {
	if isNativeExecutable(path) {
		return path, nil
	}
	var candidates []string
	switch filepath.Base(path) {
	case "google-chrome", "google-chrome-stable", "google-chrome-beta", "google-chrome-unstable":
		candidates = []string{filepath.Join(filepath.Dir(path), "chrome")}
	case "chromium", "chromium-browser":
		candidates = []string{"/usr/lib/chromium/chromium", "/usr/lib/chromium-browser/chromium-browser"}
	}
	for _, candidate := range candidates {
		resolved, err := filepath.EvalSymlinks(candidate)
		if err == nil && isNativeExecutable(resolved) {
			return resolved, nil
		}
	}
	return "", errBrowserPath
}

func isNativeExecutable(path string) bool {
	file, err := os.Open(path)
	if err != nil {
		return false
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0111 == 0 {
		return false
	}
	var magic [4]byte
	_, err = io.ReadFull(file, magic[:])
	return err == nil && magic == [4]byte{0x7f, 'E', 'L', 'F'}
}
