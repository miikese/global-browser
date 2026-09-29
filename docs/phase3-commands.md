# Shell command journal

Audit record of the shell command blocks issued while continuing Phases 2 and 3. This includes inspection, edits, unsuccessful diagnostics and repeated checks. **Do not execute this journal as a script:** intermediate editing commands do not represent the final implementation. Tokens were kept in temporary files and variables, not printed or copied here. Read the handoff and README for the current run commands.

## Command block 1

```sh
pwd && rg --files -g AGENTS.md -g '!node_modules' -g '!vendor' -g '!dist' -g '!build' -g '!package-lock.json' -g '!pnpm-lock.yaml' -g '!yarn.lock' -g '!bun.lockb' -g '!bun.lock' | head -100
```

## Command block 2

```sh
cat '/home/student/.codex/attachments/0db2b814-763c-480c-8711-ed924f3819e6/Pasted text.txt'
```

## Command block 3

```sh
git status --short && ls -la
```

## Command block 4

```sh
rg --files -g '!node_modules' -g '!.git' && git log -5 --oneline
```

## Command block 5

```sh
cat go.mod .env.example Dockerfile docker-compose.yml && cat cmd/server/main.go && cat internal/browser/*.go
```

## Command block 6

```sh
cat README.md && cat docs/*
```

## Command block 7

```sh
for path in /AGENTS.md /home/AGENTS.md /home/student/AGENTS.md; do if [ -f "$path" ]; then cat "$path"; fi; done; go version; command -v chromium || command -v chromium-browser || command -v google-chrome
```

## Command block 8

```sh
cat internal/security/url.go internal/config/config.go internal/sessions/service.go internal/api/api.go
```

## Command block 9

```sh
cat internal/sessions/service_test.go internal/api/api_test.go internal/config/config_test.go
```

## Command block 10

```sh
cat web/public/index.html web/public/app.js web/public/styles.css web/embed.go
```

## Command block 11

```sh
ls -d /usr/local/go /opt/* /home/student/.cache/* /usr/bin/*chrom* /usr/bin/go* 2>/dev/null; command -v node; command -v npm; command -v docker; command -v apt-get; id; cat /etc/os-release
```

## Command block 12

```sh
/usr/bin/go version; /usr/bin/google-chrome --version; ls -l /usr/bin/go /usr/bin/gofmt /usr/bin/chromium-browser; print -r -- $PATH; /usr/bin/go test ./...
```

## Command block 13

```sh
cat web/public/index.html web/public/app.js && cat internal/config/config_test.go && cat internal/api/api_test.go
```

## Command block 14

```sh
ls -l /usr/bin/bwrap /usr/bin/unshare /usr/bin/socat /usr/bin/node* /usr/bin/python3 /usr/bin/curl 2>/dev/null; /usr/bin/timeout 5 /usr/bin/google-chrome --version; /usr/bin/go env GOPATH GOTOOLCHAIN; cat /proc/sys/kernel/unprivileged_userns_clone; cat /proc/sys/kernel/apparmor_restrict_unprivileged_userns; /usr/bin/unshare --user --map-root-user --net /bin/true
```

## Command block 15

```sh
/usr/bin/ls -l /usr/bin/bwrap /usr/bin/unshare /usr/bin/socat /usr/bin/python3 /usr/bin/curl /usr/sbin/ip /usr/sbin/capsh; /usr/bin/unshare --user --map-current-user --net --keep-caps /bin/sh -c 'id; /usr/sbin/ip link set lo up; /usr/sbin/ip addr show lo'; /usr/bin/go list -m -versions github.com/chromedp/chromedp; /usr/bin/go list -m -versions github.com/coder/websocket
```

## Command block 16

```sh
/usr/bin/bwrap --unshare-user --unshare-net --unshare-pid --die-with-parent --ro-bind /usr /usr --symlink usr/bin /bin --symlink usr/sbin /sbin --symlink usr/lib /lib --symlink usr/lib64 /lib64 --ro-bind /etc /etc --proc /proc --dev /dev --tmpfs /tmp /bin/sh -c 'id; ip addr show lo; google-chrome --headless --disable-gpu --no-first-run --dump-dom about:blank'
```

## Command block 17

```sh
GOTOOLCHAIN=go1.26.0 /usr/bin/go version
```

## Command block 18

```sh
/usr/bin/bwrap --unshare-user --unshare-net --unshare-pid --die-with-parent --ro-bind /usr /usr --symlink usr/bin /bin --symlink usr/sbin /sbin --symlink usr/lib /lib --symlink usr/lib64 /lib64 --ro-bind /etc /etc --ro-bind /opt/google /opt/google --proc /proc --dev /dev --tmpfs /tmp --setenv HOME /tmp --setenv PATH /usr/bin:/bin /usr/bin/timeout 10 /opt/google/chrome/chrome --headless --disable-gpu --no-first-run --disable-dev-shm-usage --dump-dom about:blank
```

## Command block 19

```sh
GOTOOLCHAIN=go1.26.0 /usr/bin/go get github.com/chromedp/chromedp@v0.16.0 github.com/coder/websocket@v1.8.15
```

## Command block 20

```sh
/usr/bin/curl -fsSL --max-time 20 https://go.dev/VERSION?m=text; /usr/bin/curl -fsSL --max-time 20 https://proxy.golang.org/github.com/chromedp/chromedp/@v/v0.16.0.mod; /usr/bin/curl -fsSL --max-time 20 https://proxy.golang.org/github.com/coder/websocket/@v/v1.8.15.mod
```

## Command block 21

```sh
mkdir -p internal/egress internal/worker
```

## Command block 22

```sh
python3 - <<'PY'
p='internal/security/url.go'
s=open(p).read(); a=s.index('func (v *Validator) Resolve'); b=s.index('\nfunc validHostname', a)
block=s[a:b].replace('return "", ', 'return "", nil, ')
block=block.replace('host := strings.ToLower(u.Hostname())', 'host := strings.ToLower(u.Hostname())\n\tvar addresses []netip.Addr')
block=block.replace('host = addr.String()', 'addresses = []netip.Addr{addr.Unmap()}\n\t\thost = addr.String()')
block=block.replace('addresses, err := v.resolver.LookupNetIP', 'addresses, err = v.resolver.LookupNetIP')
block=block.replace('return u.String(), nil', 'return u.String(), addresses, nil')
s=s[:a]+block+s[b:]
s += '''
// DialContext enforces the same policy for every outbound TCP connection.
// Only the egress service calls this method; ambient HTTP proxies are not used.
func (v *Validator) DialContext(ctx context.Context, network, address string) (net.Conn, error) {
 host, port, err := net.SplitHostPort(address)
 if err != nil { return nil, ErrInvalidURL }
 scheme := "http"
 if port == "443" { scheme = "https" } else if port != "80" { return nil, ErrInvalidURL }
 _, addresses, err := v.Resolve(ctx, scheme+"://"+net.JoinHostPort(host, port))
 if err != nil { return nil, err }
 dialer := net.Dialer{Timeout: 10*time.Second, KeepAlive: 30*time.Second}
 var last error
 for _, address := range addresses {
   conn, err := dialer.DialContext(ctx, "tcp", net.JoinHostPort(address.String(), port))
   if err == nil { return conn, nil }; last = err
 }
 return nil, last
}
'''
open(p,'w').write(s)
PY
```

## Command block 23

```sh
cat > internal/egress/proxy.go <<'EOF'
// Package egress provides the only network exit from a browser sandbox.
// It is a local security boundary, not geographic routing infrastructure.
package egress

import (
 "context"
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
 validator *security.Validator
 transport *http.Transport
 server *http.Server
 mu sync.Mutex
 connections map[net.Conn]struct{}
 slots chan struct{}
}

func Start(ctx context.Context, socket string, validator *security.Validator) (*Proxy, error) {
 listener, err := net.Listen("unix", socket)
 if err != nil { return nil, err }
 p := &Proxy{validator: validator, connections: make(map[net.Conn]struct{}), slots: make(chan struct{}, 64)}
 p.transport = &http.Transport{DialContext: validator.DialContext, MaxIdleConns: 32, MaxIdleConnsPerHost: 6, MaxConnsPerHost: 16, IdleConnTimeout: 30*time.Second, ResponseHeaderTimeout: 20*time.Second, DisableCompression: true}
 p.server = &http.Server{Handler: p, ReadHeaderTimeout: 5*time.Second, IdleTimeout: 30*time.Second, MaxHeaderBytes: 32<<10, BaseContext: func(net.Listener) context.Context { return ctx }, ConnState: func(c net.Conn, state http.ConnState) {
   p.mu.Lock(); defer p.mu.Unlock()
   if state == http.StateNew { p.connections[c] = struct{}{} }
   if state == http.StateClosed { delete(p.connections, c) }
 }}
 go p.server.Serve(listener)
 return p, nil
}

func (p *Proxy) Close() {
 _ = p.server.Close()
 p.transport.CloseIdleConnections()
 p.mu.Lock(); defer p.mu.Unlock()
 for c := range p.connections { _ = c.Close() }
}

func (p *Proxy) ServeHTTP(w http.ResponseWriter, r *http.Request) {
 select { case p.slots <- struct{}{}: defer func(){ <-p.slots }(); default: http.Error(w, "egress busy", 503); return }
 if r.Method == http.MethodConnect { p.connect(w, r); return }
 if r.URL.Scheme != "http" || r.Host != r.URL.Host || r.Header.Get("Upgrade") != "" {
   http.Error(w, "unsupported destination", 403); return
 }
 normalized, err := p.validator.Validate(r.Context(), r.URL.String())
 if err != nil { http.Error(w, "destination blocked", 403); return }
 target, _ := url.Parse(normalized)
 request := r.Clone(r.Context()); request.URL = target; request.Host = target.Host; request.RequestURI = ""
 stripHopHeaders(request.Header)
 response, err := p.transport.RoundTrip(request)
 if err != nil { http.Error(w, "destination unavailable or blocked", 502); return }
 defer response.Body.Close()
 stripHopHeaders(response.Header)
 for key, values := range response.Header { for _, value := range values { w.Header().Add(key, value) } }
 w.WriteHeader(response.StatusCode)
 _, _ = io.Copy(w, response.Body)
}

func (p *Proxy) connect(w http.ResponseWriter, r *http.Request) {
 host, port, err := net.SplitHostPort(r.Host)
 if err != nil || port != "443" || r.URL.Host != r.Host || strings.ContainsAny(host, "/@\\") { http.Error(w, "destination blocked", 403); return }
 upstream, err := p.validator.DialContext(r.Context(), "tcp", r.Host)
 if err != nil { http.Error(w, "destination unavailable or blocked", 403); return }
 defer upstream.Close()
 client, buffered, err := w.(http.Hijacker).Hijack()
 if err != nil { return }
 defer func(){ _ = client.Close(); p.mu.Lock(); delete(p.connections, client); p.mu.Unlock() }()
 // Clear HTTP deadlines for the tunnel. Session cleanup closes all live sockets.
 _ = client.SetDeadline(time.Time{})
 if _, err := buffered.WriteString("HTTP/1.1 200 Connection Established\r\n\r\n"); err != nil { return }
 if err := buffered.Flush(); err != nil { return }
 done := make(chan struct{})
 go func(){ _, _ = io.Copy(upstream, buffered); _ = upstream.Close(); close(done) }()
 _, _ = io.Copy(client, upstream)
 _ = client.Close()
 <-done
}

func stripHopHeaders(header http.Header) {
 for _, name := range strings.Split(header.Get("Connection"), ",") { header.Del(strings.TrimSpace(name)) }
 for _, name := range []string{"Connection", "Proxy-Connection", "Proxy-Authorization", "Proxy-Authenticate", "Keep-Alive", "TE", "Trailer", "Transfer-Encoding", "Upgrade"} { header.Del(name) }
}
EOF
cat > internal/browser/control.go <<'EOF'
package browser

import (
 "context"
 "errors"
 "math"
)

const Width = 1280
const Height = 800

// Worker can later launch a browser on a remote worker without changing the API.
type Worker interface { Open(context.Context, Request) (Handle, error) }
type Handle interface {
 Frame(context.Context) (Frame, error)
 Control(context.Context, Command) error
 Done() <-chan struct{}
 Close() error
}

type State struct {
 URL string `json:"url"`
 Title string `json:"title"`
 Loading bool `json:"loading"`
 Error string `json:"error,omitempty"`
}
type Frame struct {
 Image []byte `json:"image"`
 State State `json:"state"`
}
type Command struct {
 Type string `json:"type"`
 URL string `json:"url,omitempty"`
 X float64 `json:"x,omitempty"`
 Y float64 `json:"y,omitempty"`
 DeltaX float64 `json:"delta_x,omitempty"`
 DeltaY float64 `json:"delta_y,omitempty"`
 Button string `json:"button,omitempty"`
 Key string `json:"key,omitempty"`
 Code string `json:"code,omitempty"`
 Text string `json:"text,omitempty"`
 Modifiers int64 `json:"modifiers,omitempty"`
}
var ErrCommand = errors.New("unsupported or invalid browser command")

func (c Command) Validate() error {
 finite := func(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }
 if c.Modifiers < 0 || c.Modifiers > 15 { return ErrCommand }
 switch c.Type {
 case "navigate":
   if len(c.URL) == 0 || len(c.URL) > 2048 { return ErrCommand }
 case "back", "forward", "reload":
 case "mousemove", "mousedown", "mouseup", "scroll":
   if !finite(c.X) || !finite(c.Y) || c.X < 0 || c.X >= Width || c.Y < 0 || c.Y >= Height || !finite(c.DeltaX) || !finite(c.DeltaY) || math.Abs(c.DeltaX) > 2000 || math.Abs(c.DeltaY) > 2000 { return ErrCommand }
   if c.Button != "" && c.Button != "left" && c.Button != "middle" && c.Button != "right" { return ErrCommand }
 case "keydown", "keyup":
   if len(c.Key) == 0 || len(c.Key) > 64 || len(c.Code) > 64 { return ErrCommand }
 case "text":
   if len(c.Text) == 0 || len(c.Text) > 2048 { return ErrCommand }
 default: return ErrCommand
 }
 return nil
}
EOF
```

## Command block 24

