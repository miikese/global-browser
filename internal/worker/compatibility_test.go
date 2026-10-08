package worker

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coder/websocket"
	"global-browser/internal/browser"
	"global-browser/internal/routing"
	"global-browser/internal/security"
)

func TestChromiumFormsCookiesRedirectsPopupsAndWebSocket(t *testing.T) {
	if os.Getenv("GLOBAL_BROWSER_INTEGRATION") != "1" {
		t.Skip("opt-in isolated Chromium compatibility test")
	}
	var requests, webSockets, scripts, images atomic.Int32
	var apiAuth atomic.Bool
	fixture := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		if r.URL.Path == "/verify" {
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprint(w, `{"success":true,"ip":"8.8.8.8","country_code":"US"}`)
			return
		}
		switch r.URL.Path {
		case "/form":
			http.SetCookie(w, &http.Cookie{Name: "session", Value: "fixture", HttpOnly: true, SameSite: http.SameSiteLaxMode, Path: "/"})
			http.SetCookie(w, &http.Cookie{Name: "secure", Value: "fixture", Secure: true, Path: "/"})
			fmt.Fprint(w, `<title>Form ready</title><form action="/submit" method="post"><input name="value" style="position:absolute;left:0;top:0;width:300px;height:60px"><button style="position:absolute;left:0;top:100px;width:300px;height:60px">Submit</button></form>`)
		case "/submit":
			if r.Method != "POST" || r.ParseForm() != nil || r.Form.Get("value") != "Hello" {
				http.Error(w, "form mismatch", 400)
				return
			}
			cookie, err := r.Cookie("session")
			if err != nil || cookie.Value != "fixture" {
				http.Error(w, "session cookie missing", 400)
				return
			}
			if _, err = r.Cookie("secure"); err == nil {
				http.Error(w, "secure cookie leaked over HTTP", 400)
				return
			}
			fmt.Fprint(w, `<title>Form submitted</title><script>if(document.cookie.includes('session='))document.title='HttpOnly leaked';</script>`)
		case "/redirect":
			code, _ := strconv.Atoi(r.URL.Query().Get("code"))
			http.Redirect(w, r, "/destination", code)
		case "/destination":
			fmt.Fprint(w, "<title>Redirect arrived</title>")
		case "/popup":
			fmt.Fprint(w, `<title>Popup opener</title><a rel="opener" target="_blank" href="/popup-child" style="position:absolute;left:0;top:0;width:300px;height:60px">Open window</a>`)
		case "/popup-noopener":
			fmt.Fprint(w, `<title>Noopener parent</title><a target="_blank" href="/noopener-child" style="position:absolute;left:0;top:0;width:300px;height:60px">Open window</a>`)
		case "/noopener-child":
			fmt.Fprint(w, `<script>document.title=window.opener?'Opener leaked':'No opener';</script>`)
		case "/popup-child":
			fmt.Fprint(w, `<title>Popup visible</title><button style="position:absolute;left:0;top:0;width:300px;height:60px" onclick="window.opener.document.title='Opener updated';window.close()">Finish</button>`)
		case "/features":
			fmt.Fprint(w, `<title>Features starting</title><script src="/asset.js"></script><script>localStorage.setItem('compat','yes');sessionStorage.setItem('compat','yes');Promise.all([fetch('/fetch',{headers:{Authorization:'Bearer fixture-token'}}).then(r=>r.text()),new Promise(resolve=>{const x=new XMLHttpRequest();x.open('GET','/xhr');x.onload=()=>resolve(x.responseText);x.send()}),new Promise(resolve=>{const ws=new WebSocket('ws://example.com/ws');ws.onmessage=e=>{ws.close();resolve(e.data)}}),new Promise(resolve=>{const image=new Image();image.onload=()=>resolve('image');image.src='/asset.svg'})]).then(results=>{if(results.join(',')==='fetch,xhr,ws,image'&&window.scriptLoaded&&localStorage.getItem('compat')==='yes'&&sessionStorage.getItem('compat')==='yes')document.title='Features passed'})</script>`)
		case "/asset.js":
			scripts.Add(1)
			w.Header().Set("Content-Type", "text/javascript")
			fmt.Fprint(w, "window.scriptLoaded=true;")
		case "/asset.svg":
			images.Add(1)
			w.Header().Set("Content-Type", "image/svg+xml")
			fmt.Fprint(w, `<svg xmlns="http://www.w3.org/2000/svg" width="1" height="1"></svg>`)
		case "/fetch":
			apiAuth.Store(r.Header.Get("Authorization") == "Bearer fixture-token")
			fmt.Fprint(w, "fetch")
		case "/xhr":
			fmt.Fprint(w, "xhr")
		case "/ws":
			connection, err := websocket.Accept(w, r, nil)
			if err != nil {
				return
			}
			defer connection.CloseNow()
			webSockets.Add(1)
			_ = connection.Write(r.Context(), websocket.MessageText, []byte("ws"))
			_, _, _ = connection.Read(r.Context())
		case "/diagnostics":
			w.WriteHeader(403)
			fmt.Fprint(w, "<title>Site rejection</title><script>throw new Error('private credential must not be exposed')</script>")
		default:
			fmt.Fprint(w, "<title>Compatibility fixture</title>")
		}
	}))
	defer fixture.Close()
	local, err := NewLocal(security.NewValidator(fixtureResolver{}, time.Second), os.Getenv("BROWSER_PATH"), 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	local.Routing = verificationFixtureRoute{fixtureRouting{fixture.Listener.Addr().String()}}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	h, err := local.Open(ctx, browser.Request{URL: "http://example.com/form", Region: "US"})
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	if status := h.(interface{ RoutingStatus() routing.Status }).RoutingStatus(); status.Mode != "webshare" || status.VerifiedBy != "chromium" {
		t.Fatal("compatibility traffic has no browser-verified route", status)
	}
	command := func(c browser.Command) {
		t.Helper()
		if err := h.Control(ctx, c); err != nil {
			t.Fatalf("%s: %v", c.Type, err)
		}
	}
	wait := func(title string, count int) browser.Frame {
		t.Helper()
		until := time.Now().Add(12 * time.Second)
		for time.Now().Before(until) {
			frame, err := h.Frame(ctx)
			if err == nil && frame.State.Title == title && frame.State.TabCount == count {
				return frame
			}
			time.Sleep(70 * time.Millisecond)
		}
		frame, err := h.Frame(ctx)
		t.Fatalf("want %q with %d tabs; got %+v: %v; requests=%d websocket connections=%d", title, count, frame.State, err, requests.Load(), webSockets.Load())
		return frame
	}
	click := func(y float64) {
		command(browser.Command{Type: "mousedown", X: 100, Y: y, Button: "left"})
		command(browser.Command{Type: "mouseup", X: 100, Y: y, Button: "left"})
	}
	wait("Form ready", 1)
	click(30)
	command(browser.Command{Type: "text", Text: "Hello"})
	click(130)
	wait("Form submitted", 1)
	for _, code := range []int{301, 302, 303, 307, 308} {
		command(browser.Command{Type: "navigate", URL: fmt.Sprintf("http://example.com/redirect?code=%d", code)})
		wait("Redirect arrived", 1)
	}
	command(browser.Command{Type: "navigate", URL: "http://example.com/features"})
	wait("Features passed", 1)
	if requests.Load() < 10 || webSockets.Load() != 1 || scripts.Load() != 1 || images.Load() != 1 || !apiAuth.Load() {
		t.Fatal("fixture routing did not handle all expected browser traffic")
	}
	command(browser.Command{Type: "navigate", URL: "http://example.com/popup"})
	click(30)
	wait("Popup visible", 2)
	command(browser.Command{Type: "tab_next"})
	wait("Popup opener", 2)
	command(browser.Command{Type: "tab_next"})
	wait("Popup visible", 2)
	click(30)
	wait("Opener updated", 1)
	command(browser.Command{Type: "navigate", URL: "http://example.com/popup-noopener"})
	click(30)
	wait("No opener", 2)
	command(browser.Command{Type: "tab_close"})
	wait("Noopener parent", 1)
	command(browser.Command{Type: "navigate", URL: "http://example.com/popup"})
	for count := 2; count <= 4; count++ {
		click(30)
		wait("Popup visible", count)
		command(browser.Command{Type: "tab_next"})
		wait("Popup opener", count)
	}
	click(30)
	time.Sleep(300 * time.Millisecond)
	frameLimit := wait("Popup opener", 4)
	if frameLimit.State.Notice == "" {
		t.Fatal("tab limit rejection was silent")
	}
	command(browser.Command{Type: "tab_next"})
	for count := 3; count >= 1; count-- {
		command(browser.Command{Type: "tab_close"})
		if count == 1 {
			wait("Popup opener", count)
		} else {
			wait("Popup visible", count)
		}
	}
	command(browser.Command{Type: "navigate", URL: "http://example.com/diagnostics"})
	frame := wait("Site rejection", 1)
	if frame.State.ErrorCode != "SITE_BLOCKED" || len(frame.State.Diagnostics) == 0 {
		t.Fatal("site rejection not classified")
	}
	t.Log("PASS forms, HttpOnly cookies, Secure-cookie HTTP enforcement, redirects, XHR/fetch, storage, WebSocket route, popup switching/opener/close and site diagnostics")
}
