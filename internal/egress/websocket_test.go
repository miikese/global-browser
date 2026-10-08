package egress

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"path/filepath"
	"testing"
	"time"

	"github.com/coder/websocket"
	"global-browser/internal/security"
)

func TestWebSocketUsesValidatedRouteAndClosesWithProxy(t *testing.T) {
	fixture := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Proxy-Authorization") != "" {
			t.Error("proxy credentials leaked")
		}
		c, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer c.CloseNow()
		for {
			kind, data, err := c.Read(r.Context())
			if err != nil {
				return
			}
			if c.Write(r.Context(), kind, data) != nil {
				return
			}
		}
	}))
	defer fixture.Close()
	v := security.NewValidator(resolver{[]netip.Addr{netip.MustParseAddr("93.184.215.14")}}, time.Second)
	proxy, err := StartWithDial(context.Background(), filepath.Join(t.TempDir(), "egress.sock"), v, func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "tcp", fixture.Listener.Addr().String())
	})
	if err != nil {
		t.Fatal(err)
	}
	defer proxy.Close()
	server := httptest.NewServer(proxy)
	defer server.Close()
	proxyURL, _ := url.Parse(server.URL)
	client := &http.Client{Transport: &http.Transport{Proxy: http.ProxyURL(proxyURL)}}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	c, _, err := websocket.Dial(ctx, "ws://example.com/socket", &websocket.DialOptions{HTTPClient: client, HTTPHeader: http.Header{"Proxy-Authorization": []string{"fixture-secret"}}})
	if err != nil {
		t.Fatal(err)
	}
	defer c.CloseNow()
	if c.Write(ctx, websocket.MessageText, []byte("fixture")) != nil {
		t.Fatal("WebSocket write failed")
	}
	_, data, err := c.Read(ctx)
	if err != nil || string(data) != "fixture" {
		t.Fatal("WebSocket response missing", err)
	}
	proxy.Close()
	if _, _, err = c.Read(ctx); err == nil {
		t.Fatal("WebSocket survived proxy cleanup")
	}
	client.CloseIdleConnections()
}

func TestWebSocketCannotBypassDestinationValidation(t *testing.T) {
	v := security.NewValidator(resolver{[]netip.Addr{netip.MustParseAddr("127.0.0.1")}}, time.Second)
	proxy, err := Start(context.Background(), filepath.Join(t.TempDir(), "egress.sock"), v)
	if err != nil {
		t.Fatal(err)
	}
	defer proxy.Close()
	for _, destination := range []string{"http://127.0.0.1/ws", "http://public.example.com/ws", "http://169.254.169.254/ws"} {
		r := httptest.NewRequest("GET", destination, nil)
		r.Header.Set("Upgrade", "websocket")
		r.Header.Set("Connection", "keep-alive, Upgrade")
		w := httptest.NewRecorder()
		proxy.ServeHTTP(w, r)
		if w.Code != 403 {
			t.Fatal("unsafe WebSocket accepted", w.Code)
		}
	}
	r := httptest.NewRequest("GET", "http://example.com/ws", nil)
	r.Header.Set("Upgrade", "arbitrary")
	r.Header.Set("Connection", "Upgrade")
	w := httptest.NewRecorder()
	proxy.ServeHTTP(w, r)
	if w.Code != 403 {
		t.Fatal("arbitrary protocol upgrade accepted")
	}
}
