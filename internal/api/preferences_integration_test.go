package api

import (
	"context"
	"fmt"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/chromedp/cdproto/runtime"
	"github.com/chromedp/chromedp"
	"global-browser/internal/browser"
	"global-browser/internal/regions"
	"global-browser/internal/security"
	"global-browser/internal/sessions"
)

func TestRealSettingsPreferencesAndLaunchpad(t *testing.T) {
	if os.Getenv("GLOBAL_BROWSER_INTEGRATION") != "1" {
		t.Skip("opt-in real Chromium settings UI test")
	}
	store, owner, password := accountStore(t)
	registry, err := regions.Load("../../configs/regions.json")
	if err != nil {
		t.Fatal(err)
	}
	service := sessions.New(registry, security.NewValidator(testResolver{}, time.Second), browser.Mock{}, sessions.Options{Timeout: time.Minute, DisconnectTimeout: time.Minute, MaxSessions: 4})
	defer service.Close()
	server := httptest.NewServer(New(registry, service, "US", Options{Accounts: store, RateLimitPerMinute: 600, RateLimitBurst: 100}))
	defer server.Close()
	opts := append([]chromedp.ExecAllocatorOption{}, chromedp.DefaultExecAllocatorOptions[:]...)
	opts = append(opts, chromedp.ExecPath(os.Getenv("BROWSER_PATH")))
	allocator, stop := chromedp.NewExecAllocator(context.Background(), opts...)
	defer stop()
	root, closeBrowser := chromedp.NewContext(allocator)
	defer closeBrowser()
	ctx, cancel := context.WithTimeout(root, 90*time.Second)
	defer cancel()
	var exceptions atomic.Int32
	chromedp.ListenTarget(ctx, func(event any) {
		if _, ok := event.(*runtime.EventExceptionThrown); ok {
			exceptions.Add(1)
		}
	})
	poll := func(expression string) chromedp.Action {
		return chromedp.ActionFunc(func(ctx context.Context) error {
			deadline := time.Now().Add(15 * time.Second)
			for {
				err := chromedp.Poll(expression, nil, chromedp.WithPollingTimeout(15*time.Second)).Do(ctx)
				if err == nil {
					return nil
				}
				if time.Now().After(deadline) || ctx.Err() != nil || !strings.Contains(err.Error(), "Execution context was destroyed") && !strings.Contains(err.Error(), "Cannot find context") {
					return fmt.Errorf("%s: %w", expression, err)
				}
			}
		})
	}
	stage := func(label string) chromedp.Action {
		return chromedp.ActionFunc(func(context.Context) error { t.Log(label); return nil })
	}
	screenshot := func(name string) chromedp.Action {
		return chromedp.ActionFunc(func(ctx context.Context) error {
			dir := os.Getenv("GLOBAL_BROWSER_ARTIFACT_DIR")
			if dir == "" {
				return nil
			}
			if err := os.MkdirAll(dir, 0700); err != nil {
				return err
			}
			var image []byte
			if err := chromedp.FullScreenshot(&image, 90).Do(ctx); err != nil {
				return err
			}
			return os.WriteFile(filepath.Join(dir, name), image, 0600)
		})
	}
	err = chromedp.Run(ctx,
		chromedp.EmulateViewport(1440, 1000), chromedp.Navigate(server.URL+"/login"),
		chromedp.WaitVisible("#login-form", chromedp.ByQuery),
		chromedp.SetValue("#login-email", owner.Email, chromedp.ByQuery),
		chromedp.SetValue("#login-password", password, chromedp.ByQuery),
		chromedp.Click("#login-button", chromedp.ByQuery), chromedp.WaitVisible("#session-form", chromedp.ByQuery), stage("logged in"),
		chromedp.Navigate(server.URL+"/settings"), poll(`document.querySelector('#settings-fields') && !document.querySelector('#settings-fields').disabled`), stage("settings loaded"),
		chromedp.SetValue("#setting-theme", "dark", chromedp.ByQuery),
		chromedp.SetValue("#setting-currency", "USD", chromedp.ByQuery),
		chromedp.SetValue("#setting-region", "GB", chromedp.ByQuery),
		chromedp.Click("#setting-motion", chromedp.ByQuery), chromedp.Click("#setting-compact", chromedp.ByQuery),
		chromedp.Click("#add-destination", chromedp.ByQuery),
		chromedp.SetValue("#destination-0-name", "Documentation", chromedp.ByQuery),
		chromedp.SetValue("#destination-0-url", "https://example.com/docs", chromedp.ByQuery),
		chromedp.SetValue("#destination-0-region", "US", chromedp.ByQuery),
		chromedp.Click("#save-settings", chromedp.ByQuery), stage("submitted settings"),
		poll(`document.querySelector('#settings-status').textContent === 'Your settings are saved.'`),
		poll(`document.documentElement.dataset.theme === 'dark' && document.documentElement.dataset.motion === 'reduced' && document.documentElement.dataset.density === 'compact'`),
		screenshot("settings-desktop.png"),
		chromedp.Reload(), poll(`document.querySelector('#settings-fields') && !document.querySelector('#settings-fields').disabled`),
		poll(`document.querySelector('#setting-theme').value === 'dark' && document.querySelector('#destination-0-name').value === 'Documentation'`),
		chromedp.Navigate(server.URL+"/browser"), chromedp.WaitEnabled("#open-button", chromedp.ByQuery),
		poll(`document.querySelector('#region').value === 'GB' && document.querySelector('#launchpad').textContent.includes('Documentation')`),
		chromedp.Click("#launchpad-destinations button", chromedp.ByQuery),
		poll(`document.querySelector('#url').value === 'https://example.com/docs' && document.querySelector('#region').value === 'US'`),
		chromedp.Navigate(server.URL+"/pricing"),
		poll(`document.querySelector('#currency-usd')?.getAttribute('aria-pressed') === 'true'`),
		chromedp.Navigate(server.URL+"/settings"), poll(`document.querySelector('#settings-fields') && !document.querySelector('#settings-fields').disabled`),
		chromedp.EmulateViewport(390, 844),
		poll(`document.documentElement.scrollWidth <= window.innerWidth`), screenshot("settings-mobile.png"),
		chromedp.Click(".destination-row .text-button", chromedp.ByQuery),
		chromedp.Click("#save-settings", chromedp.ByQuery),
		poll(`document.querySelector('#settings-status').textContent === 'Your settings are saved.'`),
		chromedp.Navigate(server.URL+"/browser"),
		poll(`document.querySelector('#launchpad') && !document.querySelector('#launchpad').hidden && document.querySelector('#launchpad').textContent.includes('Save the websites')`),
	)
	if err != nil {
		diagnostic, stop := context.WithTimeout(root, 5*time.Second)
		defer stop()
		var state string
		_ = chromedp.Run(diagnostic, chromedp.Evaluate(`location.pathname + ' | ' + (document.querySelector('#settings-status')?.textContent || document.querySelector('#login-status')?.textContent || '')`, &state), screenshot("settings-failure.png"))
		t.Log("UI diagnostic:", state)
		t.Fatal(err)
	}
	if exceptions.Load() != 0 {
		t.Fatal("settings UI raised JavaScript errors")
	}
	if len(service.AdminSessions()) != 0 {
		t.Fatal("preparing a saved destination unexpectedly started a browser session")
	}
	preferences, err := store.Preferences(owner.ID)
	if err != nil || preferences.Theme != "dark" || preferences.Currency != "USD" || len(preferences.Destinations) != 0 {
		t.Fatal("UI did not persist preference and destination edits", err)
	}
}
