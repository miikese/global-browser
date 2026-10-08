# Local setup and browser recovery verification

Verified on 8 October 2026 on Linux amd64, as the existing unprivileged user. Private `.env`, account data and proxy settings were retained. Existing uncommitted account/login/UI edits are excluded from this source change.

## Compilation

`cmd/server/main.go` dispatches `--check-config` and `--initialize-storage` to `localMaintenance`, implemented in `cmd/server/local.go` in the same `main` package. Go lists `health.go`, `local.go` and `main.go` as compiled files, with no ignored files/build tags. Package builds pass. A single-file invocation omits companion definitions; use `go run ./cmd/server` or the supplied launcher. The original failing invocation was not supplied, so whether it used an incomplete checkout or a single file could not be established independently.

Maintenance uses the existing production configuration, region/router validation, native browser selection and transactional account migrations. It does not start a server, reset usage, supply default passwords or replace owners.

## Disconnection findings

The reported “Connection lost. The abandoned session will close automatically.” message was emitted when the frontend exhausted seven retries. It declared a session closed without checking the authenticated session endpoint, before the default server disconnection grace period necessarily elapsed. `finish()` also left the old canvas/title visible. A single temporary screenshot failure closed the streaming socket, creating additional reconnect attempts. A refresh could encounter the previous controller lease still releasing and incorrectly treat its policy close as final.

The viewer now checks availability with the normal account cookie plus session token, retains retryable sessions through network/API interruptions, and treats authenticated 401/403/404 responses as final. Controls remain disabled until the WebSocket authenticates. Offline refresh preserves the temporary token; delayed recovery callbacks cannot resurrect an ended session. Genuine closure clears the image, title, URL, tabs, controls and stored browser token.

Transient display failures retry on the existing authenticated socket. Actual worker death, account closure, server shutdown, expiry, admin termination and abandoned-session cleanup still end sessions. HTTP 403/404 are destination diagnostics and do not terminate a healthy browser. New safe stream logs identify transport/heartbeat/ack/queue/shutdown causes without URLs, credentials or tokens.

Previous logs recorded both `disconnected` cleanup and deliberate server shutdowns. Server restarts during setup verification ended active sessions as expected. Those logs cannot establish the initial transport failure for the user's particular Hulu session, and no claim is made that a website restriction was bypassed or that Chromium can survive an actual crash/server restart.

## Results

| Check | Result |
| --- | --- |
| Automatic first-time setup / fresh-clone simulation | PASS |
| Missing/existing `.env`, repeated setup | PASS |
| Existing configuration preservation | PASS |
| Database / business data preservation | PASS |
| Owner account / password hash preservation | PASS |
| Native browser detection / sandbox test | PASS |
| Foreground Webshare startup / local health | PASS |
| Detached background start / graceful restart | PASS |
| systemd user service on this host | FAIL: host policy denies service user namespaces; no security policy was weakened |
| Port conflict vs account/server lock detection | PASS |
| Doctor / private SQLite backup and restore | PASS |
| Backup includes committed WAL and all account tables | PASS |
| Restore rejects live/nonempty storage and existing configuration | PASS |
| Running Rules / README link / documented script commands | PASS |
| `gofmt`, `go build ./...`, `go test ./...`, `go vet ./...` | PASS |
| Python helper suite | PASS: 38 tests |
| Busy display retry / WebSocket recovery regression | PASS |
| Real frontend recovery beyond seven attempts, offline refresh, auth rejection, late callbacks, stale cleanup | PASS |
| Isolated Chromium controls / navigation timeout / HTTP 403 and 404 recovery / cleanup | PASS |
| Real desktop/mobile UI, click/type/scroll/history/reload, refresh/reconnect, End Session | PASS |
| All five configured Webshare country probes | PASS: US, GB, DE, ES, JP |
| Live US: ipwho.is → example.com in one session | PASS |
| Live US: abrupt WebSocket interruption and authenticated reconnection | PASS |
| Live US: reload command and continued frames | PASS |
| Live US: click/type on public httpbin form | PASS: rendered image showed `Global Browser test` in Customer name |
| Live US: End Session / subsequent GET unavailable | PASS |
| SSRF regressions / no direct fallback | PASS |

The first concurrent browser integration attempts failed to launch isolated Chromium while this small host was under memory/swap pressure. Sequential reruns using `GOMAXPROCS=2 GOMEMLIMIT=256MiB` passed. The host's systemd namespace restriction remains; use the documented detached helper when that user-service sandbox preflight fails.

## Relevant verification commands

```sh
go build ./...
go test ./...
go vet ./...
python3 -m unittest discover -s scripts -p 'test_*.py'
GLOBAL_BROWSER_INTEGRATION=1 GOMAXPROCS=2 GOMEMLIMIT=256MiB go test ./internal/worker -run '^TestChromiumNavigationControlsRecoveryAndCleanup$' -count=1 -v
GLOBAL_BROWSER_INTEGRATION=1 GOMAXPROCS=2 GOMEMLIMIT=256MiB go test ./internal/api -run '^TestRealViewerControlsAndFailedSiteRecovery$' -count=1 -v
GLOBAL_BROWSER_INTEGRATION=1 go test ./internal/api -run '^TestViewerRecoveryDoesNotDiscardValidSession$' -count=1 -v
```

Live QA is opt-in and uses an isolated temporary account database, a generated owner password, regular login/CSRF and session authentication, and configured authorized proxies. Its environment must be loaded privately using `runtime_environment`; do not source secrets into a log or pass them on command arguments. `GLOBAL_BROWSER_LIVE_QA=1`, `LIVE_QA_REGION=US`, `LIVE_QA_RECOVERY=1`, and optional `LIVE_QA_INPUT=1` enable the checks in `scripts/liveqa`. `LIVE_QA_BINARY` selects a separately built test server so the main running instance is unaffected.

The staged source was separately built/tested in a temporary Git checkout without the user's unrelated local edits. Private data/configuration was excluded from staging and checked against configured secret values before publication. Git publication results are reported separately after the authenticated branch update is verified.
