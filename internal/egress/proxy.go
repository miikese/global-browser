// Package egress provides the only network exit from a browser sandbox.
// It is a local security boundary, not geographic routing infrastructure.
package egress

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"global-browser/internal/security"
)

type Proxy struct {
	validator      *security.Validator
	dial           func(context.Context, string, string) (net.Conn, error)
	transport      *http.Transport
	server         *http.Server
	mu             sync.Mutex
	connections    map[net.Conn]struct{}
	slots          chan struct{}
	requestTimeout time.Duration
}

func Start(ctx context.Context, socket string, validator *security.Validator) (*Proxy, error) {
	return StartWithDial(ctx, socket, validator, validator.DialContext)
}

func StartWithDial(ctx context.Context, socket string, validator *security.Validator, dial func(context.Context, string, string) (net.Conn, error)) (*Proxy, error) {
	return StartWithTimeout(ctx, socket, validator, dial, 30*time.Second)
}

func StartWithTimeout(ctx context.Context, socket string, validator *security.Validator, dial func(context.Context, string, string) (net.Conn, error), timeout time.Duration) (*Proxy, error) {
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	listener, err := net.Listen("unix", socket)
	if err != nil {
		return nil, err
	}
	p := &Proxy{validator: validator, connections: make(map[net.Conn]struct{}), slots: make(chan struct{}, 64), requestTimeout: timeout}
	p.dial = dial
	p.transport = &http.Transport{DialContext: dial, MaxIdleConns: 32, MaxIdleConnsPerHost: 6, MaxConnsPerHost: 16, IdleConnTimeout: 30 * time.Second, ResponseHeaderTimeout: timeout, DisableCompression: true}
	p.server = &http.Server{Handler: p, ReadHeaderTimeout: 5 * time.Second, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 32 << 10, BaseContext: func(net.Listener) context.Context { return ctx }, ConnState: func(c net.Conn, state http.ConnState) {
		p.mu.Lock()
		defer p.mu.Unlock()
		if state == http.StateNew {
			p.connections[c] = struct{}{}
		}
		if state == http.StateClosed {
			delete(p.connections, c)
		}
	}}
	go p.server.Serve(listener)
	return p, nil
}

func (p *Proxy) Close() {
	_ = p.server.Close()
	p.transport.CloseIdleConnections()
	p.mu.Lock()
	defer p.mu.Unlock()
	for c := range p.connections {
		_ = c.Close()
	}
}

func (p *Proxy) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	select {
	case p.slots <- struct{}{}:
		defer func() { <-p.slots }()
	default:
		http.Error(w, "egress busy", 503)
		return
	}
	if r.Method == http.MethodConnect {
		p.connect(w, r)
		return
	}
	upgrade := r.Header.Get("Upgrade")
	if (r.URL.Scheme != "http" && !(r.URL.Scheme == "ws" && strings.EqualFold(upgrade, "websocket"))) || r.Host != r.URL.Host || upgrade != "" && !strings.EqualFold(upgrade, "websocket") {
		http.Error(w, "unsupported destination", 403)
		return
	}
	if upgrade != "" {
		p.webSocket(w, r)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), p.requestTimeout)
	defer cancel()
	r = r.WithContext(ctx)
	normalized, err := p.validator.Validate(r.Context(), r.URL.String())
	if err != nil {
		http.Error(w, "destination blocked", 403)
		return
	}
	target, _ := url.Parse(normalized)
	request := r.Clone(r.Context())
	request.URL = target
	request.Host = target.Host
	request.RequestURI = ""
	stripHopHeaders(request.Header)
	response, err := p.transport.RoundTrip(request)
	if err != nil {
		http.Error(w, "destination unavailable or blocked", 502)
		return
	}
	defer response.Body.Close()
	stripHopHeaders(response.Header)
	for key, values := range response.Header {
		for _, value := range values {
			w.Header().Add(key, value)
		}
	}
	w.WriteHeader(response.StatusCode)
	_, _ = io.Copy(w, response.Body)
}

