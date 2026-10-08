package api

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"global-browser/internal/browser"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
)

func (a *API) streamSession(w http.ResponseWriter, r *http.Request) {
	if !a.originAllowed(r, true) {
		writeError(w, 403, "origin_denied", "an allowed Origin is required")
		return
	}
	// Accept also checks origins against the backend Host. Pass only the exact
	// origin already authorized above; escape IPv6 brackets for its glob matcher.
	pattern := strings.NewReplacer("[", `\[`, "]", `\]`).Replace(r.Header.Get("Origin"))
	conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{OriginPatterns: []string{pattern}})
	if err != nil {
		return
	}
	defer conn.CloseNow()
	conn.SetReadLimit(8192)
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	stopShutdown := context.AfterFunc(a.sessions.Context(), func() { cancel(); _ = conn.CloseNow() })
	defer stopShutdown()
	stopAuth := context.AfterFunc(principal(r).Context, func() { cancel(); _ = conn.CloseNow() })
	defer stopAuth()
	var wg sync.WaitGroup
	defer func() { cancel(); _ = conn.CloseNow(); wg.Wait() }()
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
	entry, err := a.sessions.AcquireOwned(r.PathValue("id"), auth.Token, principal(r).User.ID)
	if err != nil {
		_ = conn.Close(websocket.StatusPolicyViolation, err.Error())
		return
	}
	var closeCause atomic.Value
	closeCause.Store("transport_interrupted")
	noteClose := func(cause string) { closeCause.CompareAndSwap("transport_interrupted", cause) }
	defer func() {
		cancel()
		_ = conn.CloseNow()
		wg.Wait()
		a.sessions.Release(entry)
		cause := closeCause.Load().(string)
		if a.sessions.Context().Err() != nil {
			cause = "server_stopped"
		} else if principal(r).Context.Err() != nil {
			cause = "account_closed"
		} else {
			select {
			case <-entry.Done():
				cause = a.sessions.Reason(entry)
			default:
			}
		}
		// Only internal IDs and allowlisted causes; no argv, URLs or tokens.
		slog.Info("browser stream disconnected", "id", entry.Session.ID, "cause", cause)
	}()
	if err := writeSocket(ctx, conn, map[string]any{"type": "ready", "session": entry.Session}); err != nil {
		return
	}
	acknowledgements := make(chan struct{}, 1)
	commands := make(chan browser.Command, 64)
	wg.Add(1)
	go func() {
		defer wg.Done()
		defer cancel()
		for {
			_, data, err := conn.Read(ctx)
			if err != nil {
				noteClose("client_connection_closed")
				return
			}
			var command browser.Command
			if json.Unmarshal(data, &command) != nil {
				noteClose("invalid_client_message")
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
				noteClose("command_queue_full")
				_ = conn.Close(websocket.StatusPolicyViolation, "too many pending commands")
				return
			}
		}
	}()
	wg.Add(1)
	go func() {
		defer wg.Done()
		for {
			select {
			case <-ctx.Done():
				return
			case command := <-commands:
				err := a.sessions.Control(ctx, entry, command)
				if err != nil {
					code, message := commandFailure(err)
					_ = writeSocket(ctx, conn, map[string]string{"type": "error", "code": code, "message": message})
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
				noteClose("heartbeat_timeout")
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
				// A busy renderer or navigation can temporarily prevent a frame.
				// Keep the authenticated controller lease while Chromium is alive;
				// the session watcher handles actual worker crashes and expiry.
				if err := writeSocket(ctx, conn, map[string]string{"type": "error", "code": "DISPLAY_BUSY", "message": "Browser display temporarily unavailable; retrying…"}); err != nil {
					return
				}
				continue
			}
			if err := writeSocket(ctx, conn, map[string]any{"type": "state", "state": frame.State}); err != nil {
				noteClose("client_write_failed")
				return
			}
			writeCtx, stop := context.WithTimeout(ctx, 5*time.Second)
			err = conn.Write(writeCtx, websocket.MessageBinary, frame.Image)
			stop()
			if err != nil {
				noteClose("client_write_failed")
				return
			}
			// At most one image is in flight. Slow clients do not build a frame queue.
			timer := time.NewTimer(10 * time.Second)
			select {
			case <-acknowledgements:
				timer.Stop()
			case <-timer.C:
				noteClose("frame_ack_timeout")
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
