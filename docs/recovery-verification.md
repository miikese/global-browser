# Global Browser recovery and verification — 8 October 2026

The current repository was reviewed and extended in place. Initial branch: `main`; initial commit: `f37bad1` (`fix: use native Chromium executables consistently`). The clone had a clean working tree and no staged changes. Accounts, business settings, subscriptions, notifications, routing, browser controls and earlier reports were already committed. No reset, clean, forced checkout, force push, deployment, purchase or payment-gateway connection was performed.

## Recovery

| Check | Result | Evidence |
| --- | --- | --- |
| Existing implementation present | YES | Account/business MVP and runtime improvements exist in the original commit history. |
| Uncommitted work preserved | PASS | Initial `git status`, full unstaged and staged diffs were clean; there was no local uncommitted work to recover. |
| Secret review | PASS within scan scope | 372 distinct historical objects and current tracked/untracked files reviewed for recognizable private keys/access tokens and tracked `.env`; no findings. Private configuration, databases, profiles and build output stay ignored. |

This fresh clone cannot recover unpushed files that exist only on another computer or in another checkout. Earlier live-routing results were preserved as historical reports, without treating them as new verification.

## Accounts and business

PASS here means deterministic backend tests and/or the real Chromium UI tests verified the listed behavior.

| Check | Result |
| --- | --- |
| Signup, normalized/duplicate emails, password validation and USER-only registration | PASS |
| Login/logout, password hashing, sessions and cookies | PASS |
| Account page, expiry/access information and allowance display | PASS |
| Admin dashboard, user management, plan forms and free-mode forms | PASS |
| SUPER_ADMIN entitlement with infrastructure/security limits retained | PASS |
| Configurable free mode/days and fixed registration expiry | PASS |
| Free expiry blocking new browsers while preserving account access | PASS |
| Atomic daily/concurrent usage limits and persistent usage | PASS |
| Independent NGN and USD integer prices and public pricing toggle | PASS |
| Plans, disabled-plan visibility and subscription snapshots | PASS |
| Manual activation, cancellation, restoration and expiry | PASS |
| In-app notifications, ownership, read/read-all and idempotent reminders | PASS |
| Audit log and authorization | PASS |
| Provider abstraction and verified/idempotent payment settlement tests | PASS |
| Live payments/email delivery | NOT CONNECTED, as requested |

Existing security suites cover CSRF, exact origins, trusted forwarding peers, rate limiting, public-address/SSRF validation, SQL parameterization and redaction. The browser's isolation and proxy verification were retained.

## Browser runtime

| Check | Result | Evidence |
| --- | --- | --- |
| Foreground Chromium | PASS | Native Chrome controls/frame/cleanup integration tests; `run-local.sh` listened on `127.0.0.1:8080` in the available local routing configuration. |
| Detached background Chromium | PASS | Background start/status/restart/stop, matching configuration and a detached native sandbox/frame/cleanup self-test. |
| Systemd user-service Chromium | FAIL on this host | Bubblewrap reported `loopback: Failed RTM_NEWADDR: Operation not permitted` in the user manager's default AppArmor context. The service preflight returns `SERVICE_SANDBOX_RESTRICTION`. |
| Same foreground/background configuration | PASS | Both use the shared private environment loader and preserve `BROWSER_PATH=/usr/bin/google-chrome`. |
| Browser self-test | PASS | Native binary, bubblewrap, user namespaces, writable temp storage, actual blank-page frame and cleanup. |
| Safe launch diagnostics | PASS | Bounded private stderr classification and tests proving raw website/environment contents are excluded. |

The detached launcher inherits the same permitted execution context as the working foreground shell. It does not change AppArmor profiles, add privileges, disable namespaces or add `--no-sandbox`. Runtime state/logs are private; shutdown verifies executable ownership, PID birth time and a Linux pidfd before signalling. The systemd service remains available for compatible hosts and runs its runtime preflight before starting. The detached launcher does not provide automatic restart or boot-time startup.

## Routing and compatibility

| Check | Result | Evidence |
| --- | --- | --- |
| US | NOT TESTED live | This clone has no `.env`, Webshare credentials or US endpoint. |
| GB | NOT TESTED live | No configured credentials/GB endpoint. |
| DE / ES / JP | NOT TESTED live | No configured credentials/endpoints. |
| Verification fallback and country equality | PASS in tests | Same-route fallback after temporary/429 failures; mismatches fail closed. |
| Poland | DISABLED | No unverified country was enabled. |
| Clicks, typing, scrolling, navigation/history/reload and session cleanup | PASS | Existing real worker/viewer tests. |
| Form submission | PASS | Controlled POST form with actual Chromium input/click/submit behavior. |
| Cookies | PASS for tested cases | HttpOnly session cookie transmission, SameSite=Lax on same-origin form flow, Secure-cookie exclusion over HTTP. Positive HTTPS cookie flows were not separately exercised. |
| Redirects | PASS | Controlled 301/302/303/307/308 flows. |
| XHR/fetch and local/session storage | PASS | Controlled fixtures through the configured egress bridge. |
| WebSocket proxying | PASS for tested cases | Actual Chromium `ws://` CONNECT on port 80, upgrade/tunnel transport, destination rejection and socket cleanup. Existing HTTPS/WSS tunnel remains; a separate live WSS site was not tested. |
| Popups/new tabs | PASS | Visible popup, tab switching/closing, explicit opener behavior, default noopener behavior and enforced four-tab limit. |
| Direct traffic escape | PASS within isolation tests/review | `--unshare-all`, DNS/proxy flags and all controlled requests through the egress bridge; no live regional IP comparison was possible. |
| Site-error/console diagnostics | PASS | Safe per-tab error summaries, HTTP rejection distinct from proxy/network failure, bounded storage and privacy tests. |

No third-party signup, streaming playback or anti-fraud acceptance is claimed. No CAPTCHA, proxy/VPN rejection, geographic controls or access controls were bypassed. Native Chromium remains responsible for browser cookie, TLS and same-origin rules.

## Deployment preparation

| Check | Result | Evidence |
| --- | --- | --- |
| amd64 build/runtime | PASS | Native server build and real Chromium runtime checks on this Linux host. |
| arm64 Go build | PASS | `GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go build`; output verified as an AArch64 ELF executable. |
| arm64 browser/runtime | NOT TESTED | No ARM64 host is available. Native Debian Chromium can be selected explicitly. |
| Docker execution | NOT TESTED | Current user cannot access the Docker daemon. Non-root runtime/persistent volume and existing sandbox requirements were reviewed; native liveness probe added. |
| Reverse proxy / HTTPS | Configuration reviewed; live deployment NOT TESTED | Existing Nginx HTTPS/WebSocket template retained; origin/trusted-proxy tests pass. No domain/server was deployed. |
| Production environment example | PASS | Infrastructure/secrets reference added without credentials; business values remain database controlled. |

## Quality and handoff

- `gofmt` and `git diff --check`: PASS.
- `go test ./...`: PASS.
- `go vet ./...`: PASS.
- Python helper tests: PASS (26 tests).
- Opt-in real Chromium worker and API tests: PASS, including account/admin/mobile UI and the new compatibility/tab-limit tests.
- Race detector for worker, egress, accounts and sessions: PASS.
- Foreground/background probes used temporary account/runtime directories and were stopped afterward. Existing user configuration and account data were untouched.

New work includes browser self-test/launch diagnostics, shared runtime selection, safe detached background management, bounded popup/tab support, WebSocket egress compatibility, private site-error summaries, production environment documentation and a native Docker liveness probe. The final commit/push and clean-tree status are reported in the handoff.
