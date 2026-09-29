package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"global-browser/internal/browser"
	"global-browser/internal/security"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
)

func (a *API) streamSession(w http.ResponseWriter, r *http.Request) {
	if !sameOrigin(r, true) {
		writeError(w, 403, "origin_denied", "a matching Origin is required")
		return
	}
	conn, err := websocket.Accept(w, r, nil)
	if err != nil {
		return
	}
	defer conn.CloseNow()
	conn.SetReadLimit(8192)
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	authCtx, stop := context.WithTimeout(ctx, 5*time.Second)
	var auth struct {
		Type  string `json:"type"`
		Token string `json:"token"`
	}
	err = wsjson.Read(authCtx, conn, &auth)
	stop()
	if err != nil || auth.Type != "authenticate" {
		_ = conn.Close(websocket.StatusPolicyViolation, "authentication required")
		return
	}
	entry, err := a.sessions.Acquire(r.PathValue("id"), auth.Token)
	if err != nil {
		_ = conn.Close(websocket.StatusPolicyViolation, err.Error())
		return
	}
	defer a.sessions.Release(entry)
	if err := writeSocket(ctx, conn, map[string]any{"type": "ready", "session": entry.Session}); err != nil {
		return
	}
	acknowledgements := make(chan struct{}, 1)
	commands := make(chan browser.Command, 64)
	go func() {
		defer cancel()
		for {
			_, data, err := conn.Read(ctx)
			if err != nil {
				return
			}
			var command browser.Command
			if json.Unmarshal(data, &command) != nil {
				return
			}
			if command.Type == "ack" {
				select {
				case acknowledgements <- struct{}{}:
				default:
				}
				continue
			}
			if command.Validate() != nil {
				_ = writeSocket(ctx, conn, map[string]string{"type": "error", "message": browser.ErrCommand.Error()})
				continue
			}
			select {
			case commands <- command:
			case <-ctx.Done():
				return
			default:
				_ = conn.Close(websocket.StatusPolicyViolation, "too many pending commands")
				return
			}
		}
	}()
	go func() {
		for {
			select {
			case <-ctx.Done():
				return
			case command := <-commands:
				err := a.sessions.Control(ctx, entry, command)
				if err != nil {
					message := "The browser command failed. Check the destination and try again."
					if errors.Is(err, security.ErrBlocked) || errors.Is(err, security.ErrInvalidURL) || errors.Is(err, security.ErrDNS) {
						message = err.Error()
					}
					_ = writeSocket(ctx, conn, map[string]string{"type": "error", "message": message})
				}
			}
		}
	}()
	frames := time.NewTicker(250 * time.Millisecond)
	defer frames.Stop()
	heartbeat := time.NewTicker(15 * time.Second)
	defer heartbeat.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-entry.Done():
			_ = writeSocket(ctx, conn, map[string]string{"type": "ended", "reason": a.sessions.Reason(entry)})
			return
		case <-heartbeat.C:
			pingCtx, stop := context.WithTimeout(ctx, 5*time.Second)
			err := conn.Ping(pingCtx)
			stop()
			if err != nil {
				return
			}
		case <-frames.C:
			frameCtx, stop := context.WithTimeout(ctx, 7*time.Second)
			frame, err := entry.Handle.Frame(frameCtx)
			stop()
			if err != nil {
				if ctx.Err() != nil {
					return
				}
				select {
				case <-entry.Done():
					continue
				default:
				}
				_ = writeSocket(ctx, conn, map[string]string{"type": "error", "message": "Browser display unavailable; reconnecting…"})
				return
			}
			if err := writeSocket(ctx, conn, map[string]any{"type": "state", "state": frame.State}); err != nil {
				return
			}
			writeCtx, stop := context.WithTimeout(ctx, 5*time.Second)
			err = conn.Write(writeCtx, websocket.MessageBinary, frame.Image)
			stop()
			if err != nil {
				return
			}
			// At most one image is in flight. Slow clients do not build a frame queue.
			timer := time.NewTimer(10 * time.Second)
			select {
			case <-acknowledgements:
				timer.Stop()
			case <-timer.C:
				return
			case <-ctx.Done():
				timer.Stop()
				return
			case <-entry.Done():
				timer.Stop()
				_ = writeSocket(ctx, conn, map[string]string{"type": "ended", "reason": a.sessions.Reason(entry)})
				return
			}
		}
	}
}
func writeSocket(ctx context.Context, conn *websocket.Conn, value any) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	return wsjson.Write(ctx, conn, value)
}
