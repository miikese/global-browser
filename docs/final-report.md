# Final MVP and deployment preparation checks — 2026-10-05

Continued the existing working tree at `9eb1574`, retaining its browser, routing, deployment and authentication changes. Finished the account/SUPER_ADMIN implementation and verification without resetting or replacing prior work. No new country, payment feature or deployment was introduced. The only enabled regions remain US, GB, DE, ES and JP; every other existing entry is disabled and displays “Not configured”.

## Authentication completion

The protected owner email is `emmanlemichel2019@gmail.com`. The real runtime owner has not been created because its password must be entered privately by the operator. Run exactly:

```sh
./scripts/create-owner.sh
```

The helper passed a real-terminal check against temporary private account storage: password and confirmation echo were disabled, output contained no password, the saved account had the required email/SUPER_ADMIN role, and storage contained a bcrypt hash with mode-0600 files in a mode-0700 directory. Noninteractive execution fails before creating the owner. No Docker daemon commands were attempted.

The current regression suite verifies login, cookie flags, logout/expiry/rotation, protected owner restrictions, USER/ADMIN/SUPER_ADMIN account permissions, revocation of existing controllers, session counts, all five owner regions, normal-user quotas, owner quota bypass, global capacity and SSRF enforcement. Normal users cannot reach any admin endpoint or dashboard, or read/delete/control another account's session even with its valid capability token. SUPER_ADMIN can list accounts, manage permitted USER/ADMIN accounts and inspect or terminate sessions; it retains all global safety protections.

Account authority is rechecked under the database lock so a stale administrator cannot mutate accounts after being disabled or demoted. Persistent account storage uses private atomic writes and an OS lock shared by the server and owner CLI. Browser/login sessions remain ephemeral. The existing diagnostic scripts now prompt privately for login; their session cleanup carries the login cookie.

`.env`, account databases, profiles and other runtime files remain ignored and excluded from images. The project secret scan found no real passwords, Webshare credentials, access tokens, cookies or private keys in project files. Local `.env` and live Webshare credentials/endpoints are absent; the existing five-region setup was preserved.

| Current check | Result |
| --- | --- |
| Authentication and protected owner | PASS — password hashing, private persistence, login/logout/expiry, HTTPS cookie flags and revocation |
| SUPER_ADMIN and admin access | PASS — permitted account/session management, all five regions, user quota bypass, retained global/SSRF protections |
| Session ownership | PASS — HTTP and WebSocket rejection of another account, including possession of its valid capability |
| Real Chromium worker | PASS — isolated frames, controls, history, failed-site recovery and cleanup |
| Authenticated main UI and admin dashboard | PASS — real login and owner dashboard, rendered remote frames, controls, navigation, reconnect and End Session |
| Owner helper | PASS — real private terminal with temporary storage; noninteractive input rejected |
| Go checks | PASS — `go vet ./...` and `go test ./...` |
| Race coverage | PASS — all packages verified; corrected short-login expiry fixture rerun in the accounts package |
| Python helpers | PASS — 13 tests |
| Secret and configuration checks | PASS — ignored runtime storage, no real secrets found, five existing regions preserved |

Chromium checks were run sequentially with `GOMAXPROCS=2` and `GOMEMLIMIT=128MiB` on this resource-constrained host. The UI test and standalone smoke now focus the address field before setting it, matching a real user's editing behavior and preventing incoming frame state from overwriting test input. Race instrumentation made bcrypt setup slow enough to reach the default test timeout; the extended race command below was used. That run exposed a timing assumption in the short-login expiry fixture: a login can already have expired before its immediate authentication check. The corrected accounts package passed its race rerun; all other packages passed the extended run, including the API in about ten minutes. Final ordinary Go tests and vet passed on the completed tree.

The application fixes and deployment configuration are ready for real-server testing. **Five-region MVP certification remains blocked:** this checkout has no `.env` and no exported Webshare credentials or country proxy endpoints. Prior routing results do not replace current live verification. Local-mode results below do not certify geographic routing.

| Region | Proxy authentication | Observed IP | Observed country | Current status |
| --- | --- | --- | --- | --- |
| US | Not configured | Not observed | Not observed | FAIL — unverified |
| GB | Not configured | Not observed | Not observed | FAIL — unverified |
| DE | Not configured | Not observed | Not observed | FAIL — unverified |
| ES | Not configured | Not observed | Not observed | FAIL — unverified |
| JP | Not configured | Not observed | Not observed | FAIL — unverified |

## Prior local browser and deployment checks

The following records from the earlier run are preserved as historical evidence. Current authentication checks above and the final verification commands below supplement them; they do not certify live Webshare routes. The prior run started the application through `scripts/run-local.sh` at its default local origin.

