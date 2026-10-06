package api

import (
	"context"
	"fmt"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/chromedp/cdproto/runtime"
	"github.com/chromedp/chromedp"
	"global-browser/internal/accounts"
	"global-browser/internal/browser"
	"global-browser/internal/regions"
	"global-browser/internal/security"
	"global-browser/internal/sessions"
	"net/http/httptest"
)

func TestRealAccountUIAdminFormsAndMobileLayout(t *testing.T) {
	if os.Getenv("GLOBAL_BROWSER_INTEGRATION") != "1" {
		t.Skip("opt-in real Chromium account UI test")
	}
	store, owner, password := accountStore(t)
	settings, _ := store.Settings()
	settings.FreeModeEnabled = true
	settings.FreeAccessDays = 7
	if _, err := store.UpdateSettings(owner, settings); err != nil {
		t.Fatal(err)
	}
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
			until := time.Now().Add(15 * time.Second)
			for {
				err := chromedp.Poll(expression, nil, chromedp.WithPollingTimeout(15*time.Second)).Do(ctx)
				if err == nil {
					return nil
				}
				if !strings.Contains(err.Error(), "Execution context was destroyed") && !strings.Contains(err.Error(), "Cannot find context") {
					return fmt.Errorf("%s: %w", expression, err)
				}
				if time.Now().After(until) || ctx.Err() != nil {
					return err
				}
				time.Sleep(50 * time.Millisecond)
			}
		})
	}
	value := func(selector, value string) chromedp.Action {
		return chromedp.SetValue(selector, value, chromedp.ByQuery)
	}
	click := func(selector string) chromedp.Action { return chromedp.Click(selector, chromedp.ByQuery) }
	userPassword := randomPassword(t)
	email := "ui-new@example.com"
	var user accounts.User
	err = chromedp.Run(ctx,
		chromedp.EmulateViewport(1440, 1000), chromedp.Navigate(server.URL+"/signup"), chromedp.WaitVisible("#signup-form", chromedp.ByQuery),
		value("#signup-email", email), value("#signup-password", userPassword), value("#signup-confirm", userPassword), click("#signup-form button"),
		poll(`location.pathname === '/login' && document.querySelector('#login-status').textContent.includes('Account created')`),
		value("#login-email", email), value("#login-password", userPassword), click("#login-button"), poll(`location.pathname === '/browser' && !document.querySelector('#session-form').hidden`),
		chromedp.Navigate(server.URL+"/account"), poll(`document.querySelector('#account-details').textContent.includes('TRIAL_ACTIVE')`),
		chromedp.ActionFunc(func(context.Context) error {
			users, err := store.List(owner)
			if err != nil {
				return err
			}
			for _, u := range users {
				if u.Email == email {
					user = u
				}
			}
			if user.Role != accounts.UserRole {
				return fmt.Errorf("signup role incorrect")
			}
			return store.ChangeAccess(owner, user.ID, accounts.AccessChange{Kind: "FREE", Days: 1})
		}),
		chromedp.Navigate(server.URL+"/notifications"), poll(`document.querySelector('#notification-summary').textContent.startsWith('1 unread')`), click("#mark-all-read"), poll(`document.querySelector('#notification-summary').textContent.startsWith('0 unread')`),
		click("#logout-button"), poll(`location.pathname === '/login'`), value("#login-email", owner.Email), value("#login-password", password), click("#login-button"), poll(`location.pathname === '/browser'`),
		chromedp.Navigate(server.URL+"/admin"), poll(`document.querySelector('#admin-status').textContent === 'Updated.'`),
		value("#plan-name", "Weekly UI"), value("#plan-days", "7"), value("#plan-ngn", "2000.99"), value("#plan-usd", "3.50"), value("#plan-daily", "5"), value("#plan-minutes", "15"), value("#plan-concurrent", "2"), click("#plan-form button[type=submit]"),
		poll(`document.querySelector('#admin-plans').textContent.includes('₦2,000.99') && document.querySelector('#admin-plans').textContent.includes('$3.50')`),
		value("#free-days", "4"), click("#free-form button[type=submit]"), poll(`document.querySelector('#admin-status').textContent === 'Updated.' && document.querySelector('#free-days').value === '4'`),
		chromedp.ActionFunc(func(context.Context) error {
			updated, err := store.Settings()
			if err != nil || updated.FreeAccessDays != 4 {
				return fmt.Errorf("free days form did not save")
			}
			a, err := store.Account(user.ID)
			if err != nil || a.User.FreeExpiresAt.Sub(*a.User.FreeStartedAt) != 8*24*time.Hour {
				return fmt.Errorf("setting rewrote existing expiry")
			}
			return nil
		}),
		chromedp.Navigate(server.URL+"/pricing"), poll(`document.querySelector('#pricing-plans').textContent.includes('₦2,000.99')`), click("#currency-usd"), poll(`document.querySelector('#currency-usd').getAttribute('aria-pressed') === 'true'`),
		chromedp.EmulateViewport(390, 844), poll(`document.documentElement.scrollWidth <= window.innerWidth`),
		chromedp.ActionFunc(func(ctx context.Context) error {
			var png []byte
			if err := chromedp.FullScreenshot(&png, 90).Do(ctx); err != nil {
				return err
			}
			return os.WriteFile("/tmp/global-browser-pricing-mobile.png", png, 0600)
		}),
		chromedp.Navigate(server.URL+"/account"), poll(`document.querySelector('#account-details').textContent.includes('SUPER_ADMIN')`), poll(`document.documentElement.scrollWidth <= window.innerWidth`),
		chromedp.ActionFunc(func(ctx context.Context) error {
			var png []byte
			if err := chromedp.FullScreenshot(&png, 90).Do(ctx); err != nil {
				return err
			}
			return os.WriteFile("/tmp/global-browser-account-mobile.png", png, 0600)
		}),
		chromedp.Navigate(server.URL+"/admin"), poll(`document.querySelector('#admin-status').textContent === 'Updated.'`), poll(`document.documentElement.scrollWidth <= window.innerWidth`),
		chromedp.ActionFunc(func(ctx context.Context) error {
			var png []byte
			if err := chromedp.FullScreenshot(&png, 90).Do(ctx); err != nil {
				return err
			}
			return os.WriteFile("/tmp/global-browser-admin-mobile.png", png, 0600)
		}),
	)
	if err != nil {
		var diagnostic string
		_ = chromedp.Run(ctx, chromedp.Evaluate(`location.pathname+' '+(document.querySelector('#admin-status')?.textContent||document.querySelector('#page-status')?.textContent)`, &diagnostic))
		t.Fatalf("UI: %v (%s)", err, diagnostic)
	}
	if exceptions.Load() != 0 {
		t.Fatal("frontend JavaScript exceptions", exceptions.Load())
	}
	t.Log("PASS signup, login, logout, account, in-app notifications, mark all read, admin plan creation, independent currency display, free-day editing and mobile layout")
}
