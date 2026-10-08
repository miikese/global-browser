// Opt-in live routing QA. Uses an isolated database and temporary credentials;
// existing accounts, business settings and saved proxy settings are untouched.
package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
	"global-browser/internal/accounts"
	"global-browser/internal/browser"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "Live QA:", err)
		os.Exit(1)
	}
}
func run() error {
	if os.Getenv("GLOBAL_BROWSER_LIVE_QA") != "1" {
		return fmt.Errorf("set GLOBAL_BROWSER_LIVE_QA=1 to run configured proxies")
	}
	dir, err := os.MkdirTemp("", "global-browser-liveqa-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	var secret [24]byte
	if _, err = rand.Read(secret[:]); err != nil {
		return err
	}
	password := hex.EncodeToString(secret[:])
	store, err := accounts.Open(dir, time.Hour)
	if err != nil {
		return err
	}
	owner, err := store.CreateOwner("liveqa@example.com", password)
	store.Close()
	if err != nil {
		return err
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return err
	}
	addr := listener.Addr().String()
	listener.Close()
	base := "http://" + addr
	log, err := os.CreateTemp("", "global-browser-liveqa-*.log")
	if err != nil {
		return err
	}
	defer log.Close()
	binary := os.Getenv("LIVE_QA_BINARY")
	if binary == "" {
		binary = "./bin/server"
	}
	cmd := exec.Command(binary)
	cmd.Stdout = log
	cmd.Stderr = log
	overrides := map[string]string{"ACCOUNT_DATA_DIR": dir, "LISTEN_ADDR": addr, "ALLOWED_ORIGINS": base, "RATE_LIMIT_PER_MINUTE": "600", "RATE_LIMIT_BURST": "100"}
	for _, entry := range os.Environ() {
		key, _, _ := strings.Cut(entry, "=")
		if _, ok := overrides[key]; !ok {
			cmd.Env = append(cmd.Env, entry)
		}
	}
	for k, v := range overrides {
		cmd.Env = append(cmd.Env, k+"="+v)
	}
	if err = cmd.Start(); err != nil {
		return err
	}
	defer func() { cmd.Process.Signal(os.Interrupt); cmd.Wait() }()
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar, Timeout: 225 * time.Second}
	csrf := ""
	request := func(method, path string, input any, token string, out any) (int, error) {
		var data []byte
		if input != nil {
			data, _ = json.Marshal(input)
		}
		req, _ := http.NewRequest(method, base+path, bytes.NewReader(data))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Origin", base)
		req.Header.Set("X-CSRF-Token", csrf)
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		response, err := client.Do(req)
		if err != nil {
			return 0, err
		}
		defer response.Body.Close()
		if response.StatusCode >= 400 {
			var e struct {
				Error struct {
					Code string `json:"code"`
				} `json:"error"`
			}
			json.NewDecoder(response.Body).Decode(&e)
			return response.StatusCode, fmt.Errorf("HTTP %d %s", response.StatusCode, e.Error.Code)
		}
		if out != nil {
			err = json.NewDecoder(response.Body).Decode(out)
		}
		return response.StatusCode, err
	}
	ready := false
	for range 100 {
		response, err := client.Get(base + "/api/health")
		if err == nil {
			response.Body.Close()
			ready = true
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if !ready {
		return fmt.Errorf("server did not start; private log %s", log.Name())
	}
	var csrfData struct {
		Token string `json:"csrf_token"`
	}
	if _, err = request("GET", "/api/auth/csrf", nil, "", &csrfData); err != nil {
		return err
	}
	csrf = csrfData.Token
	var login struct {
		Token string `json:"csrf_token"`
	}
	if _, err = request("POST", "/api/auth/login", map[string]string{"email": owner.Email, "password": password}, "", &login); err != nil {
		return err
	}
	csrf = login.Token
	passed := true
	for _, region := range []string{"US", "GB", "DE", "ES", "JP"} {
		if selected := os.Getenv("LIVE_QA_REGION"); selected != "" && selected != region {
			continue
		}
		if os.Getenv(region+"_PROXY_SERVER") == "" {
			fmt.Printf("%s: NOT TESTED (unconfigured)\n", region)
			continue
		}
		var session browser.Session
		entryURL := "https://example.com"
		if os.Getenv("LIVE_QA_RECOVERY") == "1" {
			entryURL = "https://ipwho.is/"
		}
		if _, err = request("POST", "/api/sessions", map[string]string{"url": entryURL, "region": region}, "", &session); err != nil {
			fmt.Printf("%s: FAIL (%v)\n", region, err)
			passed = false
			continue
		}
		frameOK := false
		ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
		wsURL := "ws" + strings.TrimPrefix(base, "http") + "/api/sessions/" + session.ID + "/ws"
		u, _ := url.Parse(base)
		cookies := []string{}
		for _, c := range jar.Cookies(u) {
			cookies = append(cookies, c.Name+"="+c.Value)
		}
		conn, wsResponse, wsErr := websocket.Dial(ctx, wsURL, &websocket.DialOptions{HTTPHeader: http.Header{"Origin": {base}, "Cookie": {strings.Join(cookies, "; ")}}})
		title := ""
		pageError := ""
		recovered := false
		wsStatus := 0
		if wsResponse != nil {
			wsStatus = wsResponse.StatusCode
		}
		if wsErr == nil {
			conn.SetReadLimit(8 << 20)
			wsErr = wsjson.Write(ctx, conn, map[string]string{"type": "authenticate", "token": session.AccessToken})
			if wsErr == nil && os.Getenv("LIVE_QA_RECOVERY") == "1" {
				conn, wsErr = verifyLiveRecovery(ctx, conn, wsURL, base, strings.Join(cookies, "; "), session)
			}
			for wsErr == nil {
				var state browser.State
				var data []byte
				state, data, wsErr = readFrame(ctx, conn)
				if wsErr != nil {
					break
				}
				title, pageError = state.Title, state.ErrorCode
				if len(data) > 100 {
					os.WriteFile("/tmp/global-browser-live-"+region+".jpg", data, 0600)
					frameOK = true
				}
				if pageError != "" || title == "Example Domain" && !state.Loading {
					break
				}
			}
			if wsErr == nil && pageError != "" {
				// A destination failure must leave this same browser navigable.
				recoveryCtx, stopRecovery := context.WithTimeout(context.Background(), 40*time.Second)
				err := wsjson.Write(recoveryCtx, conn, map[string]string{"type": "navigate", "url": "https://example.org"})
				for err == nil {
					state, data, readErr := readFrame(recoveryCtx, conn)
					if readErr != nil {
						break
					}
					if state.URL == "https://example.org/" && state.Title == "Example Domain" && state.ErrorCode == "" && !state.Loading && len(data) > 100 {
						recovered = true
						break
					}
				}
				stopRecovery()
			}
			if conn != nil {
				conn.CloseNow()
			}
		}
		cancel()
		verified := session.Mode == "webshare" && session.Routing.Status == "verified" && session.Routing.Region == region && session.Routing.IP != "" && session.Routing.ProxyConfigured && session.Routing.VerifiedBy == "chromium"
		pageLoaded := title == "Example Domain" && pageError == ""
		if !verified || !frameOK || !pageLoaded {
			fmt.Printf("%s: FAIL (verified=%t, rendered=%t, page_loaded=%t, page_error=%q, websocket_HTTP=%d, websocket_close=%d)\n", region, verified, frameOK, pageLoaded, pageError, wsStatus, websocket.CloseStatus(wsErr))
			if wsErr != nil {
				fmt.Printf("WebSocket diagnostic: %v\n", wsErr)
			}
			passed = false
		} else {
			fmt.Printf("%s: PASS · observed country %s · IP %s · rendered %q\n", region, session.Routing.Region, session.Routing.IP, title)
		}
		if pageError != "" {
			fmt.Printf("%s: failed-site recovery in the same session: %t\n", region, recovered)
		}
		if _, err = request("DELETE", "/api/sessions/"+session.ID, nil, session.AccessToken, nil); err != nil {
			return err
		}
		if code, _ := request("GET", "/api/sessions/"+session.ID, nil, session.AccessToken, nil); code != 404 {
			return fmt.Errorf("ended session still available: HTTP %d", code)
		}
		fmt.Printf("%s: PASS session cleanup\n", region)
	}
	for _, destination := range []string{"http://127.0.0.1", "http://169.254.169.254", "file:///etc/passwd"} {
		code, _ := request("POST", "/api/sessions", map[string]string{"url": destination, "region": "US"}, "", nil)
		if code != 400 {
			return fmt.Errorf("SSRF regression: HTTP %d", code)
		}
	}
	fmt.Println("SSRF: PASS; live QA used an isolated database")
	if !passed {
		return fmt.Errorf("one or more live regions failed; no direct fallback was used")
	}
	return nil
}

// Exercise a real proxy with the same account cookie and browser token across
// navigation and abrupt transport loss. No destination restriction is bypassed.
func verifyLiveRecovery(ctx context.Context, conn *websocket.Conn, wsURL, origin, cookies string, session browser.Session) (*websocket.Conn, error) {
	wait := func(socket *websocket.Conn, destination, title string) error {
		for {
			state, image, err := readFrame(ctx, socket)
			if err != nil {
				return err
			}
			if state.URL == destination && state.ErrorCode != "" {
				return fmt.Errorf("website diagnostic %s; transport remains connected", state.ErrorCode)
			}
			if state.URL == destination && !state.Loading && (title == "" || state.Title == title) && len(image) > 100 {
				return nil
			}
		}
	}
	if err := wait(conn, "https://ipwho.is/", ""); err != nil {
		return conn, err
	}
	fmt.Printf("%s: PASS ipwho.is rendered in the verified %s session\n", session.Region, session.Routing.Region)
	if err := wsjson.Write(ctx, conn, browser.Command{Type: "navigate", URL: "https://example.com"}); err != nil {
		return conn, err
	}
	if err := wait(conn, "https://example.com/", "Example Domain"); err != nil {
		return conn, err
	}
	fmt.Printf("%s: PASS example.com navigation in the same session\n", session.Region)
	conn.CloseNow() // Simulate a temporary network interruption, not End Session.
	for range 30 {
		next, _, err := websocket.Dial(ctx, wsURL, &websocket.DialOptions{HTTPHeader: http.Header{"Origin": {origin}, "Cookie": {cookies}}})
		if err != nil {
			return conn, err
		}
		next.SetReadLimit(8 << 20)
		err = wsjson.Write(ctx, next, map[string]string{"type": "authenticate", "token": session.AccessToken})
		var message struct{ Type string }
		if err == nil {
			err = wsjson.Read(ctx, next, &message)
		}
		if err == nil && message.Type == "ready" {
			if err = wait(next, "https://example.com/", "Example Domain"); err != nil {
				return next, err
			}
			fmt.Printf("%s: PASS authenticated reconnect retained the same browser and page\n", session.Region)
			if err = wsjson.Write(ctx, next, browser.Command{Type: "reload"}); err != nil {
				return next, err
			}
			if err = wait(next, "https://example.com/", "Example Domain"); err != nil {
				return next, err
			}
			fmt.Printf("%s: PASS reload command and continued browser frames\n", session.Region)
			if os.Getenv("LIVE_QA_INPUT") == "1" {
				if err = wsjson.Write(ctx, next, browser.Command{Type: "navigate", URL: "https://httpbin.org/forms/post"}); err != nil {
					return next, err
				}
				if err = wait(next, "https://httpbin.org/forms/post", ""); err != nil {
					return next, err
				}
				for _, command := range []browser.Command{
					{Type: "mousedown", X: 180, Y: 20, Button: "left"},
					{Type: "mouseup", X: 180, Y: 20, Button: "left"},
					{Type: "text", Text: "Global Browser test"},
				} {
					if err = wsjson.Write(ctx, next, command); err != nil {
						return next, err
					}
				}
				// Retain a public, non-sensitive form frame for visual verification.
				for range 4 {
					_, image, err := readFrame(ctx, next)
					if err != nil {
						return next, err
					}
					if err = os.WriteFile("/tmp/global-browser-live-input-"+session.Region+".jpg", image, 0600); err != nil {
						return next, err
					}
				}
				fmt.Printf("%s: click/text commands sent to public form; inspect /tmp/global-browser-live-input-%s.jpg before claiming typing PASS\n", session.Region, session.Region)
				if err = wsjson.Write(ctx, next, browser.Command{Type: "navigate", URL: "https://example.com"}); err != nil {
					return next, err
				}
				if err = wait(next, "https://example.com/", "Example Domain"); err != nil {
					return next, err
				}
			}
			return next, nil
		}
		next.CloseNow()
		if websocket.CloseStatus(err) != websocket.StatusPolicyViolation {
			return conn, fmt.Errorf("reconnect failed")
		}
		time.Sleep(100 * time.Millisecond)
	}
	return conn, fmt.Errorf("controller lease did not release for reconnect")
}

// Acknowledge every image so loading pages can deliver their next frame.
func readFrame(ctx context.Context, conn *websocket.Conn) (browser.State, []byte, error) {
	var state browser.State
	for {
		kind, data, err := conn.Read(ctx)
		if err != nil {
			return state, nil, err
		}
		if kind == websocket.MessageBinary {
			err = wsjson.Write(ctx, conn, map[string]string{"type": "ack"})
			return state, data, err
		}
		var message struct {
			Type  string        `json:"type"`
			State browser.State `json:"state"`
		}
		if json.Unmarshal(data, &message) == nil && message.Type == "state" {
			state = message.State
		}
	}
}