| Check | Result and evidence |
| --- | --- |
| Health and regions | PASS — HTTP 200; exactly five active regions |
| Main UI and assets | PASS — loaded in real Chromium; no JavaScript exceptions |
| Remote display | PASS — real worker, authorized WebSocket and visible canvas pixels; screenshot captured |
| Address navigation | PASS — example.com → example.org → example.com; history and reload |
| Click, typing and scroll | PASS — actual viewer controls against controlled HTTP pages, with page state changes verified |
| Back, Forward and Reload | PASS — public HTTPS smoke and controlled viewer tests |
| Failed-site recovery | PASS — controlled HTTP 403/404 and stalled navigation; same Chromium session accepts another URL |
| Navigation completion | PASS — document readiness completes despite a stalled image; timeout remains bounded and does not cancel browser lifetime |
| End Session and reconnect | PASS — frontend reconnect and explicit deletion; normal smoke process exit |
| Cleanup | PASS — real worker exits, IPC directory removed, no test browser workers remain |
| Four-session capacity | PASS — four real Chromium sessions with frames; fifth rejected; deletion allows a replacement |
| Timeout capacity release | PASS — connected real session expires; replacement session succeeds |
| Graceful shutdown | PASS — SIGINT normal exit; SIGTERM with active Chromium/WebSocket closes resources and HTTP server |
| Verification fallback | PASS — deterministic transport checks: primary first, 429/timeout/5xx/unusable response fallback; mismatch/authentication/private observation/redirect fail closed |
| SSRF | PASS — live creation rejects localhost, loopback, metadata, private/link-local IPv4/IPv6, file, invalid and unsupported schemes; address-bar and DNS/rebinding regressions also covered |
| Rate limiting | PASS — bounded configurable token buckets; health remains available |
| Session security | PASS — random tokens, ownership, authorization, origin/body/message limits, secret-safe errors; trusted forwarding checks |
| Formatting | PASS — gofmt and git diff whitespace checks |
| go vet ./... | PASS |
| go test ./... | PASS |
| go test -race ./... | PASS |
| Python checks | PASS — 10 existing helper tests |
| JavaScript standalone check | SKIPPED — NODE.JS NOT INSTALLED; actual UI JavaScript ran without exceptions |
| Docker configuration | READY — static review only |
| Docker execution | SKIPPED — NO DAEMON ACCESS |
| Environment configuration | READY — runtime secrets, configurable binding, port, proxy trust, limits and timeouts |
| HTTPS/reverse proxy and WSS | READY — same-origin URLs and configured trusted peers; HTTPS-forwarding WebSocket test passes; real domain/TLS still needs operator verification |
| Health endpoint | PASS — safe liveness response; no routing credentials exposed |

## Main changes

Address navigation waits for the matching new document's readiness instead of every resource's full load. Navigation deadlines remain separate from Chromium lifetime. Website failures retain the session and produce a useful destination error. Main-document HTTP/network failures have distinct categories, without treating iframe/subresource failures as whole-page failures.

WebSocket readers and command handlers cancel and finish before a controller releases the session. Server shutdown also closes unauthenticated upgraded connections. Session cleanup remains tracked until the worker has stopped, so capacity and service shutdown cannot complete prematurely.

Routing verification tries the configured primary first and permits a fallback only for temporary or unusable-provider failures. Country mismatches and proxy authentication failures cannot be concealed by fallback. Verification still occurs over the same selected, IP-pinned proxy path used by Chromium.

Deployment settings, Docker exclusions/runtime, Compose shutdown grace, trusted forwarding and the Nginx template are documented in [deployment.md](deployment.md). No infrastructure was purchased or deployed. Docker build/run and Nginx syntax/runtime execution could not be tested here; Docker daemon access and an installed Nginx binary are unavailable.

## Repeating checks

Use the pinned Go toolchain from `go.mod` and an installed native Chromium executable. Start the existing application:

```sh
./scripts/create-owner.sh
./scripts/run-local.sh
```

Use the origin reported by its configured listener. The successful public-page check in this checkout was:

```sh
BROWSER_PATH=/opt/google/chrome/chrome go run ./scripts/smoke http://127.0.0.1:8080 --public-only
GOMAXPROCS=2 GOMEMLIMIT=128MiB GLOBAL_BROWSER_INTEGRATION=1 BROWSER_PATH=/opt/google/chrome/chrome go test -p 1 -v ./internal/worker ./internal/api -timeout 3m
go vet ./...
go test ./...
go test -race -p 1 -timeout 20m ./...
python3 -m unittest discover -s scripts -p 'test_*.py'
```

After configuring credentials locally with `scripts/configure-webshare.sh`, restart in Webshare mode and run `scripts/check-webshare.py` against the configured origin. Complete the rendered public-page smoke separately for each of US, GB, DE, ES and JP using `REGION`. A region passes only after authentication, matching public IP/country, Chromium startup, example.com load and visible display all succeed. The HTTP diagnostic reports routing metadata only and cannot certify a rendered page.

Select a Linux server/domain, provision protected runtime settings, create the owner privately, configure HTTPS and application access, verify the exact trusted proxy peer, then perform Docker/sandbox/WSS and all five routing checks on that host. Repository `.env` files must remain ignored and excluded from images. Push normally once GitHub authentication is available; never force push.
