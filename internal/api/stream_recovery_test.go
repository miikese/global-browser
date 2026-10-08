package api

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
	"global-browser/internal/browser"
	"global-browser/internal/regions"
	"global-browser/internal/security"
	"global-browser/internal/sessions"
)

type temporarilyBusyWorker struct{}
type temporarilyBusyHandle struct {
	browser.Handle
	frames atomic.Int32
}

func (temporarilyBusyWorker) Open(ctx context.Context, request browser.Request) (browser.Handle, error) {
	h, err := (browser.Mock{}).Open(ctx, request)
	return &temporarilyBusyHandle{Handle: h}, err
}
func (h *temporarilyBusyHandle) Frame(ctx context.Context) (browser.Frame, error) {
	if h.frames.Add(1) <= 2 {
		return browser.Frame{}, errors.New("renderer temporarily busy")
	}
	return h.Handle.Frame(ctx)
}

func TestBusyDisplayKeepsAuthenticatedSocketAndEndCleansUp(t *testing.T) {
	r, err := regions.Load("../../configs/regions.json")
	if err != nil {
		t.Fatal(err)
	}
	s := sessions.New(r, security.NewValidator(testResolver{}, time.Second), temporarilyBusyWorker{})
	defer s.Close()
	store, owner, password := accountStore(t)
	raw := New(r, s, "US", Options{Accounts: store})
	handler := loggedInTransport(raw, loginCookie(t, raw, owner.Email, password))
	server := httptest.NewServer(handler)
	defer server.Close()
	session, err := s.CreateForUser(context.Background(), "https://example.com", "US", owner.ID, false, nil)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	conn, _, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(server.URL, "http")+"/api/sessions/"+session.ID+"/ws", &websocket.DialOptions{HTTPHeader: http.Header{"Origin": {server.URL}}})
	if err != nil {
		t.Fatal(err)
	}
	defer conn.CloseNow()
	if err = wsjson.Write(ctx, conn, map[string]string{"type": "authenticate", "token": session.AccessToken}); err != nil {
		t.Fatal(err)
	}
	var message struct{ Type, Code string }
	if err = wsjson.Read(ctx, conn, &message); err != nil || message.Type != "ready" {
		t.Fatal("authenticated readiness", err)
	}
	for range 2 {
		if err = wsjson.Read(ctx, conn, &message); err != nil || message.Code != "DISPLAY_BUSY" {
			t.Fatal("temporary display failure disconnected socket", err, message)
		}
	}
	if err = wsjson.Read(ctx, conn, &message); err != nil || message.Type != "state" {
		t.Fatal("display did not recover on same socket", err)
	}
	if kind, _, err := conn.Read(ctx); err != nil || kind != websocket.MessageBinary {
		t.Fatal("recovered frame missing", err)
	}
	if err = wsjson.Write(ctx, conn, map[string]string{"type": "ack"}); err != nil {
		t.Fatal(err)
	}
	if err = s.DeleteOwned(session.ID, session.AccessToken, owner.ID); err != nil {
		t.Fatal(err)
	}
	for {
		if err = wsjson.Read(ctx, conn, &message); err != nil {
			t.Fatal("ended notification missing", err)
		}
		if message.Type == "ended" {
			break
		}
	}
	if _, err = s.GetOwned(session.ID, session.AccessToken, owner.ID); !errors.Is(err, sessions.ErrUnavailable) {
		t.Fatal("ended session still available", err)
	}
}
