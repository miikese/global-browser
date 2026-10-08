package web

import (
	"context"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/chromedp/chromedp"
)

func TestRoutingModuleIsServed(t *testing.T) {
	w := httptest.NewRecorder()
	Handler().ServeHTTP(w, httptest.NewRequest("GET", "/routing.js", nil))
	if w.Code != 200 || w.Header().Get("Content-Type") != "text/javascript; charset=utf-8" {
		t.Fatalf("routing module: %d %s", w.Code, w.Header().Get("Content-Type"))
	}
}

func TestRoutingLabelsInChromium(t *testing.T) {
	if os.Getenv("GLOBAL_BROWSER_INTEGRATION") != "1" {
		t.Skip("opt-in Chromium UI routing regression")
	}
	server := httptest.NewServer(Handler())
	defer server.Close()
	options := append([]chromedp.ExecAllocatorOption{}, chromedp.DefaultExecAllocatorOptions[:]...)
	options = append(options, chromedp.ExecPath(os.Getenv("BROWSER_PATH")))
	allocator, stop := chromedp.NewExecAllocator(context.Background(), options...)
	defer stop()
	root, closeBrowser := chromedp.NewContext(allocator)
	defer closeBrowser()
	ctx, cancel := context.WithTimeout(root, 30*time.Second)
	defer cancel()
	if err := chromedp.Run(ctx, chromedp.Navigate(server.URL), chromedp.Evaluate(`import('/routing.js').then(module=>window.routingLabels=module)`, nil), chromedp.Poll(`Boolean(window.routingLabels)`, nil)); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ name, session, want string }{
		{"local", `{mode:'local',region:'US',routing:{mode:'local',status:'local',proxy_configured:false}}`, "Local routing mode — selected region does not change the external IP."},
		{"verified US", `{mode:'webshare',region:'US',message:'stale local message',routing:{mode:'webshare',status:'verified',proxy_configured:true,verified_by:'chromium',observed_ip:'8.8.8.8',observed_region:'US'}}`, "Webshare routing — US verified"},
		{"gateway probe only", `{mode:'webshare',region:'US',routing:{mode:'webshare',status:'verified',proxy_configured:true,verified_by:'gateway_probe',observed_ip:'8.8.8.8',observed_region:'US'}}`, "Routing verification unavailable."},
		{"inconsistent mode", `{mode:'webshare',region:'US',routing:{mode:'local',status:'local'}}`, "Routing verification unavailable."},
		{"unverified Webshare", `{mode:'webshare',region:'US',routing:{mode:'webshare',status:'failed'}}`, "Routing verification unavailable."},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var got string
			if err := chromedp.Run(ctx, chromedp.Evaluate("window.routingLabels.sessionRoutingLabel("+tc.session+")", &got)); err != nil || got != tc.want {
				t.Fatalf("routing label %q: %v", got, err)
			}
		})
	}
}