```sh
cat > internal/sessions/service.go <<'EOF'
// Package sessions owns session identity, authorization, capacity and cleanup.
package sessions

import (
 "context"
 "crypto/rand"
 "crypto/sha256"
 "crypto/subtle"
 "encoding/hex"
 "errors"
 "strings"
 "sync"
 "time"

 "global-browser/internal/browser"
 "global-browser/internal/regions"
)

var (
 ErrRegion = errors.New("select an enabled region from the available regions")
 ErrCapacity = errors.New("all browser slots are in use; end a session or try again later")
 ErrUnavailable = errors.New("session is unavailable or its access token is invalid")
 ErrConnected = errors.New("this session already has a connected controller")
)
type URLValidator interface { Validate(context.Context, string) (string, error) }
type Options struct { Timeout, DisconnectTimeout time.Duration; MaxSessions int }
type Service struct {
 regions *regions.Registry
 validator URLValidator
 worker browser.Worker
 options Options
 ctx context.Context
 cancel context.CancelFunc
 mu sync.Mutex
 entries map[string]*Entry
 pending int
 wg sync.WaitGroup
}
// Entry is a lease for the authenticated controller. Metadata is immutable.
type Entry struct {
 Session browser.Session
 Handle browser.Handle
 tokenHash [32]byte
 done chan struct{}
 cancel context.CancelFunc
 connected bool
 disconnectedAt time.Time
 reason string // protected by Service.mu
}
func (e *Entry) Done() <-chan struct{} { return e.done }

func New(registry *regions.Registry, validator URLValidator, worker browser.Worker, options ...Options) *Service {
 opts := Options{Timeout: 15*time.Minute, DisconnectTimeout: time.Minute, MaxSessions: 4}
 if len(options) > 0 { opts = options[0] }
 if opts.Timeout <= 0 || opts.DisconnectTimeout <= 0 || opts.MaxSessions <= 0 { panic("invalid session options") }
 ctx, cancel := context.WithCancel(context.Background())
 return &Service{regions: registry, validator: validator, worker: worker, options: opts, ctx: ctx, cancel: cancel, entries: make(map[string]*Entry)}
}

func (s *Service) Create(ctx context.Context, rawURL, code string) (browser.Session, error) {
 region, ok := s.regions.Enabled(strings.ToUpper(strings.TrimSpace(code)))
 if !ok { return browser.Session{}, ErrRegion }
 validated, err := s.validator.Validate(ctx, rawURL)
 if err != nil { return browser.Session{}, err }
 s.mu.Lock()
 if s.ctx.Err() != nil { s.mu.Unlock(); return browser.Session{}, ErrUnavailable }
 if len(s.entries)+s.pending >= s.options.MaxSessions { s.mu.Unlock(); return browser.Session{}, ErrCapacity }
 s.pending++; s.wg.Add(1); s.mu.Unlock()
 defer func(){ s.mu.Lock(); s.pending--; s.mu.Unlock(); s.wg.Done() }()
 id, err := randomHex(16); if err != nil { return browser.Session{}, err }
 token, err := randomHex(32); if err != nil { return browser.Session{}, err }
 created := time.Now().UTC()
 life, cancel := context.WithDeadline(s.ctx, created.Add(s.options.Timeout))
 stop := context.AfterFunc(ctx, cancel)
 handle, err := s.worker.Open(life, browser.Request{URL: validated, Region: region.Code, GatewayID: region.GatewayID})
 stop()
 if err != nil { cancel(); return browser.Session{}, err }
 if ctx.Err() != nil || life.Err() != nil { cancel(); _ = handle.Close(); return browser.Session{}, ErrUnavailable }
 session := browser.Session{ID:id, URL: validated, Region:region.Code, Status:"ready", Mode:"local", CreatedAt:created, ExpiresAt:created.Add(s.options.Timeout), Width:browser.Width, Height:browser.Height, Message:"Local browsing mode — geographic routing is not active yet."}
 entry := &Entry{Session: session, Handle:handle, tokenHash:sha256.Sum256([]byte(token)), done:make(chan struct{}), cancel:cancel, disconnectedAt:time.Now()}
 s.mu.Lock()
 if s.ctx.Err() != nil { s.mu.Unlock(); cancel(); _ = handle.Close(); return browser.Session{}, ErrUnavailable }
 s.entries[id] = entry
 s.wg.Add(1)
 s.mu.Unlock()
 go s.watch(life, entry)
 session.AccessToken = token // Only returned on creation; never retained in plaintext.
 return session, nil
}

func (s *Service) watch(ctx context.Context, entry *Entry) {
 defer s.wg.Done()
 interval := min(time.Second, s.options.DisconnectTimeout/2)
 ticker := time.NewTicker(interval); defer ticker.Stop()
 for {
   select {
   case <-ctx.Done():
     reason := "expired"; if s.ctx.Err() != nil { reason = "server_stopped" }
     s.remove(entry, reason); return
   case <-entry.Handle.Done(): s.remove(entry, "crashed"); return
   case <-entry.done: return
   case <-ticker.C:
     s.mu.Lock()
     stale := !entry.connected && time.Since(entry.disconnectedAt) >= s.options.DisconnectTimeout
     s.mu.Unlock()
     if stale { s.remove(entry, "disconnected"); return }
   }
 }
}

func (s *Service) authorized(id, token string) (*Entry, error) {
 entry, ok := s.entries[id]
 hash := sha256.Sum256([]byte(token))
 if !ok || len(token) != 64 || subtle.ConstantTimeCompare(hash[:], entry.tokenHash[:]) != 1 || !time.Now().Before(entry.Session.ExpiresAt) { return nil, ErrUnavailable }
 return entry, nil
}
func (s *Service) Get(id, token string) (browser.Session, error) {
 s.mu.Lock(); defer s.mu.Unlock()
 entry, err := s.authorized(id, token); if err != nil { return browser.Session{}, err }; return entry.Session, nil
}
func (s *Service) Acquire(id, token string) (*Entry, error) {
 s.mu.Lock(); defer s.mu.Unlock()
 entry, err := s.authorized(id, token); if err != nil { return nil, err }
 if entry.connected { return nil, ErrConnected }
 entry.connected = true; return entry, nil
}
func (s *Service) Release(entry *Entry) {
 s.mu.Lock(); defer s.mu.Unlock()
 entry.connected = false; entry.disconnectedAt = time.Now()
}
func (s *Service) Reason(entry *Entry) string { s.mu.Lock(); defer s.mu.Unlock(); return entry.reason }
func (s *Service) Delete(id, token string) error {
 s.mu.Lock(); entry, err := s.authorized(id, token); s.mu.Unlock()
 if err != nil { return err }; s.remove(entry, "ended"); return nil
}
func (s *Service) remove(entry *Entry, reason string) {
 s.mu.Lock()
 if _, ok := s.entries[entry.Session.ID]; !ok { s.mu.Unlock(); return }
 entry.reason = reason
 // Keep the slot occupied until the browser process has actually stopped.
 select { case <-entry.done: s.mu.Unlock(); return; default: close(entry.done) }
 s.mu.Unlock()
 entry.cancel(); _ = entry.Handle.Close()
 s.mu.Lock(); delete(s.entries, entry.Session.ID); s.mu.Unlock()
}
func (s *Service) Control(ctx context.Context, entry *Entry, command browser.Command) error {
 if err := command.Validate(); err != nil { return err }
 select { case <-entry.done: return ErrUnavailable; default: }
 if command.Type == "navigate" {
   validated, err := s.validator.Validate(ctx, command.URL); if err != nil { return err }; command.URL = validated
 }
 return entry.Handle.Control(ctx, command)
}
func (s *Service) Close() {
 s.mu.Lock(); s.cancel(); s.mu.Unlock()
 s.wg.Wait()
}
func randomHex(size int) (string, error) { data := make([]byte,size); if _,err:=rand.Read(data);err!=nil{return "",err};return hex.EncodeToString(data),nil }
EOF
python3 - <<'PY'
p='internal/browser/browser.go';s=open(p).read().replace('// Package browser defines the worker boundary. Only Mock is implemented in Phase 1.','// Package browser defines the transport-independent browser worker boundary.')
s=s.replace('Message   string    `json:"message"`','Message   string    `json:"message"`\n\tAccessToken string `json:"access_token,omitempty"`\n\tExpiresAt time.Time `json:"expires_at"`\n\tWidth int `json:"width"`\n\tHeight int `json:"height"`')
open(p,'w').write(s)
PY
cat > internal/browser/mock.go <<'EOF'
package browser

import (
 "context"
 "sync"
)

// Open preserves a network-free worker for deterministic service/API tests.
func (Mock) Open(ctx context.Context, request Request) (Handle, error) {
 if err := ctx.Err(); err != nil { return nil, err }
 return &mockHandle{url:request.URL, done:make(chan struct{})}, nil
}
type mockHandle struct { url string; done chan struct{}; once sync.Once }
func (m *mockHandle) Frame(context.Context) (Frame, error) { return Frame{State:State{URL:m.url}}, nil }
func (m *mockHandle) Control(_ context.Context, c Command) error { return c.Validate() }
func (m *mockHandle) Done() <-chan struct{} { return m.done }
func (m *mockHandle) Close() error { m.once.Do(func(){close(m.done)}); return nil }
EOF
python3 - <<'PY'
p='internal/sessions/service_test.go';s=open(p).read().replace('func (p *providerSpy) Create(_ context.Context, req browser.Request) (browser.Session, error)', 'func (p *providerSpy) Open(ctx context.Context, req browser.Request) (browser.Handle, error)').replace('return browser.Session{}, nil', 'return (browser.Mock{}).Open(ctx, req)');s=s.replace('s := New(r, validatorStub{}, p)', 's := New(r, validatorStub{}, p)\n\tt.Cleanup(s.Close)').replace('s := New(r, validatorStub{err: tc.validationError}, p)', 's := New(r, validatorStub{err: tc.validationError}, p)\n\t\tt.Cleanup(s.Close)');open(p,'w').write(s)
p='internal/api/api_test.go';s=open(p).read().replace('return New(r, s, "US")','t.Cleanup(s.Close)\n\treturn New(r, s, "US")').replace('session.Mode != "mock"','session.Mode != "local"').replace('session.Status != "mock_ready"','session.Status != "ready"');open(p,'w').write(s)
PY
```

## Command block 25

```sh
/usr/bin/go env GOVERSION; /usr/bin/curl -fsSL --max-time 20 'https://go.dev/VERSION?m=text'; rg 'func \(|func New|WithNewBrowserContext|WithBrowserOption' /home/student/go/pkg/mod/github.com/chromedp/chromedp@v0.16.0/chromedp.go | head -35; rg -n 'func \(.*\) Do|func Dispatch|func Insert|type Mouse|type Modifier' /home/student/go/pkg/mod/github.com/chromedp/cdproto@*/input/input.go | head -35
```

## Command block 26

```sh
python3 - <<'PY'
p='go.mod';s=open(p).read().replace('go 1.26\n','go 1.26.0\n');open(p,'w').write(s)
PY
rg -n 'func \(.*\) Do|func Dispatch|func Insert|type Mouse|type Modifier' /home/student/go/pkg/mod/github.com/chromedp/cdproto@*/input/input.go | head -35
rg -n 'WithNewBrowserContext|func NewContext|func Cancel' /home/student/go/pkg/mod/github.com/chromedp/chromedp@v0.16.0/chromedp.go
/usr/bin/curl -fsSL --max-time 20 'https://go.dev/VERSION?m=text'
```

## Command block 27

```sh
cat > internal/worker/local.go <<'EOF'
// Package worker implements a local Chromium worker behind a private Unix-socket
// protocol. Chromium and its controller run inside a per-session Linux sandbox.
package worker

import (
 "bytes"
 "context"
 "encoding/json"
 "errors"
 "fmt"
 "io"
 "net"
 "net/http"
 "os"
 "os/exec"
 "path/filepath"
 "runtime"
 "strings"
 "sync"
 "time"

 "global-browser/internal/browser"
 "global-browser/internal/egress"
 "global-browser/internal/security"
)

var ErrLaunch = errors.New("could not start isolated Chromium; check BROWSER_PATH, bubblewrap and user namespaces")
var ErrNavigation = errors.New("navigation failed; the website may be unavailable or blocked")

type Local struct {
 validator *security.Validator
 executable, chrome, sandbox string
 navigationTimeout time.Duration
}
func NewLocal(validator *security.Validator, chrome string, navigationTimeout time.Duration) (*Local, error) {
 if runtime.GOOS != "linux" { return nil, fmt.Errorf("local Chromium workers require Linux and bubblewrap") }
 if os.Getuid() == 0 { return nil, fmt.Errorf("run the server as an unprivileged user so Chromium's sandbox stays enabled") }
 sandbox, err := exec.LookPath("bwrap"); if err != nil { return nil, ErrLaunch }
 if chrome == "" {
   for _, candidate := range []string{"chromium", "google-chrome-stable", "google-chrome", "chromium-browser"} {
     if path, err := exec.LookPath(candidate); err == nil { chrome = path; break }
   }
 }
 chrome, err = filepath.EvalSymlinks(chrome)
 if err != nil || (!strings.HasPrefix(chrome, "/usr/") && !strings.HasPrefix(chrome, "/opt/")) { return nil, fmt.Errorf("BROWSER_PATH must identify Chromium/Chrome installed under /usr or /opt") }
 executable, err := os.Executable(); if err != nil { return nil, err }
 return &Local{validator:validator, executable:executable, chrome:chrome, sandbox:sandbox, navigationTimeout:navigationTimeout}, nil
}

func (l *Local) Open(ctx context.Context, request browser.Request) (browser.Handle, error) {
 dir, err := os.MkdirTemp("", "global-browser-"); if err != nil { return nil, err }
 life, cancel := context.WithCancel(ctx)
 proxy, err := egress.Start(life, filepath.Join(dir,"egress.sock"), l.validator)
 if err != nil { cancel(); os.RemoveAll(dir); return nil, err }
 args := []string{"--unshare-all", "--die-with-parent", "--new-session", "--clearenv", "--setenv", "PATH", "/usr/bin:/bin", "--setenv", "HOME", "/tmp", "--setenv", "LANG", "C.UTF-8", "--ro-bind", "/usr", "/usr", "--symlink", "usr/bin", "/bin", "--symlink", "usr/sbin", "/sbin", "--ro-bind-try", "/lib", "/lib", "--ro-bind-try", "/lib64", "/lib64", "--proc", "/proc", "--dev", "/dev", "--tmpfs", "/tmp"}
 for _, path := range []string{"/etc/ld.so.cache", "/etc/fonts", "/etc/ssl/certs", "/etc/passwd", "/etc/group"} { args = append(args, "--ro-bind-try", path, path) }
 if strings.HasPrefix(l.chrome, "/opt/") { path := filepath.Dir(l.chrome); args = append(args, "--ro-bind", path, path) }
 args = append(args, "--bind", dir, "/run/worker", "--ro-bind", l.executable, "/app/worker", "--chdir", "/tmp", "/app/worker", "--browser-worker", l.chrome, l.navigationTimeout.String())
 cmd := exec.CommandContext(life, l.sandbox, args...)
 // The worker gets no parent secrets. Browser output may contain visited URLs;
 // return a stable launch error rather than forwarding it into API logs.
 cmd.Env = []string{"PATH=/usr/bin:/bin"}
 h := &localHandle{dir:dir, cancel:cancel, proxy:proxy, done:make(chan struct{})}
 transport := &http.Transport{DialContext:func(ctx context.Context, _, _ string)(net.Conn,error){ return (&net.Dialer{}).DialContext(ctx,"unix",filepath.Join(dir,"control.sock")) }}
 h.client = &http.Client{Transport:transport, Timeout:l.navigationTimeout+5*time.Second}
 if err := cmd.Start(); err != nil { h.cleanup(); return nil, ErrLaunch }
 go func(){ _ = cmd.Wait(); close(h.done) }()
 startup, stop := context.WithTimeout(life, 25*time.Second); defer stop()
 ticker := time.NewTicker(100*time.Millisecond); defer ticker.Stop()
 for {
   err = h.call(startup, "/ready", nil, nil)
   if err == nil { break }
   select { case <-h.done: _ = h.Close(); return nil, ErrLaunch; case <-startup.Done(): _ = h.Close(); return nil, ErrLaunch; case <-ticker.C: }
 }
 if err := h.Control(ctx, browser.Command{Type:"navigate", URL:request.URL}); err != nil { _ = h.Close(); return nil, err }
 return h, nil
}

type localHandle struct {
 dir string
 cancel context.CancelFunc
 proxy *egress.Proxy
 client *http.Client
 done chan struct{}
 once sync.Once
}
func (h *localHandle) call(ctx context.Context, path string, payload any, result any) error {
 var body io.Reader
 method := http.MethodGet
 if payload != nil { data, err := json.Marshal(payload); if err != nil{return err}; body = bytes.NewReader(data); method = http.MethodPost }
 req, err := http.NewRequestWithContext(ctx, method, "http://worker"+path, body); if err != nil { return err }
 response, err := h.client.Do(req); if err != nil { return err }; defer response.Body.Close()
 if response.StatusCode != 200 { return ErrNavigation }
 if result != nil { return json.NewDecoder(io.LimitReader(response.Body, 8<<20)).Decode(result) }
 _, _ = io.Copy(io.Discard, response.Body); return nil
}
func (h *localHandle) Frame(ctx context.Context) (browser.Frame, error) { var frame browser.Frame; err := h.call(ctx,"/frame",nil,&frame); return frame,err }
func (h *localHandle) Control(ctx context.Context, command browser.Command) error { return h.call(ctx,"/control",command,nil) }
func (h *localHandle) Done() <-chan struct{} { return h.done }
func (h *localHandle) cleanup() { h.cancel(); h.proxy.Close(); if h.client != nil { h.client.CloseIdleConnections() }; _ = os.RemoveAll(h.dir) }
func (h *localHandle) Close() error { h.once.Do(func(){ h.cancel(); <-h.done; h.cleanup() }); return nil }
EOF
```

## Command block 28

