# Phase 3 handoff

Phases 2 and 3 extend the existing Phase 1 application. The Go architecture, configured country catalog, URL validation, frontend styling and backup tools are preserved. No geographic routing or Phase 4 infrastructure has been started.

## Project tree

The complete application/source tree follows. Git internals, ignored output and temporary test artifacts are omitted.

```text
global-browser/
├── .dockerignore
├── .env.example
├── .gitignore
├── Dockerfile
├── README.md
├── cmd/
│   └── server/
│       └── main.go
├── configs/
│   └── regions.json
├── docker-compose.yml
├── docs/
│   ├── backups.md
│   ├── phase3-commands.md
│   └── phase3-report.md
├── go.mod
├── go.sum
├── internal/
│   ├── api/
│   │   ├── api.go
│   │   ├── api_test.go
│   │   ├── stream.go
│   │   └── stream_test.go
│   ├── browser/
│   │   ├── browser.go
│   │   ├── browser_test.go
│   │   ├── control.go
│   │   ├── control_test.go
│   │   └── mock.go
│   ├── config/
│   │   ├── config.go
│   │   └── config_test.go
│   ├── egress/
│   │   ├── proxy.go
│   │   └── proxy_test.go
│   ├── regions/
│   │   ├── regions.go
│   │   └── regions_test.go
│   ├── security/
│   │   ├── url.go
│   │   └── url_test.go
│   ├── sessions/
│   │   ├── lifecycle_test.go
│   │   ├── service.go
│   │   └── service_test.go
│   └── worker/
│       ├── chromium.go
│       └── local.go
├── scripts/
│   ├── backup.py
│   ├── install-backup-timer.sh
│   ├── smoke/
│   │   └── main.go
│   └── test_backup.py
└── web/
    ├── embed.go
    └── public/
        ├── app.js
        ├── country.js
        ├── index.html
        ├── styles.css
        └── viewer.js
```

## Files changed

Modified:

- `.env.example`
- `Dockerfile`
- `README.md`
- `cmd/server/main.go`
- `docker-compose.yml`
- `go.mod`
- `internal/api/api.go`
- `internal/api/api_test.go`
- `internal/browser/browser.go`
- `internal/config/config.go`
- `internal/config/config_test.go`
- `internal/security/url.go`
- `internal/security/url_test.go`
- `internal/sessions/service.go`
- `internal/sessions/service_test.go`
- `web/embed.go`
- `web/public/app.js`
- `web/public/index.html`
- `web/public/styles.css`

Created:

- `docs/phase3-commands.md`
- `docs/phase3-report.md`
- `go.sum`
- `internal/api/stream.go`
- `internal/api/stream_test.go`
- `internal/browser/control.go`
- `internal/browser/control_test.go`
- `internal/browser/mock.go`
- `internal/egress/proxy.go`
- `internal/egress/proxy_test.go`
- `internal/sessions/lifecycle_test.go`
- `internal/worker/chromium.go`
- `internal/worker/local.go`
- `scripts/smoke/main.go`
- `web/public/viewer.js`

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
