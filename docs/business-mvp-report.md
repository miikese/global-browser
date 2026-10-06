# Global Browser business MVP — completion report

Verified on 6 October 2026 (Africa/Casablanca). The existing Go API, embedded viewer, isolated Chromium worker and Webshare routing were extended in place. Proxy credentials and saved routing settings were not changed. The existing protected SUPER_ADMIN account was imported with its original bcrypt hash and ID.

## Results

PASS below means the listed behavior was checked using the deterministic server tests and, where described, real Chromium or live configured proxies. It is not a claim that every external website accepts datacenter egress.

| Check | Result |
| --- | --- |
| Signup | PASS |
| Login | PASS |
| Account page | PASS |
| Free mode | PASS |
| Configurable free days | PASS |
| Free daily limit | PASS |
| Free session duration | PASS |
| Free concurrent limit | PASS |
| Free expiry enforcement | PASS |
| NGN pricing | PASS |
| USD pricing | PASS |
| Admin price editing | PASS |
| Plans | PASS |
| Subscriptions | PASS |
| Manual activation | PASS |
| Subscription expiration | PASS |
| Notifications | PASS |
| 3-day reminder | PASS |
| 1-day reminder | PASS |
| Expiry reminder | PASS |
| Admin dashboard | PASS |
| User management | PASS |
| Audit log | PASS |
| SUPER_ADMIN | PASS |
| US routing | PASS |
| UK routing | PASS |
| DE routing | PASS |
| ES routing | PASS |
| JP routing | PASS |
| Browser controls | PASS |
| Session cleanup | PASS |
| Mobile UI | PASS |
| Security | PASS |
| go test ./... | PASS |
| go vet ./... | PASS |
| Python helper tests | PASS — 20 tests |
| Quota/lifecycle race checks | PASS — focused accounts and sessions tests |
| Cloudflare origin/trusted HTTPS proxy compatibility | PASS — transport regressions |
| Live Cloudflare Quick Tunnel | NOT TESTED — no tunnel was running or installed during this session |
| Real payment processing | Intentionally not implemented |
| Automatic recurring billing | Intentionally not implemented |
| Email delivery | EMAIL_READY architecture only; IN_APP implemented |

## Evidence and scope

- `go test ./...` passed across every package, including routing fallback, SSRF/public-address validation, authentication and new business tests. `go vet ./...` and formatting/diff checks passed.
- `GLOBAL_BROWSER_INTEGRATION=1 BROWSER_PATH=/opt/google/chrome/chrome go test -v ./internal/api -run TestRealAccount -timeout 3m` passed signup, login, logout, account, notifications/read state, Admin plan creation, NGN/USD display, free-day editing and mobile layout.
- The real viewer regression passed address navigation, Back, Forward, Reload, clicking, typing, scrolling, blocked-site recovery, SSRF rejection, frontend reconnect, End Session and cleanup. The isolated Chromium worker regression passed separately, including navigation timeout and a stalled resource. Chromium suites are best run sequentially on this device.
- Live QA used a temporary database and temporary password, verified each configured region through the real sandboxed worker, read an actual image frame, and deleted each session. Production owner/account/settings data was not altered by QA.
- Reminder tests cover 3-day, 1-day, expiry and configurable 7-day windows, repeated processing, private ownership, unread counts, mark-read and mark-all-read. Subscription reminders and persistent EXPIRED status were also checked.
- Quota tests cover concurrent pending launches, completed daily usage, restart persistence, failed-launch release, configured duration and access-expiry cleanup. SUPER_ADMIN exemption is checked alongside global resource and SSRF enforcement.
- Payment-adapter tests reject unverified success, unsigned webhook fixtures, mismatched amount/currency, and duplicate activation. No payment HTTP endpoint/provider has been enabled.

| Live route | Observed country | Observed public IP | Rendered page | Cleanup |
| --- | --- | --- | --- | --- |
| US | US | 198.23.243.226 | Example Domain | PASS |
| GB (UK) | GB | 31.59.20.176 | Example Domain | PASS |
| DE | DE | 31.58.9.4 | Example Domain | PASS |
| ES | ES | 64.137.96.74 | Example Domain | PASS |
| JP | JP | 142.111.67.146 | Example Domain | PASS |

These are session-start observations. No Poland route was added. Routing-primary HTTP 429, timeout, temporary 5xx and invalid responses retain the same-proxy fallback to IPWhois; country equality remains required.

## Database changes

Migration: `internal/accounts/migrations/001_business.sql`.

New tables: users, plans, subscriptions, payments, notifications, system_settings, usage_records, admin_audit_logs, schema_migrations and payment_events. User records now include updated_at, free_started_at, free_expires_at and complimentary access. Existing private JSON accounts import atomically once; the original accounts.json is retained as a private recovery copy. SQLite is authoritative afterward. Foreign keys, unique normalized emails, one active subscription per user, unique payment references/events and reminder deduplication are enforced.

