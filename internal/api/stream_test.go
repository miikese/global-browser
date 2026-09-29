package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
	"global-browser/internal/browser"
)

func TestSessionEndpointsRequireOwnToken(t *testing.T) {
	handler := testHandler(t)
	create := func() browser.Session {
		t.Helper()
		w := httptest.NewRecorder()
		r := httptest.NewRequest("POST", "/api/sessions", strings.NewReader(`{"url":"https://example.com","region":"US"}`))
		r.Header.Set("Content-Type", "application/json")
		handler.ServeHTTP(w, r)
		var s browser.Session
		if err := json.Unmarshal(w.Body.Bytes(), &s); err != nil {
			t.Fatal(err)
		}
		return s
	}
	first, second := create(), create()
	for _, tc := range []struct {
		method, token, origin string
		status                int
	}{
		{"GET", "", "", 404}, {"GET", second.AccessToken, "", 404}, {"DELETE", second.AccessToken, "", 404},
		{"GET", first.AccessToken, "", 200}, {"DELETE", first.AccessToken, "https://elsewhere.example", 403}, {"DELETE", first.AccessToken, "", 204}, {"GET", first.AccessToken, "", 404},
	} {
		r := httptest.NewRequest(tc.method, "/api/sessions/"+first.ID, nil)
		r.Header.Set("Authorization", "Bearer "+tc.token)
		r.Header.Set("Origin", tc.origin)
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != tc.status {
			t.Fatalf("%s: %d %s", tc.method, w.Code, w.Body.String())
		}
		if strings.Contains(w.Body.String(), first.AccessToken) {
			t.Fatal("read endpoint leaked access token")
		}
	}
}
func TestWebSocketAuthenticationFramesAndReconnect(t *testing.T) {
	server := httptest.NewServer(testHandler(t))
	defer server.Close()
	response, err := http.Post(server.URL+"/api/sessions", "application/json", strings.NewReader(`{"url":"https://example.com","region":"US"}`))
	if err != nil {
		t.Fatal(err)
	}
	var session browser.Session
	err = json.NewDecoder(response.Body).Decode(&session)
	response.Body.Close()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	wsURL := "ws" + strings.TrimPrefix(server.URL, "http") + "/api/sessions/" + session.ID + "/ws"
	dial := func(origin string) (*websocket.Conn, *http.Response, error) {
		return websocket.Dial(ctx, wsURL, &websocket.DialOptions{HTTPHeader: http.Header{"Origin": []string{origin}}})
	}
	if conn, resp, err := dial("https://evil.example"); err == nil {
		conn.CloseNow()
		t.Fatal("foreign origin accepted")
	} else if resp.StatusCode != 403 {
		t.Fatal(resp.StatusCode)
	}
	wrong, _, err := dial(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	defer wrong.CloseNow()
	wsjson.Write(ctx, wrong, map[string]string{"type": "authenticate", "token": "wrong"})
	_, _, err = wrong.Read(ctx)
	if websocket.CloseStatus(err) != websocket.StatusPolicyViolation {
		t.Fatalf("bad token accepted: %v", err)
	}
	conn, _, err := dial(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.CloseNow()
	wsjson.Write(ctx, conn, map[string]string{"type": "authenticate", "token": session.AccessToken})
	var ready map[string]any
	if err := wsjson.Read(ctx, conn, &ready); err != nil || ready["type"] != "ready" {
		t.Fatal("missing ready", err, ready)
	}
	var state map[string]any
	if err := wsjson.Read(ctx, conn, &state); err != nil || state["type"] != "state" {
		t.Fatal("missing state", err)
	}
	typ, _, err := conn.Read(ctx)
	if err != nil || typ != websocket.MessageBinary {
		t.Fatal("missing frame", err)
	}
	wsjson.Write(ctx, conn, map[string]string{"type": "ack"})
	wsjson.Write(ctx, conn, browser.Command{Type: "navigate", URL: "http://127.0.0.1"})
	for {
		typ, data, err := conn.Read(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if typ == websocket.MessageBinary {
			wsjson.Write(ctx, conn, map[string]string{"type": "ack"})
			continue
		}
		var message map[string]any
		json.Unmarshal(data, &message)
		if message["type"] == "error" {
			if !strings.Contains(message["message"].(string), "blocked") {
				t.Fatal(message)
			}
			break
		}
	}
	conn.Close(websocket.StatusNormalClosure, "reconnect")
	// The next controller can acquire the same session after disconnect processing.
	var reconnected bool
	for i := 0; i < 10; i++ {
		next, _, err := dial(server.URL)
		if err != nil {
			t.Fatal(err)
		}
		wsjson.Write(ctx, next, map[string]string{"type": "authenticate", "token": session.AccessToken})
		var message map[string]any
		err = wsjson.Read(ctx, next, &message)
		next.CloseNow()
		if err == nil && message["type"] == "ready" {
			reconnected = true
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if !reconnected {
		t.Fatal("reconnection failed")
	}
}