```sh
cat > internal/worker/chromium.go <<'EOF'
package worker

import (
 "context"
 "encoding/json"
 "errors"
 "io"
 "net"
 "net/http"
 "os"
 "os/signal"
 "strings"
 "sync"
 "syscall"
 "time"
 "unicode/utf8"

 "global-browser/internal/browser"

 cd "github.com/chromedp/cdproto/browser"
 "github.com/chromedp/cdproto/cdp"
 "github.com/chromedp/cdproto/emulation"
 "github.com/chromedp/cdproto/fetch"
 "github.com/chromedp/cdproto/input"
 "github.com/chromedp/cdproto/network"
 "github.com/chromedp/cdproto/page"
 "github.com/chromedp/cdproto/target"
 "github.com/chromedp/chromedp"
)

// Run is called only by the re-executed server inside bubblewrap. No TCP control
// endpoint leaves that network namespace; the parent uses control.sock.
func Run(chrome string, navigationTimeout time.Duration) error {
 life, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
 defer stop()
 bridge, err := net.Listen("tcp", "127.0.0.1:0"); if err != nil { return err }; defer bridge.Close()
 go serveBridge(life, bridge)
 options := []chromedp.ExecAllocatorOption{
   chromedp.ExecPath(chrome), chromedp.Headless, chromedp.NoFirstRun, chromedp.NoDefaultBrowserCheck,
   chromedp.Flag("no-sandbox", false), chromedp.Flag("disable-dev-shm-usage", true),
   chromedp.Flag("disable-background-networking", true), chromedp.Flag("disable-extensions", true),
   chromedp.Flag("disable-sync", true), chromedp.Flag("disable-quic", true),
   chromedp.Flag("force-webrtc-ip-handling-policy", "disable_non_proxied_udp"),
   chromedp.Flag("host-resolver-rules", "MAP * ~NOTFOUND"),
   chromedp.Flag("proxy-bypass-list", "<-loopback>"),
   chromedp.ProxyServer("http://"+bridge.Addr().String()),
 }
 allocator, cancelAllocator := chromedp.NewExecAllocator(life, options...); defer cancelAllocator()
 root, cancelRoot := chromedp.NewContext(allocator); defer cancelRoot()
 if err := chromedp.Run(root); err != nil { return err }
 ctx, cancel := chromedp.NewContext(root, chromedp.WithNewBrowserContext()); defer cancel()
 if err := chromedp.Run(ctx, emulation.SetDeviceMetricsOverride(browser.Width,browser.Height,1,false), network.Enable(), page.Enable(), fetch.Enable()); err != nil { return err }
 runtime := &chromium{ctx:ctx, timeout:navigationTimeout, state:browser.State{URL:"about:blank"}}
 chromedp.ListenTarget(ctx, runtime.event)
 // Downloads, new tabs and dialogs are outside this single-tab viewer's scope.
 executor := cdp.WithExecutor(ctx, chromedp.FromContext(ctx).Browser)
 if err := cd.SetDownloadBehavior(cd.SetDownloadBehaviorBehaviorDeny).WithBrowserContextID(chromedp.FromContext(ctx).BrowserContextID).Do(executor); err != nil { return err }
 chromedp.ListenBrowser(ctx, func(event any){
   if created, ok := event.(*target.EventTargetCreated); ok && created.TargetInfo.Type == "page" && created.TargetInfo.TargetID != chromedp.FromContext(ctx).Target.TargetID {
     go target.CloseTarget(created.TargetInfo.TargetID).Do(executor)
   }
 })
 listener, err := net.Listen("unix", "/run/worker/control.sock"); if err != nil { return err }
 defer listener.Close()
 mux := http.NewServeMux()
 mux.HandleFunc("GET /ready",func(w http.ResponseWriter, r *http.Request){ w.WriteHeader(200) })
 mux.HandleFunc("GET /frame",runtime.frame)
 mux.HandleFunc("POST /control",runtime.control)
 server := &http.Server{Handler:mux, ReadHeaderTimeout:3*time.Second, MaxHeaderBytes:4096}
 go server.Serve(listener)
 defer server.Close()
 select { case <-life.Done(): case <-ctx.Done(): case <-chromedp.FromContext(ctx).Browser.LostConnection: }
 return nil
}

func serveBridge(ctx context.Context, listener net.Listener) {
 for {
   conn, err := listener.Accept(); if err != nil { return }
   go func(){
     defer conn.Close()
     upstream, err := (&net.Dialer{}).DialContext(ctx,"unix","/run/worker/egress.sock"); if err != nil { return }; defer upstream.Close()
     done := make(chan struct{})
     go func(){ _,_ = io.Copy(upstream,conn); _ = upstream.Close(); close(done) }()
     _,_ = io.Copy(conn,upstream); _ = conn.Close(); <-done
   }()
 }
}

type chromium struct {
 ctx context.Context
 timeout time.Duration
 mu sync.Mutex
 commandMu sync.Mutex
 state browser.State
 mainFrame cdp.FrameID
 buttons int64
}
func (c *chromium) event(event any) {
 c.mu.Lock(); defer c.mu.Unlock()
 switch event := event.(type) {
 case *fetch.EventRequestPaused:
   // No filesystem, browser-internal or extension resources are exposed.
   allowed := strings.HasPrefix(event.Request.URL,"https://") || strings.HasPrefix(event.Request.URL,"http://")
   go func(){
     _ = chromedp.Run(c.ctx, chromedp.ActionFunc(func(ctx context.Context)error{
       if allowed { return fetch.ContinueRequest(event.RequestID).Do(ctx) }
       return fetch.FailRequest(event.RequestID,network.ErrorReasonBlockedByClient).Do(ctx)
     }))
   }()
 case *page.EventFrameNavigated:
   if event.Frame.ParentID == "" { c.mainFrame = event.Frame.ID; c.state.URL = event.Frame.URL; c.state.Error = "" }
 case *page.EventFrameStartedLoading:
   if event.FrameID == c.mainFrame { c.state.Loading = true; c.state.Error = "" }
 case *page.EventFrameStoppedLoading:
   if event.FrameID == c.mainFrame { c.state.Loading = false }
 case *network.EventLoadingFailed:
   if event.Type == network.ResourceTypeDocument && !event.Canceled { c.state.Error = "The page could not load. The destination may be unavailable or blocked."; c.state.Loading = false }
 case *page.EventJavascriptDialogOpening:
   go chromedp.Run(c.ctx, page.HandleJavaScriptDialog(false))
 }
}
func (c *chromium) frame(w http.ResponseWriter,r *http.Request) {
 ctx,cancel:=context.WithTimeout(c.ctx,5*time.Second);defer cancel()
 stop:=context.AfterFunc(r.Context(),cancel);defer stop()
 var image []byte
 var title string
 err:=chromedp.Run(ctx,chromedp.ActionFunc(func(ctx context.Context)error{var err error;image,err=page.CaptureScreenshot().WithFormat(page.CaptureScreenshotFormatJpeg).WithQuality(70).Do(ctx);return err}),chromedp.Title(&title))
 if err!=nil { http.Error(w,"frame unavailable",503);return }
 c.mu.Lock();state:=c.state;c.mu.Unlock();state.Title=title
 w.Header().Set("Content-Type","application/json")
 _=json.NewEncoder(w).Encode(browser.Frame{Image:image,State:state})
}
func (c *chromium) control(w http.ResponseWriter,r *http.Request) {
 var command browser.Command
 decoder:=json.NewDecoder(http.MaxBytesReader(w,r.Body,8192));decoder.DisallowUnknownFields()
 if err:=decoder.Decode(&command);err!=nil || command.Validate()!=nil { http.Error(w,"invalid command",400);return }
 c.commandMu.Lock();defer c.commandMu.Unlock()
 ctx,cancel:=context.WithTimeout(c.ctx,c.timeout);defer cancel()
 stop:=context.AfterFunc(r.Context(),cancel);defer stop()
 if err:=c.execute(ctx,command);err!=nil {
   // A navigation timeout must not destroy the browser context.
   if errors.Is(err,context.DeadlineExceeded) { go chromedp.Run(c.ctx,page.StopLoading()) }
   c.mu.Lock();c.state.Loading=false;c.state.Error=ErrNavigation.Error();c.mu.Unlock()
   http.Error(w,"command failed",422);return
 }
 w.WriteHeader(200)
}
func (c *chromium) execute(ctx context.Context,command browser.Command) error {
 switch command.Type {
 case "navigate":
   if !strings.HasPrefix(command.URL,"http://") && !strings.HasPrefix(command.URL,"https://") { return browser.ErrCommand }
   c.mu.Lock();c.state.Loading=true;c.state.Error="";c.mu.Unlock()
   return chromedp.Run(ctx,chromedp.Navigate(command.URL))
 case "reload": return chromedp.Run(ctx,chromedp.Reload())
 case "back","forward":
   return chromedp.Run(ctx,chromedp.ActionFunc(func(ctx context.Context)error{
     index,entries,err:=page.GetNavigationHistory().Do(ctx);if err!=nil{return err}
     if command.Type=="back"{index--}else{index++}
     if index<0 || index>=int64(len(entries)){return nil}
     return page.NavigateToHistoryEntry(entries[index].ID).Do(ctx)
   }))
 case "text":return chromedp.Run(ctx,input.InsertText(command.Text))
 case "keydown","keyup":
   kind:=input.KeyDown;if command.Type=="keyup"{kind=input.KeyUp}
   event:=input.DispatchKeyEvent(kind).WithKey(command.Key).WithCode(command.Code).WithModifiers(input.Modifier(command.Modifiers)).WithWindowsVirtualKeyCode(keyCode(command.Key))
   if command.Type=="keydown" && utf8.RuneCountInString(command.Key)==1 && command.Modifiers&7==0 { event=event.WithText(command.Key) }
   return chromedp.Run(ctx,event)
 default:
   kind:=input.MouseMoved
   button:=input.None
   if command.Button!=""{button=input.MouseButton(command.Button)}
   mask:=int64(1);if button==input.Right{mask=2};if button==input.Middle{mask=4}
   if command.Type=="mousedown"{kind=input.MousePressed;c.buttons|=mask}
   if command.Type=="mouseup"{kind=input.MouseReleased;c.buttons &^=mask}
   if command.Type=="scroll"{kind=input.MouseWheel}
   event:=input.DispatchMouseEvent(kind,command.X,command.Y).WithButton(button).WithButtons(c.buttons).WithModifiers(input.Modifier(command.Modifiers))
   if kind==input.MousePressed || kind==input.MouseReleased{event=event.WithClickCount(1)}
   if kind==input.MouseWheel{event=event.WithDeltaX(command.DeltaX).WithDeltaY(command.DeltaY)}
   return chromedp.Run(ctx,event)
 }
}
func keyCode(key string) int64 {
 codes:=map[string]int64{"Backspace":8,"Tab":9,"Enter":13,"Shift":16,"Control":17,"Alt":18,"Escape":27," ":32,"PageUp":33,"PageDown":34,"End":35,"Home":36,"ArrowLeft":37,"ArrowUp":38,"ArrowRight":39,"ArrowDown":40,"Delete":46,"Meta":91}
 if code,ok:=codes[key];ok{return code}
 if len(key)==1 { ch:=strings.ToUpper(key)[0];if ch>='A' && ch<='Z' || ch>='0' && ch<='9'{return int64(ch)} }
 return 0
}
EOF
```

## Command block 29

```sh
GOTOOLCHAIN=go1.26.0 /usr/bin/go test ./internal/worker ./internal/security ./internal/sessions
```

## Command block 30

```sh
git status --short; cat go.mod; cat internal/config/config.go; cat cmd/server/main.go; cat web/public/styles.css
```

## Command block 31

```sh
git status --short; cat go.mod; cat internal/config/config.go; cat cmd/server/main.go; cat web/public/styles.css
```

## Command block 32

```sh
GOTOOLCHAIN=go1.26.0 /usr/bin/go test ./internal/worker ./internal/security ./internal/sessions
```

## Command block 33

```sh
python3 - <<'PY'
p='internal/config/config.go';s=open(p).read().replace('ShutdownTimeout time.Duration','ShutdownTimeout time.Duration\n\tSessionTimeout time.Duration\n\tDisconnectTimeout time.Duration\n\tNavigationTimeout time.Duration\n\tMaxSessions int\n\tBrowserPath string')
s=s.replace('return c, nil','''if c.SessionTimeout, err = duration("SESSION_TIMEOUT", "15m", 24*time.Hour); err != nil { return Config{}, err }
 if c.DisconnectTimeout, err = duration("DISCONNECT_TIMEOUT", "1m", 10*time.Minute); err != nil { return Config{}, err }
 if c.NavigationTimeout, err = duration("NAVIGATION_TIMEOUT", "30s", time.Minute); err != nil { return Config{}, err }
 c.MaxSessions, err = strconv.Atoi(value("MAX_SESSIONS", "4"))
 if err != nil || c.MaxSessions < 1 || c.MaxSessions > 32 { return Config{}, fmt.Errorf("MAX_SESSIONS must be between 1 and 32") }
 c.BrowserPath = os.Getenv("BROWSER_PATH")
 return c, nil''')
open(p,'w').write(s)
p='cmd/server/main.go';s=open(p).read().replace('"global-browser/internal/browser"','"global-browser/internal/worker"')
s=s.replace('logger := slog.New', '''if len(os.Args) > 1 && os.Args[1] == "--browser-worker" {
   if len(os.Args) != 4 { os.Exit(2) }
   timeout, err := time.ParseDuration(os.Args[3])
   if err != nil || timeout <= 0 { os.Exit(2) }
   if err := worker.Run(os.Args[2], timeout); err != nil { os.Exit(1) }
   return
 }
 logger := slog.New''')
s=s.replace('service := sessions.New(registry, validator, browser.Mock{})','''localWorker, err := worker.NewLocal(validator, cfg.BrowserPath, cfg.NavigationTimeout)
 if err != nil { return err }
 service := sessions.New(registry, validator, localWorker, sessions.Options{Timeout:cfg.SessionTimeout, DisconnectTimeout:cfg.DisconnectTimeout, MaxSessions:cfg.MaxSessions})
 defer service.Close()''')
s=s.replace('WriteTimeout: 15 * time.Second','WriteTimeout: cfg.NavigationTimeout + 30*time.Second').replace('"mode", "mock"','"mode", "local"')
s=s.replace('logger.Info("shutting down")','logger.Info("shutting down")\n\t\tservice.Close()')
open(p,'w').write(s)
p='internal/api/api.go';s=open(p).read().replace('"global-browser/internal/sessions"','"global-browser/internal/sessions"\n "global-browser/internal/worker"')
s=s.replace('mux.HandleFunc("POST /api/sessions", a.createSession)','''mux.HandleFunc("POST /api/sessions", a.createSession)
 mux.HandleFunc("GET /api/sessions/{id}", a.getSession)
 mux.HandleFunc("DELETE /api/sessions/{id}", a.deleteSession)
 mux.HandleFunc("GET /api/sessions/{id}/ws", a.streamSession)''')
s=s.replace('"mode": "mock"','"mode": "local"').replace('a.defaultRegion, "mock"','a.defaultRegion, "local"')
a=s.index('\tif origin := r.Header.Get("Origin");');b=s.index('\n\tmediaType,',a)
s=s[:a]+''' if !sameOrigin(r, false) {
   writeError(w, http.StatusForbidden, "origin_denied", "cross-origin session creation is not allowed")
   return
 }
'''+s[b:]
s=s.replace('case errors.Is(err, sessions.ErrRegion):','''case errors.Is(err, sessions.ErrCapacity):
   writeError(w, http.StatusTooManyRequests, "session_limit", err.Error())
 case errors.Is(err, worker.ErrLaunch):
   writeError(w, http.StatusServiceUnavailable, "browser_unavailable", err.Error())
 case errors.Is(err, worker.ErrNavigation):
   writeError(w, http.StatusUnprocessableEntity, "navigation_failed", err.Error())
 case errors.Is(err, sessions.ErrRegion):''')
s=s.replace('could not create the mock session','could not create the browser session')
s += '''
func sameOrigin(r *http.Request, required bool) bool {
 origin := r.Header.Get("Origin")
 if origin == "" { return !required && r.Header.Get("Sec-Fetch-Site") != "cross-site" }
 scheme := "http"; if r.TLS != nil { scheme = "https" }
 u, err := url.Parse(origin)
 return err == nil && u.Scheme == scheme && strings.EqualFold(u.Host, r.Host) && u.User == nil && u.Path == "" && u.RawQuery == "" && u.Fragment == ""
}
func bearer(r *http.Request) string {
 value := r.Header.Get("Authorization")
 if !strings.HasPrefix(value, "Bearer ") { return "" }
 return strings.TrimPrefix(value, "Bearer ")
}
func (a *API) getSession(w http.ResponseWriter, r *http.Request) {
 session, err := a.sessions.Get(r.PathValue("id"), bearer(r))
 if err != nil { writeError(w,404,"session_unavailable",err.Error()); return }
 writeJSON(w,200,session)
}
func (a *API) deleteSession(w http.ResponseWriter, r *http.Request) {
 if !sameOrigin(r, false) { writeError(w,403,"origin_denied","cross-origin requests are not allowed");return }
 if err := a.sessions.Delete(r.PathValue("id"),bearer(r)); err != nil { writeError(w,404,"session_unavailable",err.Error());return }
 w.WriteHeader(http.StatusNoContent)
}
'''
open(p,'w').write(s)
PY
cat > internal/api/stream.go <<'EOF'
package api

import (
 "context"
 "encoding/json"
 "errors"
 "net/http"
 "time"

 "global-browser/internal/browser"
 "global-browser/internal/sessions"
 "global-browser/internal/security"

 "github.com/coder/websocket"
 "github.com/coder/websocket/wsjson"
)

func (a *API) streamSession(w http.ResponseWriter, r *http.Request) {
 if !sameOrigin(r,true) { writeError(w,403,"origin_denied","a matching Origin is required");return }
 conn, err := websocket.Accept(w,r,nil); if err != nil { return }; defer conn.CloseNow()
 conn.SetReadLimit(8192)
 ctx,cancel:=context.WithCancel(r.Context());defer cancel()
 authCtx,stop:=context.WithTimeout(ctx,5*time.Second)
 var auth struct { Type string `json:"type"`; Token string `json:"token"` }
 err=wsjson.Read(authCtx,conn,&auth);stop()
 if err!=nil || auth.Type!="authenticate" { _=conn.Close(websocket.StatusPolicyViolation,"authentication required");return }
 entry,err:=a.sessions.Acquire(r.PathValue("id"),auth.Token)
 if err!=nil { _=conn.Close(websocket.StatusPolicyViolation,err.Error());return }
 defer a.sessions.Release(entry)
 if err:=writeSocket(ctx,conn,map[string]any{"type":"ready","session":entry.Session});err!=nil{return}
 acknowledgements:=make(chan struct{},1)
 commands:=make(chan browser.Command,64)
 go func(){
   defer cancel()
   for {
     _,data,err:=conn.Read(ctx);if err!=nil{return}
     var command browser.Command
     if json.Unmarshal(data,&command)!=nil{return}
     if command.Type=="ack" { select {case acknowledgements<-struct{}{}:default:};continue }
     if command.Validate()!=nil { _=writeSocket(ctx,conn,map[string]string{"type":"error","message":browser.ErrCommand.Error()});continue }
     select {case commands<-command:case <-ctx.Done():return;default: _=conn.Close(websocket.StatusPolicyViolation,"too many pending commands");return}
   }
 }()
 go func(){
   for {
     select {
     case <-ctx.Done():return
     case command:=<-commands:
       err:=a.sessions.Control(ctx,entry,command)
       if err!=nil {
         message:="The browser command failed. Check the destination and try again."
         if errors.Is(err,security.ErrBlocked)||errors.Is(err,security.ErrInvalidURL)||errors.Is(err,security.ErrDNS){message=err.Error()}
         _=writeSocket(ctx,conn,map[string]string{"type":"error","message":message})
       }
     }
   }
 }()
 frames:=time.NewTicker(250*time.Millisecond);defer frames.Stop()
 heartbeat:=time.NewTicker(15*time.Second);defer heartbeat.Stop()
 for {
   select {
   case <-ctx.Done():return
   case <-entry.Done():
     _=writeSocket(ctx,conn,map[string]string{"type":"ended","reason":a.sessions.Reason(entry)})
     return
   case <-heartbeat.C:
     pingCtx,stop:=context.WithTimeout(ctx,5*time.Second);err:=conn.Ping(pingCtx);stop();if err!=nil{return}
   case <-frames.C:
     frameCtx,stop:=context.WithTimeout(ctx,7*time.Second)
     frame,err:=entry.Handle.Frame(frameCtx);stop()
     if err!=nil { if ctx.Err()!=nil{return}; select {case <-entry.Done():continue;default:}; _=writeSocket(ctx,conn,map[string]string{"type":"error","message":"Browser display unavailable; reconnecting…"});return }
     if err:=writeSocket(ctx,conn,map[string]any{"type":"state","state":frame.State});err!=nil{return}
     writeCtx,stop:=context.WithTimeout(ctx,5*time.Second)
     err=conn.Write(writeCtx,websocket.MessageBinary,frame.Image);stop();if err!=nil{return}
     // At most one image is in flight. Slow clients do not build a frame queue.
     timer:=time.NewTimer(10*time.Second)
     select {case <-acknowledgements:timer.Stop();case <-timer.C:return;case <-ctx.Done():timer.Stop();return;case <-entry.Done():timer.Stop();_=writeSocket(ctx,conn,map[string]string{"type":"ended","reason":a.sessions.Reason(entry)});return}
   }
 }
}
func writeSocket(ctx context.Context, conn *websocket.Conn, value any) error {
 ctx,cancel:=context.WithTimeout(ctx,5*time.Second);defer cancel()
 return wsjson.Write(ctx,conn,value)
}
EOF
GOTOOLCHAIN=go1.26.0 /usr/bin/go test ./...
```

