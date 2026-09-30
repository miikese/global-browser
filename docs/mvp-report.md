# MVP continuation report — 2026-09-30

## Status and previous state

Continued the existing project at `f2d38b9` with a clean working tree. Existing Phase 1–3 code already supplied the Go API, region registry, SSRF policy, isolated real Chromium worker, canvas/WebSocket controls, tokens, cleanup, responsive frontend, tests and backup tooling. None was rebuilt. The original commit's tests passed in a temporary `git archive` checkout.

The local MVP works. Configurable HTTPS CONNECT regional routing is implemented and tested with controlled transports; **live geographic routing remains local-only because no authorized regional infrastructure or credentials are configured**. No real-country verification is claimed.

## Completed

- Generic routing provider, environment-only gateway map and per-session route selection.
- Public destination DNS validation and pinned IP CONNECT targets; gateway credentials stay outside Chromium.
- IP/country verification over the selected route; missing configuration, mismatches and verification failures fail closed.
- Routing status in session responses and frontend; accurate local-mode notice.
- Light/dark/system themes, visible mobile countdown and expiration warning.
- Last-activity metadata and lifecycle/navigation logs without secrets or form contents.
- Extended real-browser smoke checks for pointer clicking, typing, scrolling and JavaScript exceptions; smoke failure now runs deferred frontend cleanup.
- Repeatable live HTTP/security/region/abandonment script.
- README, environment reference and Compose routing configuration.

## Test results

| Check | Result |
| --- | --- |
| Original commit `go test ./...` | Passed in isolated archive |
| `gofmt -l cmd internal web scripts/smoke` | Empty output |
| `go build -o bin/server ./cmd/server` | Passed |
| `go test ./...` | Passed |
| `go test -race ./...` | Passed |
| `go vet ./...` | Passed |
| Python backup tests | All 6 passed |
| Live health, regions, frontend | HTTP 200; all 11 required regions present |
| Real Chromium example.com | Created session, loaded title and streamed display |
| Navigation/history/reload | Passed |
| Remote click/type/scroll | Passed; fixture title changes verified through stream |
| Frontend reload/reconnect | Passed |
| Frontend JavaScript exceptions | None during successful complete smoke run |
| US and JP selection | Real create/delete passed, correct local-mode metadata |
| Connected absolute expiration | Real connected WebSocket session ended with reason `expired` |
| Shutdown/process cleanup | Active-session shutdown tested; no remaining test Chromium or browser-worker processes |
| Abandonment | Real session removed after configured 6-second disconnect grace |
| Unsafe targets | Loopback, localhost, metadata, RFC1918, file scheme and invalid URL rejected with HTTP 400 |
| Routing tests | Missing/malformed gateways, blocked targets, pinned CONNECT/authentication, tunnel bytes, valid observation, mismatched country, private/invalid IP, malformed response |
| Live regional infrastructure | Not tested: no provider configuration supplied |
| Docker | Not run; native Linux runtime tested |

Two repeat UI runs timed out (one after the initial page, one during session creation). The machine was using substantial swap. A bounded final run with `MAX_SESSIONS=1 NAVIGATION_TIMEOUT=60s GOMAXPROCS=2` passed every expanded UI check. Earlier build/test attempts overlapped source edits while first-time toolchain/race builds were running and failed on inconsistent package snapshots; fresh final runs after edits passed. No failing result was suppressed.

The API retains its existing `status: ready` for an active loaded browser to preserve compatibility. The UI displays Connected when its controller is active.

## Commands

```sh
# From /home/student/global-browser
gofmt -w cmd internal web scripts/smoke
go build -o bin/server ./cmd/server
go test ./...
go test -race ./...
go vet ./...
python3 -m unittest discover -s scripts -p 'test_*.py'
git diff --check

# Main local server (settings used in the complete final UI run)
MAX_SESSIONS=1 NAVIGATION_TIMEOUT=60s GOMAXPROCS=2 ./bin/server
# Separate terminal
GOMAXPROCS=2 GOMEMLIMIT=256MiB BROWSER_PATH=/opt/google/chrome/chrome go run ./scripts/smoke http://127.0.0.1:8080

# Separate short-timeout server
LISTEN_ADDR=127.0.0.1:8081 MAX_SESSIONS=1 NAVIGATION_TIMEOUT=60s SESSION_TIMEOUT=30s DISCONNECT_TIMEOUT=6s GOMAXPROCS=2 ./bin/server
python3 scripts/check-local.py http://127.0.0.1:8081 --timeout-check
```

The initial live HTTP/security checks were also run using Python urllib directly. A temporary Go WebSocket client checked absolute expiration while connected. Targeted SIGTERM shutdown was used on test servers. No unrelated Chrome processes were stopped.

