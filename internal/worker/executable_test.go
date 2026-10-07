package worker

import (
	"os"
	"path/filepath"
	"testing"
)

func TestNativeBrowserAndGoogleLauncher(t *testing.T) {
	dir := t.TempDir()
	native := filepath.Join(dir, "chrome")
	if err := os.WriteFile(native, []byte("\x7fELFtest fixture"), 0700); err != nil {
		t.Fatal(err)
	}
	launcher := filepath.Join(dir, "google-chrome")
	if err := os.WriteFile(launcher, []byte("#!/bin/sh\nexec ./chrome\n"), 0700); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{native, launcher} {
		got, err := nativeExecutable(path)
		if err != nil || got != native {
			t.Fatalf("%s: native executable not selected: %s, %v", path, got, err)
		}
	}
	if err := os.Chmod(native, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := nativeExecutable(launcher); err == nil {
		t.Fatal("launcher accepted without an executable native browser")
	}
}

func TestUnsupportedBrowserPaths(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"snap", "custom-wrapper"} {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte("#!/bin/sh\nexit 0\n"), 0700); err != nil {
			t.Fatal(err)
		}
		if _, err := nativeExecutable(path); err == nil {
			t.Fatal("non-native launcher accepted", name)
		}
	}
	path := filepath.Join(dir, "chrome")
	if err := os.WriteFile(path, []byte("\x7fELFtest fixture"), 0700); err != nil {
		t.Fatal(err)
	}
	if _, err := ResolveChromium(path); err == nil {
		t.Fatal("browser outside /usr or /opt accepted")
	}
	if _, err := ResolveChromium(filepath.Join(dir, "missing")); err == nil {
		t.Fatal("missing configured browser silently replaced")
	}
}