## Command block 34

```sh
cat > web/public/viewer.js <<'EOF'
// A single tab owns its temporary access token. It never appears in a URL.
export class Viewer {
  constructor(requestJSON, onEnd) {
    this.request = requestJSON;
    this.onEnd = onEnd;
    this.root = document.querySelector('#browser-view');
    this.canvas = document.querySelector('#browser-screen');
    this.context = this.canvas.getContext('2d', { alpha: false });
    this.address = document.querySelector('#browser-url');
    this.status = document.querySelector('#browser-status');
    this.fields = document.querySelector('#browser-controls');
    this.endButton = document.querySelector('#end-session');
    this.bind();
  }
  persist() {
    try {
      if (this.session) sessionStorage.setItem('global-browser-session', JSON.stringify(this.session));
      else sessionStorage.removeItem('global-browser-session');
    } catch { /* Reconnection still works until this page is reloaded. */ }
  }
  async restore() {
    try {
      const saved = JSON.parse(sessionStorage.getItem('global-browser-session'));
      if (!saved?.id || !saved?.access_token) return;
      const session = await this.request(`/api/sessions/${encodeURIComponent(saved.id)}`, { headers: { Authorization: `Bearer ${saved.access_token}` } });
      this.start({ ...session, access_token: saved.access_token });
    } catch { try { sessionStorage.removeItem('global-browser-session'); } catch {} }
  }
  start(session) {
    this.session = session;
    this.persist();
    this.stopped = false;
    this.retries = 0;
    this.root.hidden = false;
    this.canvas.width = session.width;
    this.canvas.height = session.height;
    this.address.value = session.url;
    this.context.fillStyle = '#ffffff';
    this.context.fillRect(0, 0, this.canvas.width, this.canvas.height);
    document.querySelector('#browser-region').textContent = `${session.region} · local Chromium`;
    document.querySelector('#browser-expires').textContent = `Expires ${new Date(session.expires_at).toLocaleTimeString()}`;
    this.connect();
    clearTimeout(this.expiryTimer);
    this.expiryTimer = setTimeout(() => this.finish('Session expired. Open a new browser to continue.'), Math.max(0, new Date(session.expires_at) - Date.now()));
    this.root.scrollIntoView({ behavior: 'smooth', block: 'start' });
  }
  setStatus(message, error = false) {
    this.status.textContent = message;
    this.root.classList.toggle('has-error', error);
  }
  connect() {
    if (this.stopped) return;
    this.fields.disabled = true;
    this.ready = false;
    this.setStatus(this.retries ? 'Disconnected. Reconnecting…' : 'Connecting to your browser…');
    const scheme = location.protocol === 'https:' ? 'wss:' : 'ws:';
    const socket = new WebSocket(`${scheme}//${location.host}/api/sessions/${encodeURIComponent(this.session.id)}/ws`);
    socket.binaryType = 'blob';
    this.socket = socket;
    socket.onopen = () => socket.send(JSON.stringify({ type: 'authenticate', token: this.session.access_token }));
    socket.onmessage = async (event) => {
      if (this.socket !== socket || this.stopped) return;
      if (event.data instanceof Blob) {
        try {
          const bitmap = await createImageBitmap(event.data);
          if (this.socket === socket && !this.stopped) this.context.drawImage(bitmap, 0, 0);
          bitmap.close();
          if (socket.readyState === WebSocket.OPEN) socket.send(JSON.stringify({ type: 'ack' }));
        } catch { socket.close(); }
        return;
      }
      const message = JSON.parse(event.data);
      if (message.type === 'ready') {
        this.ready = true;
        this.retries = 0;
        this.fields.disabled = false;
        this.setStatus('Connected · Click the display to type');
      } else if (message.type === 'state') {
        if (document.activeElement !== this.address) this.address.value = message.state.url;
        document.querySelector('#browser-title').textContent = message.state.title || 'Your browser';
        if (message.state.error) this.setStatus(message.state.error, true);
        else if (Date.now() > (this.errorUntil || 0)) this.setStatus(message.state.loading ? 'Loading page…' : 'Connected · Click the display to type');
      } else if (message.type === 'error') {
        this.errorUntil = Date.now() + 7000;
        this.setStatus(message.message, true);
      } else if (message.type === 'ended') {
        const messages = { expired: 'Session expired.', crashed: 'Chromium stopped unexpectedly.', ended: 'Session ended.', disconnected: 'Session closed after disconnection.', server_stopped: 'The server stopped.' };
        this.finish(`${messages[message.reason] || 'Session closed.'} Open a new browser to continue.`);
      }
    };
    socket.onclose = (event) => {
      if (this.socket !== socket || this.stopped) return;
      this.ready = false;
      this.fields.disabled = true;
      if (event.code === 1008) {
        this.finish(event.reason || 'Session unavailable. Open a new browser to continue.');
        return;
      }
      this.retries += 1;
      if (this.retries > 7) { this.finish('Connection lost. The abandoned session will close automatically.'); return; }
      this.setStatus('Disconnected. Reconnecting…', true);
      this.reconnectTimer = setTimeout(() => this.connect(), Math.min(5000, 500 * 2 ** this.retries));
    };
  }
  send(command) {
    if (!this.ready || this.socket?.readyState !== WebSocket.OPEN || this.socket.bufferedAmount > 65536) return;
    this.socket.send(JSON.stringify(command));
  }
  finish(message) {
    this.stopped = true;
    this.ready = false;
    clearTimeout(this.reconnectTimer);
    clearTimeout(this.expiryTimer);
    this.socket?.close();
    this.fields.disabled = true;
    this.session = null;
    this.persist();
    this.setStatus(message);
    this.onEnd(message);
  }
  async end() {
    if (!this.session) { this.root.hidden = true; return; }
    this.endButton.disabled = true;
    try {
      await this.request(`/api/sessions/${encodeURIComponent(this.session.id)}`, { method: 'DELETE', headers: { Authorization: `Bearer ${this.session.access_token}` } });
      this.finish('Session ended. Chromium and its temporary profile have been closed.');
    } catch (error) { this.setStatus(error.message, true); }
    finally { this.endButton.disabled = false; }
  }
  bind() {
    this.endButton.addEventListener('click', () => this.end());
    document.querySelector('#navigation-form').addEventListener('submit', (event) => {
      event.preventDefault();
      this.send({ type: 'navigate', url: this.address.value.trim() });
      this.address.blur();
      this.setStatus('Loading page…');
    });
    for (const type of ['back', 'forward', 'reload']) document.querySelector(`#browser-${type}`).addEventListener('click', () => this.send({ type }));
    const modifiers = (event) => (event.altKey ? 1 : 0) | (event.ctrlKey ? 2 : 0) | (event.metaKey ? 4 : 0) | (event.shiftKey ? 8 : 0);
    const position = (event) => {
      const rect = this.canvas.getBoundingClientRect();
      return { x: Math.min(this.canvas.width - 1, Math.max(0, (event.clientX - rect.left) * this.canvas.width / rect.width)), y: Math.min(this.canvas.height - 1, Math.max(0, (event.clientY - rect.top) * this.canvas.height / rect.height)), modifiers: modifiers(event) };
    };
    let lastMove = 0;
    this.canvas.addEventListener('pointermove', (event) => {
      if (Date.now() - lastMove < 40) return;
      lastMove = Date.now();
      this.send({ type: 'mousemove', ...position(event) });
    });
    for (const [dom, type] of [['pointerdown', 'mousedown'], ['pointerup', 'mouseup']]) this.canvas.addEventListener(dom, (event) => {
      if (event.button > 2) return;
      event.preventDefault();
      this.canvas.focus();
      if (dom === 'pointerdown') this.canvas.setPointerCapture(event.pointerId);
      this.send({ type, ...position(event), button: ['left', 'middle', 'right'][event.button] });
    });
    this.canvas.addEventListener('contextmenu', (event) => event.preventDefault());
    this.canvas.addEventListener('wheel', (event) => {
      event.preventDefault();
      const scale = event.deltaMode === 1 ? 16 : event.deltaMode === 2 ? 600 : 1;
      this.send({ type: 'scroll', ...position(event), delta_x: Math.max(-2000, Math.min(2000, event.deltaX * scale)), delta_y: Math.max(-2000, Math.min(2000, event.deltaY * scale)) });
    }, { passive: false });
    for (const type of ['keydown', 'keyup']) this.canvas.addEventListener(type, (event) => {
      // Escape releases keyboard focus so the rest of the page stays reachable.
      if (event.key === 'Escape') { this.canvas.blur(); return; }
      if (event.isComposing) return;
      event.preventDefault();
      this.send({ type, key: event.key, code: event.code, modifiers: modifiers(event) });
    });
    this.canvas.addEventListener('paste', (event) => {
      event.preventDefault();
      const text = event.clipboardData?.getData('text/plain');
      if (text) this.send({ type: 'text', text: text.slice(0, 512) });
    });
  }
}
EOF
python3 - <<'PY'
p='web/public/index.html';s=open(p).read().replace('PHASE 01','PHASE 03').replace('You’re in the local foundation. Sessions are simulated; geographic routing is coming in a later phase.','Local browsing mode — geographic routing is not active yet.').replace('MOCK MODE','LOCAL CHROMIUM').replace('create your first mock session','start an isolated Chromium session').replace('No remote browser is running in Phase 1','Local browsing mode — geographic routing is not active yet.')
pos=s.index('    <section class="principles"')
s=s[:pos]+'''    <section id="browser-view" class="panel browser-view" hidden aria-label="Remote browser session">
      <div class="browser-heading"><h2 id="browser-title">Your browser</h2><span id="browser-region" class="subtle"></span></div>
      <form id="navigation-form">
        <fieldset id="browser-controls" disabled>
          <button id="browser-back" type="button" aria-label="Back" title="Back">←</button>
          <button id="browser-forward" type="button" aria-label="Forward" title="Forward">→</button>
          <button id="browser-reload" type="button" aria-label="Reload" title="Reload">↻</button>
          <label class="visually-hidden" for="browser-url">Browser address</label>
          <input id="browser-url" type="url" required maxlength="2048" autocomplete="off" spellcheck="false" placeholder="https://example.com">
          <button type="submit">Go</button>
        </fieldset>
      </form>
      <div class="screen-wrap"><canvas id="browser-screen" width="1280" height="800" tabindex="0" aria-label="Remote browser display. Click to interact; press Escape to release keyboard focus."></canvas></div>
      <div class="browser-footer"><p id="browser-status" role="status" aria-live="polite">Connecting…</p><span id="browser-expires" class="subtle"></span><button id="end-session" type="button">End session</button></div>
      <p class="viewer-note">Local browsing mode — geographic routing is not active yet. Click the display to type; Escape returns keyboard focus.</p>
    </section>

'''+s[pos:];open(p,'w').write(s)
p='web/public/app.js';s=open(p).read().replace('import { suggestRegion } from "/country.js";', 'import { suggestRegion } from "/country.js";\nimport { Viewer } from "/viewer.js";')
s=s.replace('let regions = [];','''let regions = [];
const viewer = new Viewer(requestJSON, (message) => {
  fields.disabled = false;
  setStatus("Closed", "Your session has ended", message);
});''').replace('}, 15000)', '}, 95000)')
s=s.replace('setTimeout(() => controller.abort(), 15000)','setTimeout(() => controller.abort(), 95000)').replace('const data = await response.json();','const data = response.status === 204 ? null : await response.json();')
s=s.replace('fields.disabled = false;\n  } catch (error)', 'fields.disabled = false;\n    await viewer.restore();\n    if (viewer.session) fields.disabled = true;\n  } catch (error)')
s=s.replace('Region selected manually. Routing is simulated in Phase 1.','Region selected manually. Geographic routing is not active yet.').replace('if (fields.disabled) return;', 'if (fields.disabled || viewer.session) return;').replace('Validating the URL and its DNS addresses before creating a mock session.','Checking the destination and starting your isolated Chromium browser.').replace('// Render untrusted URL text safely; never open or embed the supplied website.','// Destination content is streamed as pixels; it never runs inside this page.').replace(' · simulated',' · local browsing').replace('setStatus("Mock ready", "Your mock session is ready", session.message);','setStatus("Ready", "Your browser is ready", session.message);\n    viewer.start(session);').replace('fields.disabled = false;\n    button.textContent', 'fields.disabled = Boolean(viewer.session);\n    button.textContent')
open(p,'w').write(s)
p='web/embed.go';s=open(p).read().replace('"/country.js": "country.js",','"/country.js": "country.js", "/viewer.js": "viewer.js",');open(p,'w').write(s)
PY
cat >> web/public/styles.css <<'EOF'
.browser-view { margin-top: 28px; scroll-margin-top: 20px; }
.browser-heading, .browser-footer { display: flex; align-items: center; gap: 16px; padding: 16px 20px; }
.browser-heading h2 { font-size: 14px; margin: 0; flex: 1; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
#navigation-form { padding: 12px; border-block: 1px solid var(--line); background: var(--soft); }
#browser-controls { display: flex; gap: 8px; align-items: center; }
#browser-controls button { width: auto; min-width: 38px; height: 40px; padding: 8px 12px; }
#browser-url { flex: 1; min-width: 0; height: 40px; background: white; }
.screen-wrap { background: #e4e9e4; line-height: 0; }
#browser-screen { display: block; width: 100%; height: auto; touch-action: none; }
#browser-screen:focus-visible { outline: 3px solid #8bbda0; outline-offset: -3px; }
.browser-footer { flex-wrap: wrap; border-top: 1px solid var(--line); }
#browser-status { flex: 1; font-size: 12px; margin: 0; line-height: 1.6; min-width: 170px; }
#end-session { width: auto; background: #f4eae4; color: #833b27; padding: 10px 14px; }
.viewer-note { margin: 0; padding: 0 20px 16px; font-size: 11px; color: var(--muted); line-height: 1.7; }
button:disabled { opacity: .5; cursor: default; }
.visually-hidden { position: absolute; width: 1px; height: 1px; padding: 0; overflow: hidden; clip-path: inset(50%); white-space: nowrap; }
@media(max-width:540px) { #browser-controls { gap: 4px; } #browser-controls button { min-width: 28px; padding: 6px; } .browser-heading,.browser-footer { padding: 12px; } #browser-expires { display: none; } }
EOF
```

## Command block 35

```sh
python3 - <<'PY'
p='internal/api/stream.go';s=open(p).read().replace(' "global-browser/internal/sessions"\n','');open(p,'w').write(s)
p='internal/sessions/service.go';s=open(p).read().replace('return entry, nil\n}\nfunc (s *Service) Get', 'select { case <-entry.done: return nil, ErrUnavailable; default: }\n return entry, nil\n}\nfunc (s *Service) Get').replace('entry.reason = reason\n // Keep', '// Keep').replace('default: close(entry.done) }','default: entry.reason = reason; close(entry.done) }');open(p,'w').write(s)
PY
/usr/bin/gofmt -w cmd internal web
GOTOOLCHAIN=go1.26.0 /usr/bin/go mod tidy
GOTOOLCHAIN=go1.26.0 /usr/bin/go test ./...
GOTOOLCHAIN=go1.26.0 /usr/bin/go build -o /tmp/global-browser-server ./cmd/server
```

## Command block 36

```sh
/usr/bin/curl -fsSL --max-time 20 'https://go.dev/VERSION?m=text'; /usr/bin/ls /home/student/go/pkg/mod/golang.org/toolchain*; /usr/bin/docker info --format '{{.ServerVersion}}'; python3 - <<'PY'
import importlib.util
for x in ['playwright','websocket','websockets','PIL']:
 print(x, bool(importlib.util.find_spec(x)))
PY
```

## Command block 37

```sh
cat > internal/sessions/lifecycle_test.go <<'EOF'
package sessions

import (
 "context"
 "errors"
 "sync"
 "testing"
 "time"

 "global-browser/internal/browser"
 "global-browser/internal/regions"
)
func testService(t *testing.T, opts Options) *Service {
 t.Helper();registry,err:=regions.Load("../../configs/regions.json");if err!=nil{t.Fatal(err)}
 service:=New(registry,validatorStub{},browser.Mock{},opts);t.Cleanup(service.Close);return service
}
func TestOwnershipCapacityAndCleanup(t *testing.T) {
 service:=testService(t,Options{Timeout:time.Minute,DisconnectTimeout:time.Minute,MaxSessions:1})
 session,err:=service.Create(context.Background(),"input","US");if err!=nil{t.Fatal(err)}
 if len(session.AccessToken)!=64||session.ExpiresAt.IsZero(){t.Fatal("missing ownership token or expiry")}
 if _,err:=service.Get(session.ID,"");!errors.Is(err,ErrUnavailable){t.Fatal("unauthorized read")}
 if err:=service.Delete(session.ID,"wrong");!errors.Is(err,ErrUnavailable){t.Fatal("unauthorized deletion")}
 metadata,err:=service.Get(session.ID,session.AccessToken);if err!=nil||metadata.AccessToken!=""{t.Fatal("metadata leaked token")}
 if _,err:=service.Create(context.Background(),"input","US");!errors.Is(err,ErrCapacity){t.Fatal("capacity not enforced")}
 lease,err:=service.Acquire(session.ID,session.AccessToken);if err!=nil{t.Fatal(err)}
 if _,err:=service.Acquire(session.ID,session.AccessToken);!errors.Is(err,ErrConnected){t.Fatal("duplicate controller accepted")}
 service.Release(lease)
 if _,err:=service.Acquire(session.ID,session.AccessToken);err!=nil{t.Fatal("reconnection failed")}
 if err:=service.Delete(session.ID,session.AccessToken);err!=nil{t.Fatal(err)}
 select{case <-lease.Handle.Done():default:t.Fatal("browser was not closed")}
 if service.Reason(lease)!="ended"{t.Fatal("incorrect termination reason")}
 if _,err:=service.Get(session.ID,session.AccessToken);!errors.Is(err,ErrUnavailable){t.Fatal("closed session remains readable")}
 if _,err:=service.Create(context.Background(),"input","US");err!=nil{t.Fatal("slot not released",err)}
}
func TestTimeoutAndDisconnectedSessions(t *testing.T) {
 for _,tc:=range []struct{name string;timeout,disconnect time.Duration;connect bool;reason string}{
   {"absolute expiry",40*time.Millisecond,time.Second,true,"expired"},
   {"abandoned session",time.Second,40*time.Millisecond,false,"disconnected"},
 }{t.Run(tc.name,func(t *testing.T){
   service:=testService(t,Options{Timeout:tc.timeout,DisconnectTimeout:tc.disconnect,MaxSessions:1})
   session,err:=service.Create(context.Background(),"input","US");if err!=nil{t.Fatal(err)}
   lease,err:=service.Acquire(session.ID,session.AccessToken);if err!=nil{t.Fatal(err)}
   if !tc.connect{service.Release(lease)}
   select{case <-lease.Done():case <-time.After(time.Second):t.Fatal("cleanup did not happen")}
   if service.Reason(lease)!=tc.reason{t.Fatalf("reason: %s",service.Reason(lease))}
 })}
}
func TestConcurrentCreationNeverExceedsLimit(t *testing.T) {
 service:=testService(t,Options{Timeout:time.Minute,DisconnectTimeout:time.Minute,MaxSessions:2})
 var wg sync.WaitGroup
 successes:=make(chan browser.Session,20)
 for i:=0;i<20;i++{wg.Add(1);go func(){defer wg.Done();session,err:=service.Create(context.Background(),"input","US");if err==nil{successes<-session}else if !errors.Is(err,ErrCapacity){t.Error(err)}}()}
 wg.Wait();close(successes)
 if len(successes)!=2{t.Fatalf("created %d sessions",len(successes))}
 var first,second browser.Session
 first=<-successes;second=<-successes
 if _,err:=service.Acquire(first.ID,second.AccessToken);!errors.Is(err,ErrUnavailable){t.Fatal("cross-session token accepted")}
}
EOF
cat > internal/egress/proxy_test.go <<'EOF'
package egress

import (
 "context"
 "io"
 "net"
 "net/http"
 "net/http/httptest"
 "net/netip"
 "path/filepath"
 "strings"
 "testing"
 "time"

 "global-browser/internal/security"
)
type resolver struct{ addresses []netip.Addr }
func (r resolver) LookupNetIP(context.Context,string,string)([]netip.Addr,error){return r.addresses,nil}
func TestProxyRejectsInternalAndUnsupportedDestinations(t *testing.T) {
 validator:=security.NewValidator(resolver{[]netip.Addr{netip.MustParseAddr("127.0.0.1")}},time.Second)
 proxy,err:=Start(context.Background(),filepath.Join(t.TempDir(),"egress.sock"),validator);if err!=nil{t.Fatal(err)};defer proxy.Close()
 for _,tc:=range []struct{method,url string}{
   {"GET","http://127.0.0.1/"},{"GET","http://169.254.169.254/latest/meta-data/"},{"GET","http://public.example.com/"},{"GET","file:///etc/passwd"},
   {"CONNECT","127.0.0.1:443"},{"CONNECT","[::1]:443"},{"CONNECT","example.com:22"},{"CONNECT","public.example.com:443"},
 }{t.Run(tc.method+tc.url,func(t *testing.T){
   req:=httptest.NewRequest(tc.method,tc.url,nil);w:=httptest.NewRecorder();proxy.ServeHTTP(w,req)
   if w.Code!=403{t.Fatalf("got %d for blocked destination",w.Code)}
 })}
}
func TestRedirectIsReturnedForIndependentValidation(t *testing.T) {
 upstream:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
   if r.Header.Get("Proxy-Authorization")!=""||r.Header.Get("X-Remove")!=""{t.Error("proxy header leaked")}
   http.Redirect(w,r,"http://169.254.169.254/",302)
 }));defer upstream.Close()
 validator:=security.NewValidator(resolver{[]netip.Addr{netip.MustParseAddr("93.184.215.14")}},time.Second)
 proxy,err:=Start(context.Background(),filepath.Join(t.TempDir(),"egress.sock"),validator);if err!=nil{t.Fatal(err)};defer proxy.Close()
 // The test transport points at a local fixture; production always uses the validator's pinned dialer.
 proxy.transport.DialContext=func(ctx context.Context,_,_ string)(net.Conn,error){return (&net.Dialer{}).DialContext(ctx,"tcp",strings.TrimPrefix(upstream.URL,"http://"))}
 req:=httptest.NewRequest("GET","http://public.example.com/",nil);req.Header.Set("Proxy-Authorization","secret");req.Header.Set("Connection","X-Remove");req.Header.Set("X-Remove","value")
 w:=httptest.NewRecorder();proxy.ServeHTTP(w,req)
 if w.Code!=302||w.Header().Get("Location")!="http://169.254.169.254/"{t.Fatal("redirect was followed or lost")}
 req=httptest.NewRequest("GET",w.Header().Get("Location"),nil);w=httptest.NewRecorder();proxy.ServeHTTP(w,req)
 if w.Code!=403{t.Fatal("redirect target was not blocked")}
}
func TestPrivateUnixListener(t *testing.T) {
 socket:=filepath.Join(t.TempDir(),"egress.sock")
 p,err:=Start(context.Background(),socket,security.NewValidator(resolver{},time.Second));if err!=nil{t.Fatal(err)}
 client:=http.Client{Transport:&http.Transport{DialContext:func(ctx context.Context,_,_ string)(net.Conn,error){return (&net.Dialer{}).DialContext(ctx,"unix",socket)}}}
 response,err:=client.Get("http://proxy/");if err!=nil{t.Fatal(err)};io.Copy(io.Discard,response.Body);response.Body.Close()
 if response.StatusCode!=403{t.Fatal(response.StatusCode)}
 p.Close();client.CloseIdleConnections()
 if conn,err:=net.Dial("unix",socket);err==nil{conn.Close();t.Fatal("proxy listener survived cleanup")}
}
EOF
python3 - <<'PY'
p='internal/config/config_test.go';s=open(p).read().replace('"SHUTDOWN_TIMEOUT"}', '"SHUTDOWN_TIMEOUT", "SESSION_TIMEOUT", "DISCONNECT_TIMEOUT", "NAVIGATION_TIMEOUT", "MAX_SESSIONS", "BROWSER_PATH"}').replace('"SHUTDOWN_TIMEOUT": {"0s", "61s", "invalid"},','"SHUTDOWN_TIMEOUT": {"0s", "61s", "invalid"},\n "SESSION_TIMEOUT": {"0s", "25h", "invalid"},\n "DISCONNECT_TIMEOUT": {"-1s", "11m"},\n "NAVIGATION_TIMEOUT": {"0s", "61s"},\n "MAX_SESSIONS": {"0", "33", "invalid"},');open(p,'w').write(s)
PY
/usr/bin/gofmt -w internal
GOTOOLCHAIN=go1.26.0 /usr/bin/go test ./...
```

## Command block 38

```sh
LISTEN_ADDR=127.0.0.1:18081 /tmp/global-browser-server
```

## Command block 39

```sh
python3 - <<'PY'
p='go.mod';s=open(p).read().replace('go 1.26.0\n','go 1.26.0\n\ntoolchain go1.26.8\n');open(p,'w').write(s)
PY
GOTOOLCHAIN=go1.26.8 /usr/bin/go version
```

## Command block 40

```sh
python3 - <<'PY'
import urllib.request,json,time
base='http://127.0.0.1:18081'
print(urllib.request.urlopen(base+'/api/health').read().decode())
t=time.monotonic()
r=urllib.request.Request(base+'/api/sessions',data=json.dumps({'url':'https://example.com','region':'JP'}).encode(),headers={'Content-Type':'application/json'})
try:
 with urllib.request.urlopen(r,timeout=65) as f:
  s=json.load(f)
  with open('/tmp/global-browser-smoke-session.json','w') as out: json.dump(s,out)
  print({k:v for k,v in s.items() if k!='access_token'})