## Start and manually test

```sh
cd /home/student/global-browser
MAX_SESSIONS=1 NAVIGATION_TIMEOUT=60s GOMAXPROCS=2 go run ./cmd/server
```

Open http://127.0.0.1:8080 (http://localhost:8080 also works when localhost resolves to IPv4). A test server may already be listening; use it or stop it before running another on that port.

1. Choose a theme, enter `https://example.com`, select Japan, click Open Browser.
2. Check Example Domain appears inside the canvas, JP is retained and local routing is stated.
3. Navigate to `https://example.org`; test Back, Forward and Reload.
4. Use a public form to test clicking, typing and scrolling. Escape releases display keyboard focus.
5. Try `http://127.0.0.1` in the remote address bar; expect a blocked-destination error.
6. Reload the Global Browser tab and verify reconnection.
7. Click End session; open another country to repeat.
8. For abandonment, use the separate short-timeout server command and close the tab. For absolute timeout, keep the tab connected and wait 30 seconds.

## Regions

US United States; GB United Kingdom; CA Canada; DE Germany; FR France; NL Netherlands; JP Japan; SG Singapore; AU Australia; ZA South Africa; NG Nigeria. All remain configuration-driven in `configs/regions.json`; no regional credentials were added.

## Dependencies, security and limitations

Native runtime: Linux, non-root user, Go/toolchain from go.mod, non-Snap Chromium/Chrome, bubblewrap, working user/network namespaces, certificates and fonts. These were already installed; no system package changes were made. No paid credentials are needed locally.

Real routing needs an authorized HTTPS CONNECT proxy per desired gateway (IP-literal CONNECT on 80 and 443), credentials in `EGRESS_GATEWAYS`, and a reachable HTTPS verification endpoint returning `ip` and `country_code`. The provider and geolocation service are trusted; verification is a session-start observation. Rotating egress may subsequently change. DNS resolution stays local. HTTP-only and SOCKS proxies are not supported.

SSRF restrictions, Chromium sandboxing, context/profile isolation, temporary capability tokens and same-origin controls remain enabled. No debug endpoint is exposed by the application. No CAPTCHA/verification bypass, fingerprint evasion, TLS bypass, credential interception or DRM bypass was added. `.env` remains ignored.

Existing limitations remain: low-frame-rate image display without audio/video, single page, no uploads/downloads/popups, limited mobile text/IME and accessibility, no persistent sessions/accounts or production deployment hardening. Docker remains unverified. Keep the service on loopback.

Recommended next step: configure one authorized stable regional gateway and run a real IP/country verification before claiming that country is live. No further major phase was started.

## Files created and modified

Created: `internal/routing/routing.go`, `internal/routing/routing_test.go`, `scripts/check-local.py`, `docs/mvp-report.md`.

Modified: `.env.example`, `README.md`, `cmd/server/main.go`, `docker-compose.yml`, `internal/api/api.go`, `internal/browser/browser.go`, `internal/config/config.go`, `internal/config/config_test.go`, `internal/egress/proxy.go`, `internal/sessions/service.go`, `internal/worker/local.go`, `scripts/smoke/main.go`, `web/public/app.js`, `web/public/index.html`, `web/public/styles.css`, `web/public/viewer.js`.

## Full source tree

Generated executable `bin/server`, ignored caches and `.git` internals are excluded.

```text
global-browser/
  .dockerignore
  .env.example
  .gitignore
  Dockerfile
  README.md
  cmd/server/main.go
  configs/regions.json
  docker-compose.yml
  docs/backups.md
  docs/mvp-report.md
  docs/phase3-commands.md
  docs/phase3-report.md
  go.mod
  go.sum
  internal/api/api.go
  internal/api/api_test.go
  internal/api/stream.go
  internal/api/stream_test.go
  internal/browser/browser.go
  internal/browser/browser_test.go
  internal/browser/control.go
  internal/browser/control_test.go
  internal/browser/mock.go
  internal/config/config.go
  internal/config/config_test.go
  internal/egress/proxy.go
  internal/egress/proxy_test.go
  internal/regions/regions.go
  internal/regions/regions_test.go
  internal/routing/routing.go
  internal/routing/routing_test.go
  internal/security/url.go
  internal/security/url_test.go
  internal/sessions/lifecycle_test.go
  internal/sessions/service.go
  internal/sessions/service_test.go
  internal/worker/chromium.go
  internal/worker/local.go
  scripts/backup.py
  scripts/check-local.py
  scripts/install-backup-timer.sh
  scripts/smoke/main.go
  scripts/test_backup.py
  web/embed.go
  web/public/app.js
  web/public/country.js
  web/public/index.html
  web/public/styles.css
  web/public/viewer.js
```