The live database is `data/global-browser.sqlite`, mode 0600, in a mode-0700 directory. Business settings are stored there, not in `.env`. Login sessions remain ephemeral. An exclusive server lease prevents a second server from resetting live usage, while the owner CLI can still run. No database, hash, token, cookie, credential or `.env` file is included in the source commit.

## Running app and URLs

The `global-browser.service` user unit is enabled and running, with restart on failure. It uses the current project's private `.env` parser and the compiled embedded server. Service startup and the HTTP health endpoint were verified.

- Browser/Home: http://127.0.0.1:8080/
- Signup: http://127.0.0.1:8080/signup
- Login: http://127.0.0.1:8080/login
- Account: http://127.0.0.1:8080/account
- Pricing: http://127.0.0.1:8080/pricing
- Notifications: http://127.0.0.1:8080/notifications
- Admin: http://127.0.0.1:8080/admin

Current business setup: free mode is disabled and there are no paid plans/prices. Admin chooses the free duration/allowances and independent NGN/USD prices. The owner retains unrestricted application entitlement subject to infrastructure/security controls. Actual payments are not implemented; subscriptions are activated manually by an administrator.

```sh
# Foreground with existing .env settings:
BROWSER_PATH=/opt/google/chrome/chrome ./scripts/run-local.sh
# Install/rebuild and keep running on the device:
./scripts/install-local-service.sh
systemctl --user status global-browser.service
systemctl --user restart global-browser.service
# Stop when desired:
systemctl --user stop global-browser.service
```

User services start with the user's systemd session. Running before login requires host-level lingering; the installer does not change that setting. The current service continues after the terminal closes. Its unit file is in the user's systemd configuration, outside the repository; the reproducible installer is checked in.

## Git delivery

Branch: main. The starting worktree was clean. Source changes are committed with a clear business-MVP message; the final commit SHA and remote verification are supplied in the final handoff. The connected GitHub account has write access to miikese/global-browser. Native HTTPS Git credentials and SSH identities are unavailable, so authenticated GitHub object APIs and a checked fast-forward ref update are used for publication. No force push or remote configuration change is used. Inspect the delivered commit with `git log -1 --format=%H` and working tree with `git status --short`.

## Files created

- `docs/business-mvp-report.md`
- `internal/accounts/business.go`
- `internal/accounts/business_test.go`
- `internal/accounts/database.go`
- `internal/accounts/migrations/001_business.sql`
- `internal/accounts/notifications.go`
- `internal/accounts/payments.go`
- `internal/accounts/usage.go`
- `internal/api/business.go`
- `internal/api/business_integration_test.go`
- `internal/api/business_test.go`
- `internal/api/csrf.go`
- `internal/payments/provider.go`
- `internal/payments/provider_test.go`
- `scripts/install-local-service.sh`
- `scripts/liveqa/main.go`
- `scripts/run_installed.py`
- `web/public/pages.html`
- `web/public/pages.js`
- `web/public/shared.js`

## Files modified

- `.dockerignore`
- `.env.example`
- `.gitignore`
- `README.md`
- `cmd/server/main.go`
- `go.mod`
- `go.sum`
- `internal/accounts/store.go`
- `internal/accounts/store_test.go`
- `internal/api/api.go`
- `internal/api/auth.go`
- `internal/api/auth_test.go`
- `internal/api/origin_test.go`
- `internal/api/proxy.go`
- `internal/sessions/service.go`
- `scripts/webshare_env.py`
- `web/embed.go`
- `web/public/admin.html`
- `web/public/admin.js`
- `web/public/app.js`
- `web/public/index.html`
- `web/public/styles.css`

## Remaining limitations

- Datacenter proxy IPs may be rejected by websites; matching geographic egress does not guarantee website acceptance. Only Example Domain was checked live in all five countries during this session. Prior Peacock/BBC observations remain historical, not fresh certifications.
- Cloudflare Quick Tunnel is for testing and its URLs are temporary. No live tunnel was started here. Configure the current exact HTTPS origin and explicitly trusted proxy peer when starting one; wildcard trycloudflare origins remain forbidden.
- Actual payment processing, external email delivery, automatic recurring billing and self-service paid checkout are intentionally absent. The generic adapter and verified-settlement path are prepared for a provider chosen later.
- New business settings need Admin configuration before public users receive a trial or available paid offer. Existing user expiry dates are not silently rewritten.
- Plan/free duration and concurrent allowances remain bounded by infrastructure safety ceilings. Plan edits affect new subscriptions; existing subscriptions keep their purchased snapshot. Exact expiry changes or restoration affect future launches; reducing/removing access also terminates existing sessions where applicable.
- One local browser server per SQLite database is supported. No horizontal scaling is introduced. Audit/notification lists show the latest 200 entries; delivery polling runs once per minute and days/usage use UTC.
- The existing low-frame-rate canvas viewer keeps its original media, mobile text input, screen-reader, download and single-page limitations. No new browser, anti-bot, CAPTCHA or website-access bypass features were added.