except urllib.error.HTTPError as e: print(e.code,e.read().decode())
print('seconds',round(time.monotonic()-t,1))
PY
```

## Command block 41

```sh
cat > internal/api/stream_test.go <<'EOF'
package api

import (
 "context"
 "encoding/json"
 "net/http"
 "net/http/httptest"
 "strings"
 "testing"
 "time"

 "global-browser/internal/browser"
 "github.com/coder/websocket"
 "github.com/coder/websocket/wsjson"
)
func TestSessionEndpointsRequireOwnToken(t *testing.T) {
 handler:=testHandler(t)
 create:=func()browser.Session{t.Helper();w:=httptest.NewRecorder();r:=httptest.NewRequest("POST","/api/sessions",strings.NewReader(`{"url":"https://example.com","region":"US"}`));r.Header.Set("Content-Type","application/json");handler.ServeHTTP(w,r);var s browser.Session;if err:=json.Unmarshal(w.Body.Bytes(),&s);err!=nil{t.Fatal(err)};return s}
 first,second:=create(),create()
 for _,tc:=range []struct{method,token,origin string;status int}{
   {"GET","","",404},{"GET",second.AccessToken,"",404},{"DELETE",second.AccessToken,"",404},
   {"GET",first.AccessToken,"",200},{"DELETE",first.AccessToken,"https://elsewhere.example",403},{"DELETE",first.AccessToken,"",204},{"GET",first.AccessToken,"",404},
 }{
   r:=httptest.NewRequest(tc.method,"/api/sessions/"+first.ID,nil);r.Header.Set("Authorization","Bearer "+tc.token);r.Header.Set("Origin",tc.origin);w:=httptest.NewRecorder();handler.ServeHTTP(w,r)
   if w.Code!=tc.status{t.Fatalf("%s: %d %s",tc.method,w.Code,w.Body.String())}
   if strings.Contains(w.Body.String(),first.AccessToken){t.Fatal("read endpoint leaked access token")}
 }
}
func TestWebSocketAuthenticationFramesAndReconnect(t *testing.T) {
 server:=httptest.NewServer(testHandler(t));defer server.Close()
 response,err:=http.Post(server.URL+"/api/sessions","application/json",strings.NewReader(`{"url":"https://example.com","region":"US"}`));if err!=nil{t.Fatal(err)}
 var session browser.Session;err=json.NewDecoder(response.Body).Decode(&session);response.Body.Close();if err!=nil{t.Fatal(err)}
 ctx,cancel:=context.WithTimeout(context.Background(),10*time.Second);defer cancel()
 wsURL:="ws"+strings.TrimPrefix(server.URL,"http")+"/api/sessions/"+session.ID+"/ws"
 dial:=func(origin string)(*websocket.Conn,*http.Response,error){return websocket.Dial(ctx,wsURL,&websocket.DialOptions{HTTPHeader:http.Header{"Origin":[]string{origin}}})}
 if conn,resp,err:=dial("https://evil.example");err==nil{conn.CloseNow();t.Fatal("foreign origin accepted")}else if resp.StatusCode!=403{t.Fatal(resp.StatusCode)}
 wrong,_,err:=dial(server.URL);if err!=nil{t.Fatal(err)};defer wrong.CloseNow()
 wsjson.Write(ctx,wrong,map[string]string{"type":"authenticate","token":"wrong"})
 _,_,err=wrong.Read(ctx);if websocket.CloseStatus(err)!=websocket.StatusPolicyViolation{t.Fatalf("bad token accepted: %v",err)}
 conn,_,err:=dial(server.URL);if err!=nil{t.Fatal(err)};defer conn.CloseNow()
 wsjson.Write(ctx,conn,map[string]string{"type":"authenticate","token":session.AccessToken})
 var ready map[string]any;if err:=wsjson.Read(ctx,conn,&ready);err!=nil||ready["type"]!="ready"{t.Fatal("missing ready",err,ready)}
 var state map[string]any;if err:=wsjson.Read(ctx,conn,&state);err!=nil||state["type"]!="state"{t.Fatal("missing state",err)}
 typ,_,err:=conn.Read(ctx);if err!=nil||typ!=websocket.MessageBinary{t.Fatal("missing frame",err)}
 wsjson.Write(ctx,conn,map[string]string{"type":"ack"})
 wsjson.Write(ctx,conn,browser.Command{Type:"navigate",URL:"http://127.0.0.1"})
 for {
   typ,data,err:=conn.Read(ctx);if err!=nil{t.Fatal(err)}
   if typ==websocket.MessageBinary{wsjson.Write(ctx,conn,map[string]string{"type":"ack"});continue}
   var message map[string]any;json.Unmarshal(data,&message)
   if message["type"]=="error"{if !strings.Contains(message["message"].(string),"blocked"){t.Fatal(message)};break}
 }
 conn.Close(websocket.StatusNormalClosure,"reconnect")
 // The next controller can acquire the same session after disconnect processing.
 var reconnected bool
 for i:=0;i<10;i++ {
   next,_,err:=dial(server.URL);if err!=nil{t.Fatal(err)}
   wsjson.Write(ctx,next,map[string]string{"type":"authenticate","token":session.AccessToken})
   var message map[string]any;err=wsjson.Read(ctx,next,&message);next.CloseNow()
   if err==nil&&message["type"]=="ready"{reconnected=true;break}
   time.Sleep(10*time.Millisecond)
 }
 if !reconnected{t.Fatal("reconnection failed")}
}
EOF
/usr/bin/gofmt -w internal/api/stream_test.go
GOTOOLCHAIN=go1.26.8 /usr/bin/go test ./internal/api
```

## Command block 42

```sh
/usr/bin/bwrap --unshare-all --die-with-parent --new-session --clearenv --setenv PATH /usr/bin:/bin --setenv HOME /tmp --setenv LANG C.UTF-8 --ro-bind /usr /usr --symlink usr/bin /bin --symlink usr/sbin /sbin --ro-bind-try /lib /lib --ro-bind-try /lib64 /lib64 --proc /proc --dev /dev --tmpfs /tmp --ro-bind-try /etc/ld.so.cache /etc/ld.so.cache --ro-bind-try /etc/fonts /etc/fonts --ro-bind-try /etc/ssl/certs /etc/ssl/certs --ro-bind-try /etc/passwd /etc/passwd --ro-bind-try /etc/group /etc/group --ro-bind /opt/google/chrome /opt/google/chrome --ro-bind /tmp/global-browser-server /app/worker --dir /run/worker --chdir /tmp /app/worker --browser-worker /opt/google/chrome/google-chrome 30s
```

## Command block 43

```sh
python3 - <<'PY'
p='cmd/server/main.go';s=open(p).read().replace('if err := worker.Run(os.Args[2], timeout); err != nil {\n\t\t\tos.Exit(1)','if err := worker.Run(os.Args[2], timeout); err != nil {\n            fmt.Fprintln(os.Stderr, err)\n\t\t\tos.Exit(1)');open(p,'w').write(s)
PY
GOTOOLCHAIN=go1.26.8 /usr/bin/go build -o /tmp/global-browser-debug ./cmd/server
```

## Command block 44

```sh
ls -l /usr/bin/chromium /usr/bin/google-chrome-stable /opt/google/chrome/google-chrome /tmp/global-browser-debug 2>/dev/null; ps -eo pid,ppid,args | rg 'global-browser|bwrap|chrome' | tail -35
```

## Command block 45

```sh
GOTOOLCHAIN=go1.26.0 /usr/bin/go build -o /tmp/global-browser-debug ./cmd/server
```

## Command block 46

```sh
rg -n 'ErrLaunch|cmd.Env|worker.Run' internal/worker/local.go cmd/server/main.go; sed -n '125,240p' /home/student/go/pkg/mod/github.com/chromedp/chromedp@v0.16.0/allocate.go
```

## Command block 47

```sh
/usr/bin/bwrap --unshare-all --die-with-parent --new-session --clearenv --setenv PATH /usr/bin:/bin --setenv HOME /tmp --setenv LANG C.UTF-8 --ro-bind /usr /usr --symlink usr/bin /bin --symlink usr/sbin /sbin --ro-bind-try /lib /lib --ro-bind-try /lib64 /lib64 --proc /proc --dev /dev --tmpfs /tmp --ro-bind-try /etc/ld.so.cache /etc/ld.so.cache --ro-bind-try /etc/fonts /etc/fonts --ro-bind-try /etc/ssl/certs /etc/ssl/certs --ro-bind-try /etc/passwd /etc/passwd --ro-bind-try /etc/group /etc/group --ro-bind /opt/google/chrome /opt/google/chrome --ro-bind /tmp/global-browser-debug /app/worker --dir /run/worker --chdir /tmp /app/worker --browser-worker /opt/google/chrome/google-chrome 30s
```

## Command block 48

```sh
python3 - <<'PY'
p='internal/worker/local.go';s=open(p).read().replace('cmd.Env = []string{"PATH=/usr/bin:/bin"}', 'cmd.Env = []string{"PATH=/usr/bin:/bin"}\n cmd.Stderr = os.Stderr');open(p,'w').write(s)
PY
GOTOOLCHAIN=go1.26.0 /usr/bin/go build -o /tmp/global-browser-debug2 ./cmd/server
```

## Command block 49

```sh
ps -eo pid,ppid,etime,comm | rg 'go|compile|link|api.test|bwrap|worker' | tail -30
```

## Command block 50

```sh
sed -n '330,465p' /home/student/go/pkg/mod/github.com/chromedp/chromedp@v0.16.0/chromedp.go; rg -n 'func CreateTarget|WithNewWindow|WithForTab' /home/student/go/pkg/mod/github.com/chromedp/cdproto@*/target/target.go; rg -n 'func \(.*\) createTarget|WithForTab|CreateTarget' /home/student/go/pkg/mod/github.com/chromedp/chromedp@v0.16.0/*.go
```

## Command block 51

```sh
python3 - <<'PY'
p='internal/worker/chromium.go';s=open(p).read();s=s.replace('ctx, cancel := chromedp.NewContext(root, chromedp.WithNewBrowserContext())\n\tdefer cancel()', '''// This process and its temporary default context belong to exactly one
 // session; no profile or context is ever reused across sessions.
 ctx := root''');s=s.replace('.WithBrowserContextID(chromedp.FromContext(ctx).BrowserContextID)', '');open(p,'w').write(s)
PY
GOTOOLCHAIN=go1.26.0 /usr/bin/go build -o /tmp/global-browser-debug3 ./cmd/server
```

## Command block 52

```sh
GOTOOLCHAIN=go1.26.0 /usr/bin/go test ./internal/api -timeout 30s
```

## Command block 53

```sh
free -m; ps -eo pid,ppid,etime,pcpu,pmem,args | rg '/go |/compile |/link |api.test' | tail -20
```

## Command block 54

```sh
mkdir -p scripts/smoke
cat > scripts/smoke/main.go <<'EOF'
// An opt-in end-to-end check using a real local frontend browser and worker.
package main

import (
 "context"
 "fmt"
 "os"
 "time"

 "github.com/chromedp/chromedp"
)
func main(){
 base:="http://127.0.0.1:8080";if len(os.Args)>1{base=os.Args[1]}
 options:=append(chromedp.DefaultExecAllocatorOptions[:],chromedp.ExecPath("/usr/bin/google-chrome"))
 allocator,stop:=chromedp.NewExecAllocator(context.Background(),options...);defer stop()
 ctx,cancel:=chromedp.NewContext(allocator);defer cancel()
 ctx,deadline:=context.WithTimeout(ctx,2*time.Minute);defer deadline()
 var png []byte
 steps:=chromedp.Tasks{
   chromedp.Navigate(base),
   chromedp.WaitEnabled("#open-button",chromedp.ByQuery),
   chromedp.SendKeys("#url","https://example.com",chromedp.ByQuery),
   chromedp.Click("#open-button",chromedp.ByQuery),
   chromedp.Poll(`document.querySelector('#browser-title').textContent === 'Example Domain'`,nil,chromedp.WithPollingTimeout(60*time.Second)),
   chromedp.Poll(`document.querySelector('#browser-status').textContent.startsWith('Connected')`,nil),
   chromedp.ActionFunc(func(context.Context)error{fmt.Println("PASS real Chromium session and live image stream");return nil}),
   chromedp.SetValue("#browser-url","http://127.0.0.1",chromedp.ByQuery),
   chromedp.Submit("#navigation-form",chromedp.ByQuery),
   chromedp.Poll(`document.querySelector('#browser-status').textContent.includes('blocked')`,nil),
   chromedp.ActionFunc(func(context.Context)error{fmt.Println("PASS blocked internal navigation");return nil}),
   chromedp.Reload(),
   chromedp.Poll(`document.querySelector('#browser-title').textContent === 'Example Domain'`,nil,chromedp.WithPollingTimeout(15*time.Second)),
   chromedp.ActionFunc(func(context.Context)error{fmt.Println("PASS reconnect after frontend reload");return nil}),
   chromedp.CaptureScreenshot(&png),
   chromedp.ActionFunc(func(context.Context)error{return os.WriteFile("/tmp/global-browser-smoke.png",png,0600)}),
   chromedp.Click("#end-session",chromedp.ByQuery),
   chromedp.Poll(`document.querySelector('#status-badge').textContent === 'Closed'`,nil),
   chromedp.ActionFunc(func(context.Context)error{fmt.Println("PASS explicit session cleanup");return nil}),
 }
 if err:=chromedp.Run(ctx,steps);err!=nil{fmt.Fprintln(os.Stderr,"smoke test failed:",err);os.Exit(1)}
}
EOF
```

## Command block 55

```sh
LISTEN_ADDR=127.0.0.1:18082 /tmp/global-browser-debug3
```

## Command block 56

```sh
python3 - <<'PY'
import urllib.request,json,time
base='http://127.0.0.1:18082';t=time.monotonic()
r=urllib.request.Request(base+'/api/sessions',data=json.dumps({'url':'https://example.com','region':'JP'}).encode(),headers={'Content-Type':'application/json'})
try:
 with urllib.request.urlopen(r,timeout=65) as f:
  s=json.load(f)
  with open('/tmp/global-browser-smoke-session.json','w') as out: json.dump(s,out)
  print({k:v for k,v in s.items() if k!='access_token'})
except urllib.error.HTTPError as e: print(e.code,e.read().decode())
print('seconds',round(time.monotonic()-t,1))
PY
```

## Command block 57

```sh
kill -TERM 91448; /usr/bin/gofmt -w scripts/smoke; GOMAXPROCS=2 GOTOOLCHAIN=go1.26.8 /usr/bin/go build -p 1 -o /tmp/global-browser-smoke ./scripts/smoke
```

## Command block 58

```sh
cat /opt/google/chrome/google-chrome; command -v chromium google-chrome-stable google-chrome chromium-browser; ls -l /usr/local/bin/chromium /usr/local/bin/google-chrome-stable /usr/local/bin/google-chrome /usr/bin/chromium-browser 2>/dev/null; sed -n '30,82p' internal/worker/local.go; ps -eo pid,ppid,args | rg '/tmp/global-browser-debug3' 
```

## Command block 59

```sh
BROWSER_PATH=/opt/google/chrome/chrome LISTEN_ADDR=127.0.0.1:18083 /tmp/global-browser-debug3
```

## Command block 60

```sh
python3 - <<'PY'
p='internal/worker/local.go';s=open(p).read().replace('[]string{"chromium", "google-chrome-stable", "google-chrome", "chromium-browser"}', '[]string{"google-chrome-stable", "google-chrome", "chromium"}').replace('if path, err := exec.LookPath(candidate); err == nil {', 'if path, err := exec.LookPath(candidate); err == nil && !strings.HasPrefix(path, "/snap/") {').replace('if err != nil || (!strings.HasPrefix(chrome, "/usr/")', 'if err != nil || filepath.Base(chrome) == "snap" || (!strings.HasPrefix(chrome, "/usr/")');open(p,'w').write(s)
PY
python3 - <<'PY'
import urllib.request,json,time
base='http://127.0.0.1:18083';t=time.monotonic()
r=urllib.request.Request(base+'/api/sessions',data=json.dumps({'url':'https://example.com','region':'JP'}).encode(),headers={'Content-Type':'application/json'})
try:
 with urllib.request.urlopen(r,timeout=65) as f:
  s=json.load(f)
  with open('/tmp/global-browser-smoke-session.json','w') as out: json.dump(s,out)
  print({k:v for k,v in s.items() if k!='access_token'})
except urllib.error.HTTPError as e: print(e.code,e.read().decode())
print('seconds',round(time.monotonic()-t,1))
PY
```

## Command block 61

```sh
sed -n '1,120p' internal/security/url_test.go; sed -n '125,260p' internal/sessions/service.go; cat .dockerignore .gitignore
```

## Command block 62

```sh
python3 - <<'PY'
p='internal/worker/chromium.go';s=open(p).read().replace('"errors"','"errors"\n "fmt"').replace('"MAP * ~NOTFOUND"','"MAP * ~NOTFOUND, EXCLUDE 127.0.0.1"').replace('if err := c.execute(ctx, command); err != nil {', 'if err := c.execute(ctx, command); err != nil {\n fmt.Fprintln(os.Stderr, "control:", err)');open(p,'w').write(s)
PY
GOMAXPROCS=2 GOTOOLCHAIN=go1.26.8 /usr/bin/go build -p 1 -o /tmp/global-browser-debug4 ./cmd/server
```

## Command block 63

```sh
/usr/bin/curl -I --connect-timeout 8 --max-time 15 https://example.com; /usr/bin/curl -I --connect-timeout 8 --max-time 15 http://example.com
```

## Command block 64

```sh
LISTEN_ADDR=127.0.0.1:18084 /tmp/global-browser-debug4
```

## Command block 65

```sh
cat > Dockerfile <<'EOF'
# syntax=docker/dockerfile:1
ARG GO_VERSION=1.27.1
FROM golang:${GO_VERSION}-bookworm AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd ./cmd
COPY internal ./internal
COPY web ./web
COPY configs ./configs
RUN go test ./...
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/server ./cmd/server

FROM debian:bookworm-slim
RUN apt-get update && apt-get install -y --no-install-recommends chromium bubblewrap ca-certificates fonts-liberation \
    && rm -rf /var/lib/apt/lists/* \
    && useradd --uid 10001 --create-home browser
WORKDIR /app
COPY --from=build /out/server /app/server
COPY --from=build /src/configs/regions.json /app/configs/regions.json
ENV LISTEN_ADDR=0.0.0.0:8080 REGIONS_FILE=/app/configs/regions.json BROWSER_PATH=/usr/lib/chromium/chromium
USER browser
EXPOSE 8080
ENTRYPOINT ["/app/server"]
EOF
cat > docker-compose.yml <<'EOF'
services:
  server:
    build: .
    ports:
      - "127.0.0.1:${PORT:-8080}:8080"
    environment:
      LISTEN_ADDR: "0.0.0.0:8080"
      REGIONS_FILE: "/app/configs/regions.json"
      DEFAULT_REGION: "${DEFAULT_REGION:-US}"
      DNS_TIMEOUT: "${DNS_TIMEOUT:-3s}"
      SHUTDOWN_TIMEOUT: "${SHUTDOWN_TIMEOUT:-5s}"
      SESSION_TIMEOUT: "${SESSION_TIMEOUT:-15m}"
      DISCONNECT_TIMEOUT: "${DISCONNECT_TIMEOUT:-1m}"
      NAVIGATION_TIMEOUT: "${NAVIGATION_TIMEOUT:-30s}"
      MAX_SESSIONS: "${MAX_SESSIONS:-4}"
    volumes:
      - ./configs/regions.json:/app/configs/regions.json:ro
    read_only: true
    tmpfs:
      - /tmp:size=512m,mode=1777
    cap_drop:
      - ALL
    # Bubblewrap creates nested user, mount, PID and network namespaces.
    # Chromium's own sandbox remains enabled inside the worker namespace.
    security_opt:
      - no-new-privileges:true
      - seccomp:unconfined
      - apparmor:unconfined
    pids_limit: 512
    mem_limit: 2g
    cpus: 2.0
    stop_grace_period: 20s
EOF
cat > .env.example <<'EOF'
# Reference only: Go does not automatically load .env files.
LISTEN_ADDR=127.0.0.1:8080
REGIONS_FILE=configs/regions.json
DEFAULT_REGION=US
DNS_TIMEOUT=3s
SHUTDOWN_TIMEOUT=5s
SESSION_TIMEOUT=15m
DISCONNECT_TIMEOUT=1m
NAVIGATION_TIMEOUT=30s
MAX_SESSIONS=4
# Optional: non-Snap Chromium/Google Chrome under /usr or /opt.
# BROWSER_PATH=/opt/google/chrome/chrome
# Docker Compose host port (Compose binds to 127.0.0.1).
PORT=8080
EOF
cat >> internal/security/url_test.go <<'EOF'

func TestConnectionRevalidatesAfterDNSRebinding(t *testing.T) {
 calls:=0
 validator:=NewValidator(resolverFunc(func(context.Context,string,string)([]netip.Addr,error){
   calls++
   if calls==1{return []netip.Addr{netip.MustParseAddr("93.184.215.14")},nil}
   return []netip.Addr{netip.MustParseAddr("169.254.169.254")},nil
 }),time.Second)
 if _,err:=validator.Validate(context.Background(),"https://example.com");err!=nil{t.Fatal(err)}
 if conn,err:=validator.DialContext(context.Background(),"tcp","example.com:443");!errors.Is(err,ErrBlocked){if conn!=nil{conn.Close()};t.Fatalf("rebinding accepted: %v",err)}
 if calls!=2{t.Fatalf("DNS lookups: %d",calls)}
}
EOF
```

## Command block 66

```sh
python3 - <<'PY'
import urllib.request,json,time
base='http://127.0.0.1:18084';t=time.monotonic()
r=urllib.request.Request(base+'/api/sessions',data=json.dumps({'url':'https://example.com','region':'JP'}).encode(),headers={'Content-Type':'application/json'})
try:
 with urllib.request.urlopen(r,timeout=65) as f:
  s=json.load(f)
  with open('/tmp/global-browser-smoke-session.json','w') as out: json.dump(s,out)
  print({k:v for k,v in s.items() if k!='access_token'})
except urllib.error.HTTPError as e: print(e.code,e.read().decode())
print('seconds',round(time.monotonic()-t,1))
PY
```

## Command block 67

```sh
ps -eo pid,ppid,etime,pcpu,pmem,args | rg 'global-browser-debug4|/app/worker|chromedp-runner' | head -20; ls -d /tmp/global-browser-*
```

## Command block 68

```sh
GOMAXPROCS=2 GOTOOLCHAIN=go1.26.8 /usr/bin/go test -p 1 ./...
```

## Command block 69

```sh
python3 - <<'PY'
p='internal/worker/chromium.go';s=open(p).read().replace('chromedp.ExecPath(chrome), chromedp.Headless,', 'chromedp.CombinedOutput(os.Stderr), chromedp.ExecPath(chrome), chromedp.Headless,');open(p,'w').write(s)
PY
GOMAXPROCS=2 GOTOOLCHAIN=go1.26.8 /usr/bin/go build -p 1 -o /tmp/global-browser-debug5 ./cmd/server
```

## Command block 70

```sh
python3 - <<'PY'
import os,signal
for name in os.listdir('/proc'):
 if name.isdigit():
  try:
   cmd=open('/proc/'+name+'/cmdline','rb').read().split(b'\0')[0]
   if cmd in [b'/tmp/global-browser-debug3',b'/tmp/global-browser-server',b'/tmp/global-browser-debug4']:
    os.kill(int(name),signal.SIGTERM)
  except (OSError,ProcessLookupError): pass
PY
/usr/bin/bwrap --unshare-all --die-with-parent --ro-bind /usr /usr --symlink usr/bin /bin --symlink usr/sbin /sbin --symlink usr/lib /lib --symlink usr/lib64 /lib64 --ro-bind /etc /etc --ro-bind /opt/google /opt/google --proc /proc --dev /dev --tmpfs /tmp --setenv HOME /tmp --setenv PATH /usr/bin:/bin /usr/bin/timeout 12 /bin/sh -c '/opt/google/chrome/chrome --headless --no-first-run --disable-dev-shm-usage --remote-debugging-port=9222 about:blank >/tmp/chrome-log 2>&1 & sleep 2; curl --max-time 5 http://127.0.0.1:9222/json/version; cat /tmp/chrome-log; kill $!'
```

## Command block 71

```sh
LISTEN_ADDR=127.0.0.1:18085 /tmp/global-browser-debug5
```

## Command block 72

```sh
python3 - <<'PY'
import urllib.request,json,time
base='http://127.0.0.1:18085';t=time.monotonic()
r=urllib.request.Request(base+'/api/sessions',data=json.dumps({'url':'https://example.com','region':'JP'}).encode(),headers={'Content-Type':'application/json'})
try:
 with urllib.request.urlopen(r,timeout=65) as f:
  s=json.load(f)
  with open('/tmp/global-browser-smoke-session.json','w') as out: json.dump(s,out)
  print({k:v for k,v in s.items() if k!='access_token'})
except urllib.error.HTTPError as e: print(e.code,e.read().decode())
print('seconds',round(time.monotonic()-t,1))
PY
```

## Command block 73

```sh
ps -eo pid,ppid,stat,etime,rss,comm --sort=-rss | head -18; free -m; ls -l /tmp/global-browser-debug5; ps -eo pid,ppid,stat,etime,args | rg 'global-browser-debug|go build|go test|compile|/app/worker' | tail -20
```

## Command block 74

```sh
GOMEMLIMIT=128MiB GOMAXPROCS=2 LISTEN_ADDR=127.0.0.1:18085 /tmp/global-browser-debug5
```

## Command block 75

```sh
python3 - <<'PY'
import urllib.request,json,time
base='http://127.0.0.1:18085';t=time.monotonic()
r=urllib.request.Request(base+'/api/sessions',data=json.dumps({'url':'https://example.com','region':'JP'}).encode(),headers={'Content-Type':'application/json'})
try:
 with urllib.request.urlopen(r,timeout=65) as f:
  s=json.load(f)
  with open('/tmp/global-browser-smoke-session.json','w') as out: json.dump(s,out)
  print({k:v for k,v in s.items() if k!='access_token'})
except urllib.error.HTTPError as e: print(e.code,e.read().decode())
print('seconds',round(time.monotonic()-t,1))
PY
```

## Command block 76

```sh
python3 - <<'PY'
import urllib.request,json,os
p='/tmp/global-browser-smoke-session.json'
s=json.load(open(p));r=urllib.request.Request('http://127.0.0.1:18085/api/sessions/'+s['id'],method='DELETE',headers={'Authorization':'Bearer '+s['access_token']})
try: print('cleanup',urllib.request.urlopen(r).status)
except urllib.error.HTTPError as e: print('cleanup',e.code)
os.remove(p)
PY
GOMEMLIMIT=128MiB GOMAXPROCS=2 /tmp/global-browser-smoke http://127.0.0.1:18085
```

## Command block 77

```sh
python3 - <<'PY'
p='internal/worker/local.go';s=open(p).read().replace('\n\tcmd.Stderr = os.Stderr','');open(p,'w').write(s)
p='internal/worker/chromium.go';s=open(p).read().replace('\n "fmt"','').replace('\n\t"fmt"','').replace('chromedp.CombinedOutput(os.Stderr), ', '').replace('\n fmt.Fprintln(os.Stderr, "control:", err)','').replace('\n\t\tfmt.Fprintln(os.Stderr, "control:", err)','');s=s.replace('"github.com/chromedp/cdproto/input"','"github.com/chromedp/cdproto/input"\n "github.com/chromedp/cdproto/inspector"').replace('runtime := &chromium{ctx: ctx, timeout:', 'runtime := &chromium{onCrash: stop, ctx: ctx, timeout:').replace('type chromium struct {','type chromium struct {\n onCrash func()');s=s.replace('switch event := event.(type) {', 'switch event := event.(type) {\n case *inspector.EventTargetCrashed:\n   c.onCrash()\n case *page.EventNavigatedWithinDocument:\n   if event.FrameID == c.mainFrame { c.state.URL = event.URL }');open(p,'w').write(s)
p='cmd/server/main.go';s=open(p).read().replace('            fmt.Fprintln(os.Stderr, err)\n','').replace('\t\t\tfmt.Fprintln(os.Stderr, err)\n','');open(p,'w').write(s)
p='internal/sessions/service.go';s=open(p).read().replace('interval := min(time.Second, s.options.DisconnectTimeout/2)', 'interval := max(time.Millisecond, min(time.Second, s.options.DisconnectTimeout/2))');open(p,'w').write(s)
p='scripts/smoke/main.go';s=open(p).read().replace('options := append(chromedp.DefaultExecAllocatorOptions[:], chromedp.ExecPath("/usr/bin/google-chrome"))','''options := append([]chromedp.ExecAllocatorOption{}, chromedp.DefaultExecAllocatorOptions[:]...)
 if path := os.Getenv("BROWSER_PATH"); path != "" { options = append(options, chromedp.ExecPath(path)) }''');open(p,'w').write(s)
PY
```

## Command block 78

```sh
cat > README.md <<'EOF'
# Global Browser — Phase 3

A Go application with isolated local Chromium sessions and a plain HTML/CSS/JavaScript browser viewer. Enter a public URL, choose a configured region, and control the browser through streamed images and a protected WebSocket.

**Local browsing mode — geographic routing is not active yet.** Selecting a country records a preference; it does not change the browser's IP address. Phase 4 has not been implemented.

## Start locally

The local worker requires **Linux, a non-root user, bubblewrap, and a non-Snap Chromium or Google Chrome installation**. User and network namespaces must be permitted. Go 1.26 or newer is required; the module selects Go 1.26.8 automatically when an older Go installation supports toolchain downloads. No Node, npm, Playwright driver, account, or API key is required.

On Debian:

```sh
sudo apt-get update
sudo apt-get install -y chromium bubblewrap ca-certificates fonts-liberation
```

On Ubuntu, install `bubblewrap` and use the native Google Chrome installation from [Google](https://www.google.com/chrome/). Ubuntu's Snap Chromium launcher does not work inside this nested sandbox. Chrome and bubblewrap were already installed on the development machine; no system packages were changed.

From the project root:

```sh
go run ./cmd/server
```

Open **http://127.0.0.1:8080**. If another app occupies port 8080:

```sh
LISTEN_ADDR=127.0.0.1:8081 go run ./cmd/server
```

To select the installed executable explicitly:

```sh
BROWSER_PATH=/opt/google/chrome/chrome go run ./cmd/server
```

The executable and its runtime files must be installed under `/usr` or `/opt`. Automatic detection prefers native Google Chrome, then native Chromium. Sandbox or browser startup failures fail closed; the application never retries without isolation or disables Chromium's sandbox.

To build a binary:

```sh
go build -o bin/server ./cmd/server
./bin/server
```

Run from the project root or set `REGIONS_FILE` to an absolute path. The frontend is embedded in the Go binary. Rebuild/restart after changing it. Stop the server with Ctrl+C; active workers are terminated. Existing [GitHub backup tooling](docs/backups.md) is preserved.

## Try it

1. Enter `https://example.com`, choose **JP**, and click **Open Browser**.
2. Wait for the remote display. The session records JP and still clearly says local browsing.
3. Click links inside the display. Use Back, Forward, Reload, and the address field. Navigate to a public page with a form to try typing and scrolling. Click the display to give it keyboard focus; Escape returns focus to the surrounding UI.
4. Try `http://127.0.0.1`, `http://169.254.169.254`, or `file:///etc/passwd` in the browser address field. They must be rejected without ending the current session.
5. Reload this application's page. The tab's temporary token restores the session. A brief dropped WebSocket also reconnects automatically.
6. Click **End session**. The worker process, live sockets, and temporary profile are closed. Open another session to continue.
7. For a short expiration check, restart with `SESSION_TIMEOUT=30s go run ./cmd/server`. A connected session must expire automatically. Closing the frontend tab also leads to cleanup after `DISCONNECT_TIMEOUT` (one minute by default).

A desktop pointer/keyboard provides the most complete experience. The viewer scales on small screens, but mobile text input and assistive-technology access to remote page content are limited by the pixel-based display.

## Configuration

Go does not automatically load `.env`. Export settings or prefix the command. `.env.example` documents them; Docker Compose reads `.env` for substitution.

| Variable | Default | Constraint / purpose |
| --- | --- | --- |
| `LISTEN_ADDR` | `127.0.0.1:8080` | Literal bind IP and valid port |
| `REGIONS_FILE` | `configs/regions.json` | External region registry |
| `DEFAULT_REGION` | `US` | Must be an enabled region |
| `DNS_TIMEOUT` | `3s` | Positive, at most 10 seconds |
| `SHUTDOWN_TIMEOUT` | `5s` | Positive, at most one minute |
| `SESSION_TIMEOUT` | `15m` | Absolute lifetime, at most 24 hours |
| `DISCONNECT_TIMEOUT` | `1m` | Reconnect grace / initial connection deadline, at most 10 minutes |
| `NAVIGATION_TIMEOUT` | `30s` | Positive, at most one minute |
| `MAX_SESSIONS` | `4` | 1–32, including workers still launching or shutting down |
| `BROWSER_PATH` | Auto-detect | Native Chrome/Chromium executable under `/usr` or `/opt` |
| `PORT` | `8080` | Compose host port only |

Four Chromium sessions may be too much for a small laptop. Set `MAX_SESSIONS=1` when resources are limited. Each process needs memory in addition to the Go server; the local session limit is not an OS resource quota.

The 11 initial countries remain **US, GB, CA, DE, FR, NL, JP, SG, AU, ZA, NG**. Add/disable entries in `configs/regions.json` and restart. Country code, display name, enabled flag, gateway label and timezone hints stay configuration-driven. Gateway labels are unused routing metadata. Timezone/locale only suggests a country; it is not physical-location evidence, and manual selection always works.

## Architecture

```text
Browser UI (plain JS / canvas)
  │ create session / Bearer-protected read and delete
  │ same-origin WebSocket, first-message token authentication
  ▼
Go API → session manager → browser.Worker / browser.Handle
                              │ private Unix-socket control protocol
                              ▼
                     per-session bubblewrap sandbox
                     ├─ private PID / filesystem / network namespaces
                     ├─ Go Chromium controller (chromedp)
                     ├─ one Chromium process + fresh temporary context/profile
                     └─ loopback-only egress bridge
                                      │ private Unix socket
                                      ▼
                      Go destination policy → pinned public IP → website
```

`cmd/server` only wires settings, HTTP lifecycle, and the internal worker entrypoint. `internal/browser` defines worker requests, frame/state data and allowed commands without exposing CDP. `internal/sessions` manages identifiers, token hashes, leases, capacity and cleanup. `internal/api` owns HTTP/WebSocket transport. `internal/worker` implements the local process and private IPC boundary. `internal/egress` provides checked network access. A later remote worker can implement the same Go worker/handle contract without changing the viewer.

Every session uses a distinct process and temporary profile. Its default browser context is exclusive to that session. No profiles, cookies, browser history, access tokens or frames are persisted on the server. The original no-network mock remains available for deterministic tests.

The viewer receives 1280×800 JPEG frames, at up to four frames per second. It acknowledges each decoded image before another is sent, so slow connections do not accumulate images. Pointer events are scaled to remote coordinates. Commands include move, press/release, scroll, key press/release, text, navigation and history. One controller may connect per session. The application never sends raw CDP access to the frontend.

## API and session access

| Endpoint | Purpose |
| --- | --- |
| `GET /api/health` | `{"status":"ok","mode":"local"}`; process liveness |
| `GET /api/regions` | Registry, default region and local mode |
| `POST /api/sessions` | Accepts only `url` and `region`; returns 201 after initial navigation |
| `GET /api/sessions/{id}` | Session metadata; requires `Authorization: Bearer <token>` |
| `DELETE /api/sessions/{id}` | Closes the worker; requires the matching Bearer token; returns 204 |
| `GET /api/sessions/{id}/ws` | WebSocket upgrade with an exact matching Origin |

Session creation example:

```sh
curl http://127.0.0.1:8080/api/sessions \
  -H 'Content-Type: application/json' \
  --data '{"url":"https://example.com","region":"JP"}'
```

The response includes `id`, `access_token`, `url`, `region`, `status`, `mode`, `created_at`, `expires_at`, `width`, `height`, and the local-mode message. Treat the token as a temporary capability. It is generated from 32 random bytes and returned only once. The server stores its SHA-256 hash and compares it in constant time. IDs use a separate 16 random bytes. Wrong tokens and missing sessions both return 404.

The first WebSocket message must be `{"type":"authenticate","token":"..."}` within five seconds. Tokens are never placed in URLs. After a `ready` event, the server sends JSON `state` events followed by binary JPEG frames. The client sends `{"type":"ack"}` after decoding an image. Navigation uses `{"type":"navigate","url":"https://example.com"}`; the other command fields are defined in `internal/browser/control.go`. Errors and terminal lifecycle events are separate JSON messages. Input sizes and pending command queues are bounded; heartbeat and write deadlines detect dead connections.

The frontend stores the capability in **sessionStorage for the current tab** to survive reloads. Ending or expiring the session clears it. A copied tab may inherit storage depending on browser behavior, but the server still permits only one controller. This is temporary session authorization, not user accounts or a public multi-tenant authentication system.

Initial request bodies are capped at 4096 bytes and URLs at 2048. Invalid URLs/regions return 400, DNS failures and navigation failures 422, capacity exhaustion 429, and launch failures 503. The API continues to reject cross-origin session creation and mutation. Debugging interfaces stay inside the worker's network namespace; only the app's HTTP port is exposed.

## Destination security

The Phase 1 policy remains: only unambiguous HTTP/HTTPS URLs on their standard ports; no userinfo, local names, private/loopback/link-local/metadata/special-use addresses, scoped IPv6, legacy numeric IP spellings, or unsupported schemes. All DNS A/AAAA answers must be safe.

Every outbound TCP connection repeats that policy, then dials the exact validated IP rather than resolving the hostname again. A public answer during initial validation cannot authorize a later private DNS answer. HTTP redirects are passed back to Chromium, which makes a new request through the same checked path. HTTPS uses a CONNECT tunnel without decrypting TLS or disabling certificate verification. Page resources and WSS connections use this same network exit.

The browser has no external network interface or host loopback access. This prevents direct networking, WebRTC, QUIC, or a proxy bypass from reaching private services. Chromium's implicit localhost proxy bypass is removed, and only the local relay is exempted from browser DNS suppression. The egress service itself listens on a private Unix socket, not a public proxy port. The browser gets no host home directory, environment secrets, or other sessions' files. Its filesystem is minimal, with read-only runtime files and a temporary writable profile. Downloads are denied; new tabs are closed and dialogs dismissed. Browser crashes, process death, timeout, abandonment and server shutdown release sessions.

This is a local development implementation, not a hardened public browser hosting service. Keep its bind address on loopback. Production authentication, HTTPS deployment, quotas, sandbox auditing and abuse controls need a separate deployment design. It does not provide CAPTCHA/anti-bot evasion, fingerprint evasion, DRM bypasses, credential interception or website-security bypasses.

Implementation references: [chromedp](https://github.com/chromedp/chromedp), [Chromium proxy behavior](https://github.com/chromium/chromium/blob/main/net/docs/proxy.md), [bubblewrap sandbox model](https://github.com/containers/bubblewrap), and [Coder WebSocket](https://github.com/coder/websocket).

## Docker

```sh
docker compose up --build
```

Open **http://127.0.0.1:8080**. Stop with Ctrl+C, then run `docker compose down`.

The runtime image now includes Chromium, bubblewrap, certificates and fonts and runs as an unprivileged user. Compose keeps the root filesystem read-only, supplies temporary storage, limits resources and publishes only a loopback port. Nested namespaces require the host to allow unprivileged user namespaces. Compose disables the outer Docker seccomp/AppArmor profiles to permit bubblewrap's namespace operations; Chromium's own sandbox and the worker namespaces stay enabled. Use this configuration for local development. No privileged container or host-network mode is used.

Docker was not run in the development environment because this user cannot access the Docker daemon. A host that forbids nested namespaces will fail closed at session startup. Do not solve that by adding `--no-sandbox` or removing network isolation.

## Verification

```sh
gofmt -w cmd internal web scripts/smoke
go test ./...
go test -race ./...
go vet ./...
```

For a small laptop, bound build parallelism and Go memory:

```sh
GOMEMLIMIT=256MiB GOGC=30 GOMAXPROCS=2 go test -p 1 ./...
GOMEMLIMIT=256MiB GOGC=30 GOMAXPROCS=2 go test -p 1 -race ./...
```

The default suite uses deterministic mock workers and DNS; it does not launch Chromium or require public network access. It covers the original URL policy, connection-time DNS rebinding rejection, redirect blocking, private egress lifecycle, ownership, cross-session tokens, capacity, expiry, reconnects, origin restrictions and streaming authentication.

With the application running, an opt-in real-browser smoke check is:

```sh
BROWSER_PATH=/opt/google/chrome/chrome go run ./scripts/smoke http://127.0.0.1:8080
```

It launches a temporary frontend browser, creates a real worker session, checks the live display, rejects a private URL, reloads the frontend to reconnect, and ends the session. It contacts `example.com` and saves a local screenshot to `/tmp/global-browser-smoke.png`. Use a native Chromium executable for `BROWSER_PATH` on Debian. The check needs enough memory for the frontend browser and worker together.

## Limits and next phase

The display is a low-frame-rate image stream, not video/audio streaming. There is one page per session; no tabs, downloads, uploads, clipboard readback, persistent profiles, extensions or media capture. Plain `ws://` website upgrades are blocked; `wss://` can use the TLS tunnel. Headless-incompatible sites, unsupported URL ports, certificate errors, sites requiring popups, and some browser keyboard shortcuts will not work. Large pasted text is limited. There is no semantic remote DOM for screen readers, full IME/mobile keyboard support, or guaranteed compatibility with every website.

Sessions disappear on restart. Cleanup of the browser/profile is enforced by the namespace process lifetime, including parent death. A hard crash may leave an empty private host IPC directory under `/tmp`; normal shutdown removes it. Health reports server liveness, not a completed browser launch. CPU/memory quotas per individual session, public authentication, persistent observability and horizontal scaling are future work.

**Stop after Phase 3.** Phase 4 should add one explicitly approved remote country worker with authenticated transport, a verified public egress location, worker health and a small integration test. Expand the existing region registry only as real infrastructure becomes available. Do not add accounts, subscriptions, payments, VPNs or multi-country scaling without a separate scope.

See [the Phase 3 handoff](docs/phase3-report.md) for the project tree, changed files, commands and verification results.
EOF
```

## Command block 79

```sh
python3 - <<'PY'
p='scripts/smoke/main.go';s=open(p).read().replace('chromedp.Submit("#navigation-form", chromedp.ByQuery)', 'chromedp.Click(`#navigation-form button[type="submit"]`, chromedp.ByQuery)');open(p,'w').write(s)
PY
/usr/bin/gofmt -w cmd internal web scripts/smoke
GOMEMLIMIT=256MiB GOGC=30 GOMAXPROCS=2 /usr/bin/go build -p 1 -o /tmp/global-browser-smoke ./scripts/smoke
GOMEMLIMIT=128MiB GOMAXPROCS=2 BROWSER_PATH=/opt/google/chrome/chrome /tmp/global-browser-smoke http://127.0.0.1:18085
```

## Command block 80

```sh
rg -n 'fmt|CombinedOutput|Stderr|runtime :=|onCrash|WithNewBrowserContext' internal/worker cmd/server; git diff --stat
```

## Command block 81

```sh
python3 - <<'PY'
p='internal/worker/local.go';s=open(p).read();s='\n'.join(line for line in s.split('\n') if 'cmd.Stderr = os.Stderr' not in line);open(p,'w').write(s)
PY
cat >> internal/sessions/lifecycle_test.go <<'EOF'

func TestCrashAndShutdownReleaseWorkers(t *testing.T) {
 for _,crash:=range []bool{false,true}{
   service:=testService(t,Options{Timeout:time.Minute,DisconnectTimeout:time.Minute,MaxSessions:1})
   session,err:=service.Create(context.Background(),"input","US");if err!=nil{t.Fatal(err)}
   entry,err:=service.Acquire(session.ID,session.AccessToken);if err!=nil{t.Fatal(err)}
   if crash{entry.Handle.Close()}else{service.Close()}
   select{case <-entry.Done():case <-time.After(time.Second):t.Fatal("session survived worker shutdown")}
   expected:="server_stopped";if crash{expected="crashed"}
   if service.Reason(entry)!=expected{t.Fatalf("reason: %s",service.Reason(entry))}
 }
}
EOF
cat > internal/browser/control_test.go <<'EOF'
package browser

import (
 "math"
 "strings"
 "testing"
)
func TestCommandsRejectUnboundedOrUnsupportedInput(t *testing.T) {
 for _,command:=range []Command{
   {Type:"evaluate",Text:"arbitrary javascript"},{Type:"navigate"},{Type:"text",Text:strings.Repeat("x",2049)},
   {Type:"mousemove",X:math.NaN()},{Type:"scroll",DeltaY:math.Inf(1)},{Type:"mousedown",X:Width},
   {Type:"mousedown",Button:"invalid"},{Type:"keydown",Key:"a",Modifiers:16},
 }{if command.Validate()==nil{t.Fatalf("invalid command accepted: %+v",command)}}
 for _,command:=range []Command{{Type:"mousemove",X:20,Y:30},{Type:"keydown",Key:"a",Code:"KeyA"},{Type:"text",Text:"Hello 世界"},{Type:"back"}}{if err:=command.Validate();err!=nil{t.Fatal(err)}}
}
EOF
/usr/bin/gofmt -w internal
GOMEMLIMIT=256MiB GOGC=30 GOMAXPROCS=2 /usr/bin/go test -p 1 -race ./...
```

## Command block 82

```sh
git diff --check; sed -n '1,250p' internal/worker/local.go; sed -n '1,220p' internal/egress/proxy.go; sed -n '1,160p' internal/browser/browser.go
```

## Command block 83

```sh
python3 - <<'PY'
p='internal/worker/chromium.go';s=open(p).read().replace('allowed := strings.HasPrefix(event.Request.URL, "https://") || strings.HasPrefix(event.Request.URL, "http://")','''allowed := strings.HasPrefix(event.Request.URL, "https://") || strings.HasPrefix(event.Request.URL, "http://")
   if event.ResourceType != network.ResourceTypeDocument && (strings.HasPrefix(event.Request.URL, "data:") || strings.HasPrefix(event.Request.URL, "blob:")) { allowed = true }''');open(p,'w').write(s)
p='web/public/viewer.js';s=open(p).read().replace('if (event.isComposing) return;', '''if (event.isComposing) return;
      if ((event.ctrlKey || event.metaKey) && event.key.toLowerCase() === 'v') return;''');open(p,'w').write(s)
PY
sed -n '1,230p' internal/api/stream.go; cat cmd/server/main.go
```

## Command block 84

```sh
ls -lt /home/student/.codex/sessions/2026/09/29 | head -6; rg --files | sort; git status --short
```

## Command block 85

```sh
python3 - <<'PY'
import json
p='/home/student/.codex/sessions/2026/09/29/rollout-2026-09-29T13-26-34-01a0ed21-8db0-7a12-9a11-6f005dcad2c7.jsonl'
for line in open(p):
 x=json.loads(line)
 if x.get('type')=='session_meta': print({k:x['payload'].get(k) for k in ['id','cwd']})
 if x.get('type')=='response_item' and x.get('payload',{}).get('type')=='function_call':
  print('tool record:',x['payload'].get('name'), list(x['payload'].keys()));break
PY
```

## Command block 86

```sh
python3 - <<'PY'
import json,collections
p='/home/student/.codex/sessions/2026/09/29/rollout-2026-09-29T13-26-34-01a0ed21-8db0-7a12-9a11-6f005dcad2c7.jsonl'
n=collections.Counter()
for line in open(p):
 x=json.loads(line);v=x.get('payload',{});n[(x.get('type'),v.get('type'),v.get('name'))]+=1
for k,v in n.items():
 if 'call' in str(k) or k[0]=='session_meta': print(k,v)
PY
ps -eo pid,ppid,etime,rss,args | rg 'go test|/compile|/link' | tail -8
```

## Command block 87

```sh
cat > /tmp/global-browser-handoff.py <<'PY'
import json,re,subprocess,pathlib
root=pathlib.Path('/home/student/global-browser')
log=pathlib.Path('/home/student/.codex/sessions/2026/09/29/rollout-2026-09-29T13-26-34-01a0ed21-8db0-7a12-9a11-6f005dcad2c7.jsonl')
commands=[]
for line in log.open():
 item=json.loads(line);payload=item.get('payload',{})
 if item.get('type')=='response_item' and payload.get('type')=='custom_tool_call' and payload.get('name')=='exec':
  source=payload.get('input','')
  for match in re.finditer(r'(?:"cmd"|cmd)\s*:\s*("(?:[^"\\]|\\.)*")',source):
   commands.append(json.loads(match.group(1)))
text='# Shell command journal\n\nAudit record of the shell command blocks issued while continuing Phases 2 and 3. This includes inspection, edits, unsuccessful diagnostics and repeated checks. **Do not execute this journal as a script:** intermediate editing commands do not represent the final implementation. Tokens were kept in temporary files and variables, not printed or copied here. Read the handoff and README for the current run commands.\n\n'
for i,command in enumerate(commands,1):
 text+=f'## Command block {i}\n\n```sh\n{command}\n```\n\n'
(root/'docs/phase3-commands.md').write_text(text)
report=root/'docs/phase3-report.md'
if not report.exists():report.write_text('')
paths=subprocess.check_output(['git','ls-files','--cached','--others','--exclude-standard'],cwd=root,text=True).splitlines()
paths=sorted(set(paths))
tree=['global-browser/']
def walk(prefix,indent=''):
 children=sorted(set(p[len(prefix):].split('/')[0] for p in paths if p.startswith(prefix)))
 for i,name in enumerate(children):
  last=i==len(children)-1;path=prefix+name;directory=any(p.startswith(path+'/') for p in paths)
  tree.append(indent+('└── ' if last else '├── ')+name+('/' if directory else ''))
  if directory:walk(path+'/',indent+('    ' if last else '│   '))
walk('')
changed=subprocess.check_output(['git','diff','--name-only'],cwd=root,text=True).splitlines()
created=subprocess.check_output(['git','ls-files','--others','--exclude-standard'],cwd=root,text=True).splitlines()
text='''# Phase 3 handoff

Phases 2 and 3 extend the existing Phase 1 application. The Go architecture, configured country catalog, URL validation, frontend styling and backup tools are preserved. No geographic routing or Phase 4 infrastructure has been started.

## Project tree

The complete application/source tree follows. Git internals, ignored output and temporary test artifacts are omitted.

```text
'''+ '\n'.join(tree)+'''\n```

## Files changed

Modified:

'''+ '\n'.join('- `'+p+'`' for p in changed)+'''\n
Created:

'''+ '\n'.join('- `'+p+'`' for p in created)+'''\n
## Architectural decisions

- Use chromedp with installed Chromium, keeping the implementation in Go and avoiding a Node/Playwright runtime.
- Give each session its own Linux bubblewrap sandbox, Chromium process and temporary browser context/profile. The worker has no external network interface or access to host loopback or user files.
- Send network requests through a private local egress service. Resolve and validate all destination IPs immediately before dialing a checked numeric address. This service enforces SSRF policy and does not provide geographic routing or TLS interception.
- Keep browser control behind `browser.Worker`/`browser.Handle`, using a Unix-socket protocol for local workers. The public API never exposes CDP.
- Stream bounded, acknowledged JPEG frames over a same-origin authenticated WebSocket; accept a small validated command protocol. Keep the existing plain JavaScript frontend and country suggestion.
- Store only hashes of random temporary ownership tokens on the server. Enforce one controller, configurable capacity, absolute expiry, disconnect grace, crash cleanup and shutdown cleanup.

## Commands

The full shell command blocks, including diagnostics and editing commands, are in [the command journal](phase3-commands.md). The principal validation/build commands were:

```sh
/usr/bin/gofmt -w cmd internal web scripts/smoke
GOTOOLCHAIN=go1.26.0 /usr/bin/go get github.com/chromedp/chromedp@v0.16.0 github.com/coder/websocket@v1.8.15
GOTOOLCHAIN=go1.26.0 /usr/bin/go mod tidy
GOMEMLIMIT=256MiB GOGC=30 GOMAXPROCS=2 /usr/bin/go test -p 1 ./...
GOMEMLIMIT=256MiB GOGC=30 GOMAXPROCS=2 /usr/bin/go test -p 1 -race ./...
GOMEMLIMIT=256MiB GOGC=30 GOMAXPROCS=2 /usr/bin/go vet -p 1 ./...
git diff --check
```

The module now selects Go 1.26.8. Early builds used Go 1.26.0 while dependencies were being installed. Browser diagnostics used temporary executables and loopback ports 18081–18085. The first launch exposed a Snap auto-detection issue; it was fixed. Memory pressure also affected startup diagnostics. The final browser smoke check uses an installed native Chrome binary and checks actual UI behavior.

## Verification results

VERIFICATION_RESULTS

## Install and start

On this machine Chrome and bubblewrap were already installed. Playwright installation is **not required**. On Debian install prerequisites with:

```sh
sudo apt-get update
sudo apt-get install -y chromium bubblewrap ca-certificates fonts-liberation
```

On Ubuntu use native Google Chrome with bubblewrap; a Snap Chromium launcher cannot be used inside the worker sandbox. Use a non-root Linux user with permitted user/network namespaces.

Exact application start command from the project root:

```sh
go run ./cmd/server
```

Open **http://127.0.0.1:8080**. Explicit Chrome selection, if needed:

```sh
BROWSER_PATH=/opt/google/chrome/chrome go run ./cmd/server
```

## Local acceptance steps

1. Open `https://example.com` using a configured region. Confirm the live display and the local-mode notice.
2. Use the address bar, back, forward and reload controls; click a link and try keyboard input and scrolling on a public page.
3. Reject `http://127.0.0.1`, `http://169.254.169.254`, and `file:///etc/passwd` in the launch and navigation fields.
4. Reload the frontend to verify reconnection with the same session. A second controller or another session's token must not acquire it.
5. End the session and create another. Close a tab to test disconnect cleanup; use `SESSION_TIMEOUT=30s` for an absolute-expiry check.
6. Optionally run `BROWSER_PATH=/opt/google/chrome/chrome go run ./scripts/smoke http://127.0.0.1:8080` while the server is running.

## Known limitations

Linux and native Chromium/Chrome are required. Rendering is 1280×800 JPEG at up to 4 fps, with no audio/video transport, tabs, transfers, persistent profiles or full remote accessibility/IME support. Website plain WebSockets are blocked; secure WebSockets can tunnel through checked TLS connections. The service remains local development software without public accounts, TLS deployment or per-worker OS quotas. Some sites and browser shortcuts will not work. Sessions disappear on restart. A hard parent crash can leave an empty private IPC directory under `/tmp`, although the browser namespace/profile is destroyed. See the README for resource and Docker namespace requirements.

## Phase 4 — approval required before implementation

Add one remote country worker using authenticated transport and a verified egress location, retaining the current token, cleanup and connection-time destination policy. Add worker health and an end-to-end geographic verification test. Expand the existing configuration only after the real infrastructure is ready. No Phase 4 work has been implemented.
'''
report.write_text(text)
print('Journal command blocks:',len(commands))
print('Project files:',len(paths),'Modified:',len(changed),'Created:',len(created))
PY
python3 /tmp/global-browser-handoff.py
```

