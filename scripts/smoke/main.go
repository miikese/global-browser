// An opt-in end-to-end check using a real local frontend browser and worker.
package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"github.com/chromedp/cdproto/runtime"
	"os"
	"os/exec"
	"sync/atomic"
	"time"

	"global-browser/internal/worker"

	"github.com/chromedp/chromedp"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "smoke test failed:", err)
		os.Exit(1)
	}
}

func run() error {
	base := "http://127.0.0.1:8080"
	if len(os.Args) > 1 {
		base = os.Args[1]
	}
	publicOnly := len(os.Args) > 2 && os.Args[2] == "--public-only"
	region := os.Getenv("REGION")
	if region != "" && region != "US" && region != "GB" && region != "DE" && region != "ES" && region != "JP" {
		return fmt.Errorf("select one of the five active MVP regions")
	}
	// Use the same private terminal prompt as the HTTP diagnostics. Credentials
	// travel through a pipe and never appear in shell arguments or logs.
	prompt := exec.Command("python3", "-c", "import sys,json; sys.path.insert(0,'scripts'); from webshare_env import prompt_credentials; print(json.dumps(prompt_credentials()))")
	prompt.Stdin, prompt.Stderr = os.Stdin, os.Stderr
	var input bytes.Buffer
	prompt.Stdout = &input
	if err := prompt.Run(); err != nil {
		return fmt.Errorf("secure login input is required")
	}
	var credentials struct{ Email, Password string }
	if json.Unmarshal(input.Bytes(), &credentials) != nil {
		return fmt.Errorf("login input unavailable")
	}
	input.Reset()
	path, err := worker.ResolveChromium(os.Getenv("BROWSER_PATH"))
	if err != nil {
		return err
	}
	options := append([]chromedp.ExecAllocatorOption{}, chromedp.DefaultExecAllocatorOptions[:]...)
	options = append(options, chromedp.ExecPath(path))
	allocator, stop := chromedp.NewExecAllocator(context.Background(), options...)
	defer stop()
	ctx, cancel := chromedp.NewContext(allocator)
	defer cancel()
	root := ctx
	ctx, deadline := context.WithTimeout(ctx, 4*time.Minute)
	defer deadline()
	defer cleanupSession(root, base)
	var exceptions atomic.Int32
	chromedp.ListenTarget(ctx, func(event any) {
		if _, ok := event.(*runtime.EventExceptionThrown); ok {
			exceptions.Add(1)
		}
	})
	fixture := `<html><title>Interaction fixture</title><body style="margin:0;height:3000px" onscroll="document.title='Scrolled'"><input style="position:absolute;left:0;top:0;width:300px;height:60px" oninput="document.title='Typed '+this.value"><button style="position:absolute;left:0;top:100px;width:300px;height:60px" onclick="document.title='Clicked'">Click</button></body></html>`
	fixtureURL := "https://httpbin.org/base64/" + base64.StdEncoding.EncodeToString([]byte(fixture))
	click := func(x, y int) chromedp.Action {
		return chromedp.ActionFunc(func(ctx context.Context) error {
			var point struct {
				X float64 `json:"x"`
				Y float64 `json:"y"`
			}
			if err := chromedp.Evaluate(fmt.Sprintf(`(()=>{const c=document.querySelector('#browser-screen');c.scrollIntoView({block:'center'});const r=c.getBoundingClientRect();return {x:r.left+%d*r.width/1280,y:r.top+%d*r.height/800};})()`, x, y), &point).Do(ctx); err != nil {
				return err
			}
			return chromedp.MouseClickXY(point.X, point.Y).Do(ctx)
		})
	}

	var png []byte
	steps := chromedp.Tasks{
		chromedp.EmulateViewport(1440, 1000),
		chromedp.Navigate(base),
		chromedp.WaitVisible("#login-form", chromedp.ByQuery),
		chromedp.SetValue("#login-email", credentials.Email, chromedp.ByQuery),
		chromedp.SetValue("#login-password", credentials.Password, chromedp.ByQuery),
		chromedp.Click("#login-button", chromedp.ByQuery),
		chromedp.ActionFunc(func(context.Context) error { credentials.Password = ""; return nil }),
		chromedp.WaitVisible("#session-form", chromedp.ByQuery),
		chromedp.WaitEnabled("#open-button", chromedp.ByQuery),
		chromedp.ActionFunc(func(ctx context.Context) error {
			if region != "" {
				return chromedp.SetValue("#region", region, chromedp.ByQuery).Do(ctx)
			}
			return nil
		}),
		chromedp.SendKeys("#url", "https://example.com", chromedp.ByQuery),
		chromedp.Click("#open-button", chromedp.ByQuery),
		chromedp.Poll(`document.querySelector('#browser-title').textContent === 'Example Domain'`, nil, chromedp.WithPollingTimeout(75*time.Second)),
		chromedp.Poll(`document.querySelector('#browser-status').textContent.startsWith('Connected')`, nil),
		chromedp.Poll(`(()=>{const c=document.querySelector('#browser-screen');const p=c.getContext('2d').getImageData(0,0,c.width,c.height).data;let visible=0;for(let i=0;i<p.length;i+=4){if(p[i]<245||p[i+1]<245||p[i+2]<245){if(++visible>100)return true;}}return false;})()`, nil, chromedp.WithPollingTimeout(15*time.Second)),
		chromedp.ActionFunc(func(ctx context.Context) error {
			var metadata struct {
				Mode, Region string
				Routing      struct {
					Status  string
					IP      string `json:"observed_ip"`
					Country string `json:"observed_region"`
				}
			}
			if err := chromedp.Evaluate(`(()=>{const s=JSON.parse(sessionStorage.getItem('global-browser-session'));return {mode:s.mode,region:s.region,routing:s.routing};})()`, &metadata).Do(ctx); err != nil {
				return err
			}
			if region != "" && metadata.Region != region {
				return fmt.Errorf("session region does not match selected region")
			}
			if metadata.Mode == "webshare" {
				if metadata.Routing.Status != "verified" || metadata.Routing.Country != metadata.Region || metadata.Routing.IP == "" {
					return fmt.Errorf("Webshare routing metadata is not verified")
				}
				fmt.Printf("PASS %s verified route; IP %s, country %s, example.com rendered\n", metadata.Region, metadata.Routing.IP, metadata.Routing.Country)
			} else {
				fmt.Printf("Routing mode: %s; this check does not verify a country route\n", metadata.Mode)
			}
			fmt.Println("PASS real Chromium session and live image stream")
			return nil
		}),
		chromedp.Focus("#browser-url", chromedp.ByQuery), chromedp.SetValue("#browser-url", "https://example.org", chromedp.ByQuery),
		chromedp.Click(`#navigation-form button[type="submit"]`, chromedp.ByQuery),
		chromedp.Poll(`document.querySelector('#browser-url').value === 'https://example.org/'`, nil, chromedp.WithPollingTimeout(65*time.Second)),
		chromedp.Click("#browser-back", chromedp.ByQuery),
		chromedp.Poll(`document.querySelector('#browser-url').value === 'https://example.com/'`, nil),
		chromedp.Click("#browser-forward", chromedp.ByQuery),
		chromedp.Poll(`document.querySelector('#browser-url').value === 'https://example.org/'`, nil),
		chromedp.Click("#browser-reload", chromedp.ByQuery),
		chromedp.Poll(`document.querySelector('#browser-status').textContent.startsWith('Connected')`, nil),
		chromedp.ActionFunc(func(context.Context) error { fmt.Println("PASS navigation, back, forward and reload"); return nil }),
	}
	if !publicOnly {
		steps = append(steps, chromedp.Tasks{
			chromedp.Focus("#browser-url", chromedp.ByQuery), chromedp.SetValue("#browser-url", fixtureURL, chromedp.ByQuery),
			chromedp.Click(`#navigation-form button[type="submit"]`, chromedp.ByQuery),
			chromedp.Poll(`document.querySelector('#browser-title').textContent === 'Interaction fixture'`, nil, chromedp.WithPollingTimeout(65*time.Second)),
			click(100, 130),
			chromedp.Poll(`document.querySelector('#browser-title').textContent === 'Clicked'`, nil),
			click(100, 30),
			chromedp.KeyEvent("Hello"),
			chromedp.Poll(`document.querySelector('#browser-title').textContent === 'Typed Hello'`, nil),
			chromedp.Evaluate(`document.querySelector('#browser-screen').dispatchEvent(new WheelEvent('wheel',{deltaY:600,clientX:300,clientY:300}))`, nil),
			chromedp.Poll(`document.querySelector('#browser-title').textContent === 'Scrolled'`, nil),
			chromedp.ActionFunc(func(context.Context) error { fmt.Println("PASS remote click, typing and scrolling"); return nil }),
		}...)
	}
	steps = append(steps, chromedp.Tasks{
		chromedp.Focus("#browser-url", chromedp.ByQuery), chromedp.SetValue("#browser-url", "https://example.com", chromedp.ByQuery),
		chromedp.Click(`#navigation-form button[type="submit"]`, chromedp.ByQuery),
		chromedp.Poll(`document.querySelector('#browser-title').textContent === 'Example Domain'`, nil),
		chromedp.Focus("#browser-url", chromedp.ByQuery), chromedp.SetValue("#browser-url", "http://127.0.0.1", chromedp.ByQuery),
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
		chromedp.ActionFunc(func(context.Context) error {
			fmt.Println("PASS explicit session cleanup")
			if exceptions.Load() != 0 {
				return fmt.Errorf("frontend JavaScript exceptions: %d", exceptions.Load())
			}
			fmt.Println("PASS no frontend JavaScript exceptions")
			return nil
		}),
	}...)
	if err := chromedp.Run(ctx, steps); err != nil {
		var status string
		_ = chromedp.Run(ctx, chromedp.Text("#status-message", &status, chromedp.ByQuery))
		return fmt.Errorf("%w (frontend: %s)", err, status)
	}
	return nil
}

// Clean up a remote session even if a public test fixture is unavailable.
func cleanupSession(root context.Context, base string) {
	if chromedp.FromContext(root).Browser == nil {
		return
	}
	ctx, cancel := context.WithTimeout(root, 3*time.Second)
	defer cancel()
	// Browser fetch carries its HttpOnly login cookie without exposing it to Go.
	_ = chromedp.Run(ctx, chromedp.Evaluate(`(async()=>{try{const s=JSON.parse(sessionStorage.getItem('global-browser-session'));if(s?.id&&s?.access_token)await fetch('/api/sessions/'+encodeURIComponent(s.id),{method:'DELETE',headers:{Authorization:'Bearer '+s.access_token}});}catch{}})()`, nil, func(p *runtime.EvaluateParams) *runtime.EvaluateParams { return p.WithAwaitPromise(true) }))
}