// Unencrypted WebSockets use the same public-address validation, pinned route
// and private egress socket as HTTP. WSS already traverses the HTTPS tunnel.
func (p *Proxy) webSocket(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet || !headerToken(r.Header.Get("Connection"), "upgrade") {
		http.Error(w, "unsupported upgrade", 403)
		return
	}
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	deadline := time.AfterFunc(p.requestTimeout, cancel)
	defer deadline.Stop()
	destination := *r.URL
	destination.Scheme = "http"
	normalized, err := p.validator.Validate(ctx, destination.String())
	if err != nil {
		http.Error(w, "destination blocked", 403)
		return
	}
	target, _ := url.Parse(normalized)
	request := r.Clone(ctx)
	request.URL = target
	request.Host = target.Host
	request.RequestURI = ""
	stripHopHeaders(request.Header)
	request.Header.Set("Connection", "Upgrade")
	request.Header.Set("Upgrade", "websocket")
	response, err := p.transport.RoundTrip(request)
	if err != nil {
		http.Error(w, "destination unavailable or blocked", 502)
		return
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusSwitchingProtocols {
		stripHopHeaders(response.Header)
		for key, values := range response.Header {
			for _, value := range values {
				w.Header().Add(key, value)
			}
		}
		w.WriteHeader(response.StatusCode)
		_, _ = io.Copy(w, response.Body)
		return
	}
	upstream, ok := response.Body.(io.ReadWriteCloser)
	if !ok || !strings.EqualFold(response.Header.Get("Upgrade"), "websocket") {
		http.Error(w, "unsupported upgrade", 502)
		return
	}
	if !deadline.Stop() && ctx.Err() != nil {
		http.Error(w, "upgrade timed out", 502)
		return
	}
	hijacker, ok := w.(http.Hijacker)
	if !ok {
		http.Error(w, "upgrade unavailable", 502)
		return
	}
	client, buffered, err := hijacker.Hijack()
	if err != nil {
		return
	}
	p.mu.Lock()
	p.connections[client] = struct{}{}
	p.mu.Unlock()
	defer func() { _ = client.Close(); p.mu.Lock(); delete(p.connections, client); p.mu.Unlock() }()
	_ = client.SetDeadline(time.Time{})
	stripHopHeaders(response.Header)
	response.Header.Set("Connection", "Upgrade")
	response.Header.Set("Upgrade", "websocket")
	if _, err = fmt.Fprint(buffered, "HTTP/1.1 101 Switching Protocols\r\n"); err != nil {
		return
	}
	if err = response.Header.Write(buffered); err != nil {
		return
	}
	if _, err = fmt.Fprint(buffered, "\r\n"); err != nil {
		return
	}
	if buffered.Flush() != nil {
		return
	}
	done := make(chan struct{})
	go func() { _, _ = io.Copy(upstream, buffered); _ = upstream.Close(); close(done) }()
	_, _ = io.Copy(client, upstream)
	_ = client.Close()
	<-done
}

func headerToken(value, want string) bool {
	for _, token := range strings.Split(value, ",") {
		if strings.EqualFold(strings.TrimSpace(token), want) {
			return true
		}
	}
	return false
}

func (p *Proxy) connect(w http.ResponseWriter, r *http.Request) {
	host, port, err := net.SplitHostPort(r.Host)
	if err != nil || (port != "443" && port != "80") || r.URL.Host != r.Host || strings.ContainsAny(host, "/@\\") {
		http.Error(w, "destination blocked", 403)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), p.requestTimeout)
	defer cancel()
	scheme := "https"
	if port == "80" {
		scheme = "http"
	}
	if _, err = p.validator.Validate(ctx, scheme+"://"+r.Host); err != nil {
		http.Error(w, "destination blocked", 403)
		return
	}
	upstream, err := p.dial(ctx, "tcp", r.Host)
	if err != nil {
		http.Error(w, "destination unavailable or blocked", 403)
		return
	}
	defer upstream.Close()
	client, buffered, err := w.(http.Hijacker).Hijack()
	if err != nil {
		return
	}
	p.mu.Lock()
	p.connections[client] = struct{}{}
	p.mu.Unlock()
	defer func() { _ = client.Close(); p.mu.Lock(); delete(p.connections, client); p.mu.Unlock() }()
	// Clear HTTP deadlines for the tunnel. Session cleanup closes all live sockets.
	_ = client.SetDeadline(time.Time{})
	if _, err := buffered.WriteString("HTTP/1.1 200 Connection Established\r\n\r\n"); err != nil {
		return
	}
	if err := buffered.Flush(); err != nil {
		return
	}
	done := make(chan struct{})
	go func() { _, _ = io.Copy(upstream, buffered); _ = upstream.Close(); close(done) }()
	_, _ = io.Copy(client, upstream)
	_ = client.Close()
	<-done
}

func stripHopHeaders(header http.Header) {
	for _, name := range strings.Split(header.Get("Connection"), ",") {
		header.Del(strings.TrimSpace(name))
	}
	for _, name := range []string{"Connection", "Proxy-Connection", "Proxy-Authorization", "Proxy-Authenticate", "Keep-Alive", "TE", "Trailer", "Transfer-Encoding", "Upgrade"} {
		header.Del(name)
	}
}
