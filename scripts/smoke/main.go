// An opt-in end-to-end check using a real local frontend browser and worker.
package main

import (
	"context"
	"fmt"
	"os"
	"time"

	"github.com/chromedp/chromedp"
)

func main() {
	base := "http://127.0.0.1:8080"
	if len(os.Args) > 1 {
		base = os.Args[1]
	}
	options := append([]chromedp.ExecAllocatorOption{}, chromedp.DefaultExecAllocatorOptions[:]...)
	if path := os.Getenv("BROWSER_PATH"); path != "" {
		options = append(options, chromedp.ExecPath(path))
	}
	allocator, stop := chromedp.NewExecAllocator(context.Background(), options...)
	defer stop()
	ctx, cancel := chromedp.NewContext(allocator)
	defer cancel()
	ctx, deadline := context.WithTimeout(ctx, 2*time.Minute)
	defer deadline()
	var png []byte
	steps := chromedp.Tasks{
		chromedp.EmulateViewport(1440, 1000),
		chromedp.Navigate(base),
		chromedp.WaitEnabled("#open-button", chromedp.ByQuery),
		chromedp.SendKeys("#url", "https://example.com", chromedp.ByQuery),
		chromedp.Click("#open-button", chromedp.ByQuery),
		chromedp.Poll(`document.querySelector('#browser-title').textContent === 'Example Domain'`, nil, chromedp.WithPollingTimeout(60*time.Second)),
		chromedp.Poll(`document.querySelector('#browser-status').textContent.startsWith('Connected')`, nil),
		chromedp.ActionFunc(func(context.Context) error {
			fmt.Println("PASS real Chromium session and live image stream")
			return nil
		}),
		chromedp.SetValue("#browser-url", "https://example.org", chromedp.ByQuery),
		chromedp.Click(`#navigation-form button[type="submit"]`, chromedp.ByQuery),
		chromedp.Poll(`document.querySelector('#browser-url').value === 'https://example.org/'`, nil, chromedp.WithPollingTimeout(40*time.Second)),
		chromedp.Click("#browser-back", chromedp.ByQuery),
		chromedp.Poll(`document.querySelector('#browser-url').value === 'https://example.com/'`, nil),
		chromedp.Click("#browser-forward", chromedp.ByQuery),
		chromedp.Poll(`document.querySelector('#browser-url').value === 'https://example.org/'`, nil),
		chromedp.Click("#browser-reload", chromedp.ByQuery),
		chromedp.Poll(`document.querySelector('#browser-status').textContent.startsWith('Connected')`, nil),
		chromedp.ActionFunc(func(context.Context) error { fmt.Println("PASS navigation, back, forward and reload"); return nil }),
		chromedp.SetValue("#browser-url", "http://127.0.0.1", chromedp.ByQuery),
		chromedp.Click(`#navigation-form button[type="submit"]`, chromedp.ByQuery),
		chromedp.Poll(`document.querySelector('#browser-status').textContent.includes('blocked')`, nil),
		chromedp.ActionFunc(func(context.Context) error { fmt.Println("PASS blocked internal navigation"); return nil }),
		chromedp.Reload(),
		chromedp.Poll(`document.querySelector('#browser-title').textContent === 'Example Domain'`, nil, chromedp.WithPollingTimeout(15*time.Second)),
		chromedp.ActionFunc(func(context.Context) error { fmt.Println("PASS reconnect after frontend reload"); return nil }),
		chromedp.CaptureScreenshot(&png),
		chromedp.ActionFunc(func(context.Context) error { return os.WriteFile("/tmp/global-browser-smoke.png", png, 0600) }),
		chromedp.Click("#end-session", chromedp.ByQuery),
		chromedp.Poll(`document.querySelector('#status-badge').textContent === 'Closed'`, nil),
		chromedp.ActionFunc(func(context.Context) error { fmt.Println("PASS explicit session cleanup"); return nil }),
	}
	if err := chromedp.Run(ctx, steps); err != nil {
		fmt.Fprintln(os.Stderr, "smoke test failed:", err)
		os.Exit(1)
	}
}
