# Global Browser — MVP

## Quick Start

For an existing installation:

```sh
./scripts/run-local.sh
```

For a fresh clone on supported Linux (Python 3, Go, native Chrome/Chromium and bubblewrap required):

```sh
git clone https://github.com/miikese/global-browser.git
cd global-browser
./scripts/setup-local.sh
./scripts/run-local.sh
```

Setup guides private Webshare configuration and first-owner creation, preserves existing settings/accounts, and validates browser sandboxing. Restore private data before initializing a new installation if you need existing users/subscriptions. After setup, normal restarts need only `./scripts/run-local.sh`.

**[Running Rules — Complete Setup and Troubleshooting Guide](RUNNING_RULES.md)**

Use `./scripts/doctor.sh` for diagnostics and `./scripts/account-backup.sh backup` for private SQLite snapshots. GitHub contains source, not `.env`, accounts or private recovery snapshots.

A Go application with isolated local Chromium sessions and a plain HTML/CSS/JavaScript browser viewer. Enter a public URL, choose a configured region, and control the browser through streamed images and a protected WebSocket.

Deployment preparation and the remaining server setup actions are documented in [docs/deployment.md](docs/deployment.md). The active MVP regions are **US, GB, DE, ES and JP**; other existing countries show **Not configured**.

**Local routing is the default.** Selecting a country does not change the external IP until authorized regional infrastructure is configured and outbound verification passes. Generic HTTPS gateways and Webshare country proxies are supported; no live provider credentials are bundled.

## Accounts, free access and subscriptions

Create an account at `/signup` with an email, password and confirmation. Public signup always creates an enabled **USER**, never an administrator. Email addresses are trimmed and lowercased without provider-specific rewriting. New public passwords require 12–72 UTF-8 bytes and use bcrypt at cost 12. Duplicate normalized emails are rejected. Log in at `/login` or on the browser page, and log out through navigation.

Use `/account` for account status, plan, free and paid expiry dates, days remaining, session allowances, persistent daily usage and recent notifications. Expired accounts can still log in, read notifications and view account/pricing pages. Suspended accounts can do those things too, but cannot start browsers. Disabled accounts cannot log in. An expired free user sees: “Your free access has expired. Choose a plan to continue.”

Run `./scripts/create-owner.sh` in your terminal to create or rotate the protected owner. Its default email is `emmanlemichel2019@gmail.com`; passwords are entered privately, never bundled, logged or passed as command arguments. Existing owner credentials are preserved by the database migration. The server does not create a default owner/password.

`/admin` provides Overview, Users, Plans, Free Mode, Notifications, System, browser sessions and Audit Log. Administrators can search/view accounts, enable/disable/suspend/restore users, extend free or paid access, set exact expiry dates, give complimentary access, assign a plan and manually activate/cancel/suspend/restore subscriptions. ADMIN manages USER accounts; SUPER_ADMIN also manages ADMIN accounts. Client requests cannot create or promote a SUPER_ADMIN, change the protected owner, or change the acting administrator's own role/status. Sensitive business mutations are audited with public before/after values.

Free mode starts **disabled**, with no trial length selected. In Admin → Free Mode, choose the number of free days, daily sessions, session minutes and concurrent sessions, then enable it. These values live in the database. New accounts receive a fixed start/expiry when free mode is enabled. Changing global days does not rewrite existing accounts. Disabling free mode prevents new free sessions without deleting dates; a specific complimentary grant can remain available. Administrators can explicitly adjust existing users' expiry. Daily usage resets at midnight UTC.

Create plans in Admin → Plans. Each plan has a name, description/benefits, duration in days, WEEKLY/MONTHLY/CUSTOM billing period, independent NGN and USD prices, availability and browser limits. `/pricing` displays the configured free offer and enabled plans, with **₦ NGN / $ USD** selection. No plan or price is preselected. Prices are stored as integer kobo/cents, and decimal form inputs are parsed exactly. There is no exchange-rate conversion. Disabled plans are hidden publicly; existing subscriptions retain their purchased plan snapshot and limits.

Subscriptions support PENDING, ACTIVE, EXPIRED, CANCELLED and SUSPENDED. Admin activation is a recorded manual grant, not payment verification. Expired or inactive subscriptions cannot authorize browser launches. Renewal is manual; no automatic charging or recurring billing exists. Browser duration is bounded by the plan/free setting, remaining access and infrastructure timeout. Concurrent limits are bounded by both the business allowance and infrastructure ceilings. Pending launches reserve quota atomically; failed launches release it. Successful daily usage survives logout and restart. Account suspension, disabling and subscription cancellation close existing sessions.

USER controls only their own sessions. SUPER_ADMIN bypasses ordinary application quotas and expiry, while global capacity, authentication, disconnect cleanup, rate limits, origin checks, routing verification, SSRF checks and browser isolation still apply. ADMIN can access browsers without a subscription but remains subject to ordinary infrastructure duration/concurrency limits.

`/notifications` shows private in-app updates and unread counts, with mark-read and mark-all-read actions. Expiry processing runs at startup and every minute. Default reminders are 3 days, 1 day and expiration; administrators configure intervals and expiry notifications. Unique reminder keys prevent duplicates across restarts. A non-intrusive browser/account banner links to plans when access is expiring or expired. IN_APP is implemented; EMAIL_READY is reserved for future delivery, and no external email service is required.

## Personal settings and saved destinations

Open **Settings** from the signed-in navigation, or visit `/settings`. Choose a light, dark or device theme; comfortable or compact spacing; reduced motion; a preferred enabled region; and NGN or USD pricing. Theme and spacing preview immediately. Select **Save changes** to persist your choices to your account. **Restore defaults** updates the form first, so you can review before saving.

The **Launchpad** keeps up to eight named website/region combinations. Add or remove them in Settings → Saved destinations. On the Browser page, **Use destination** prepares the URL and region; **Open Browser** starts the session when you are ready. Preparation does not consume a session. Every launch retains the existing authentication, access, quota, region verification and destination checks. Account preferences cannot change plans or infrastructure settings.

Preferences and destinations are private to the signed-in account and persist in SQLite across server restarts. A transactional second migration adds `user_preferences` without changing existing accounts, password hashes, plans or subscriptions. Only the visual theme is cached in local browser storage; destination lists are fetched from the authenticated API. Device reduced-motion preferences remain respected.

If login reports incorrect credentials on a fresh checkout, create the owner with `./scripts/create-owner.sh` in your terminal. An empty database has no default administrator or bundled password. Use the owner email you selected, then open `/login`; owner setup preserves other accounts and existing business data.

## Database and payment architecture

`ACCOUNT_DATA_DIR/global-browser.sqlite` stores users, plans, subscriptions, payments, notifications, system_settings, usage_records and admin_audit_logs, plus schema_migrations and payment_events. The database and lock files are private; the directory is mode 0700 and database mode 0600. [Migration 001](internal/accounts/migrations/001_business.sql) runs transactionally on startup and imports existing `accounts.json` users, IDs, bcrypt hashes, roles and totals once. The original JSON is retained as a private recovery copy and is no longer authoritative. Back up the complete private data directory while the server is stopped; do not replace a live SQLite file with an old JSON copy.

Login sessions remain ephemeral and use only hashed random tokens in memory. SQLite transactions, SQL parameters, an OS account lock and an exclusive server lease serialize mutations and prevent a second server from resetting live reservations. Only one browser server should use a database. The owner CLI can safely run alongside it. Restart invalidates logins and browser controllers while retaining accounts, subscriptions, prices, notifications, audits and successful usage.

[`internal/payments`](internal/payments/provider.go) defines a provider-independent PaymentProvider with InitializePayment, VerifyPayment, HandleWebhook and Refund. No provider or payment HTTP endpoint is installed. Future initialization must use the server's plan/currency quote; settlement requires verified server-side confirmation, matching provider/reference/amount/currency, unique events and a unique payment-to-subscription link. Webhook adapters must validate signatures against the raw body and enforce their replay window. Card numbers/CVV, webhook bodies and provider secrets are never stored in payment records. Payment secrets belong only in environment configuration. Actual payment processing and email delivery are not implemented yet.

## Keep running on this device

Foreground and background helpers share the `.env` loader, browser selection and startup validation; exported infrastructure values take precedence. Business changes are made in Admin, without editing `.env`. Stop any active foreground/helper instance before installing the service.

```sh
./scripts/install-local-service.sh
systemctl --user status global-browser.service
systemctl --user restart global-browser.service
# Stop when needed:
systemctl --user stop global-browser.service
```

The user service builds the embedded app, starts it in this project directory, restarts after failure and starts with the user's systemd session. It detects native Chrome/Chromium when BROWSER_PATH is unset. It does not change proxy credentials. This keeps the app running after the terminal closes; automatic startup before login requires host-level user lingering, which this installer does not change. After code changes, rerun the installer and restart the service to load the rebuilt binary.

## Start locally

The local worker requires **Linux, a non-root user, bubblewrap, and a non-Snap Chromium or Google Chrome installation**. User and network namespaces must be permitted. Go 1.26 or newer is required; the module selects Go 1.26.8 automatically when an older Go installation supports toolchain downloads. No Node, npm, Playwright driver or Webshare API key is required. An application account is required to open browser sessions.

On Debian:

```sh
# Ask the host administrator to install Chromium, bubblewrap, certificates and fonts.
# This task does not use sudo or change system users/groups.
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
BROWSER_PATH=/usr/bin/google-chrome go run ./cmd/server
```

The executable and its runtime files must be installed under `/usr` or `/opt`. Automatic detection prefers native Google Chrome, then native Chromium. Standard Chrome/Chromium launcher paths are resolved to their native executable, and the worker and browser smoke tests use the same selection policy. Snap launchers and custom shell wrappers are rejected. Sandbox or browser startup failures fail closed; the application never retries without isolation or disables Chromium's sandbox.

To build a binary:

```sh
go build -o bin/server ./cmd/server
./bin/server
```

Run from the project root or set `REGIONS_FILE` to an absolute path. The frontend is embedded in the Go binary. Rebuild/restart after changing it. Stop the server with Ctrl+C; active workers are terminated. Existing [GitHub backup tooling](docs/backups.md) is preserved.

## Try it

1. Log in with the owner account, or sign up and have Admin configure free access or grant a plan. Enter `https://example.com`, choose a configured region, and click **Open Browser**.
2. Wait for the remote display. Webshare mode must show “Webshare routing” and a verified matching egress country; local mode clearly states that region selection does not change the IP.
3. Click links inside the display. Use Back, Forward, Reload, and the address field. Navigate to a public page with a form to try typing and scrolling. Click the display to give it keyboard focus; Escape returns focus to the surrounding UI.
4. Try `http://127.0.0.1`, `http://169.254.169.254`, or `file:///etc/passwd` in the browser address field. They must be rejected without ending the current session.
5. Reload this application's page. The tab's temporary token restores the session. A brief dropped WebSocket also reconnects automatically.
6. Click **End session**. The worker process, live sockets, and temporary profile are closed. Open another session to continue.
7. For a short expiration check, restart with `SESSION_TIMEOUT=30s go run ./cmd/server`. A connected session must expire automatically. Closing the frontend tab also leads to cleanup after `DISCONNECT_TIMEOUT` (one minute by default).

A desktop pointer/keyboard provides the most complete experience. The viewer scales on small screens, but mobile text input and assistive-technology access to remote page content are limited by the pixel-based display.

Active desktop sessions use a wide browser display with region and verified routing details in a compact sidebar. Use **Fullscreen** to expand the display; **Exit fullscreen** returns to the workspace. Both views preserve the remote page's proportions and pointer coordinates. On smaller screens, the browser appears above the settings. Reloading the app restores the session and its routing details; ending a session exits fullscreen automatically.

## Configuration

Go does not automatically load `.env`. Export settings or prefix the command. `.env.example` documents them; Docker Compose reads `.env` for substitution.

| Variable | Default | Constraint / purpose |
| --- | --- | --- |
| `LISTEN_ADDR` | `127.0.0.1:8080` | Explicit literal bind IP and valid port; overrides `PORT` |
| `PORT` | `8080` | Loopback port when no explicit bind address; Compose host port |
| `TRUSTED_PROXY_CIDRS` | empty | Exact trusted reverse proxy peer CIDRs; forwarded headers ignored otherwise |
| `ALLOWED_ORIGINS` | empty | Comma-separated exact HTTP(S) public origins; no wildcards or URL paths. When set, unlisted public origins are rejected; same-origin localhost development remains allowed |
| `RATE_LIMIT_PER_MINUTE` | `30` | Per-client login, session and admin request token refill |
| `RATE_LIMIT_BURST` | `10` | Per-client burst allowance |
| `MAX_GLOBAL_SESSIONS` | `4` | Global browser ceiling, including SUPER_ADMIN and pending launches |
| `ACCOUNT_DATA_DIR` | `data` | Private persistent account storage; excluded from Git and images |
| `AUTH_SESSION_TIMEOUT` | `12h` | Login lifetime; positive, at most seven days |
| `ROUTING_VERIFY_FALLBACK_URL` | IPWhois HTTPS JSON | Same-proxy fallback for temporary verification failures |
| `REGIONS_FILE` | `configs/regions.json` | External region registry |
| `DEFAULT_REGION` | `US` | Must be an enabled region |
| `DNS_TIMEOUT` | `3s` | Positive, at most 10 seconds |
| `SHUTDOWN_TIMEOUT` | `5s` | Positive, at most one minute |
| `SESSION_TIMEOUT` | `15m` | Normal-user browser lifetime, at most 24 hours |
| `DISCONNECT_TIMEOUT` | `1m` | Reconnect grace / initial connection deadline, at most 10 minutes |
| `NAVIGATION_TIMEOUT` | `30s` | Positive, at most one minute |
| `REQUEST_TIMEOUT` | `30s` | Verification, proxy connection setup, and plain HTTP egress requests; at most one minute. Established HTTPS tunnels last until the session ends or a peer closes them |
| `MAX_SESSIONS` | `4` | Normal-user ceiling, 1–32, including workers still launching or shutting down |
| `BROWSER_PATH` | Auto-detect | Native Chrome/Chromium executable under `/usr` or `/opt` |
| `ROUTING_MODE` | `local` | `local`, `provider`, or `webshare` |
| `WEBSHARE_USERNAME`, `WEBSHARE_PASSWORD` | Unset | Required proxy credentials in Webshare mode |
| `<COUNTRY>_PROXY_SERVER` | Unset | Webshare proxy URL, e.g. `JP_PROXY_SERVER=http://IP:PORT`; country code selects the route |
| `ROUTING_VERIFY_URL` | `https://ipapi.co/json/` | Public HTTPS inspection endpoint returning `ip` and `country_code` |
| `ALLOW_LOCAL_ROUTING_FALLBACK` | `false` | Must remain false; failed regional routing blocks the session |
| `EGRESS_VERIFY_ENABLED` | `true` | Must remain true; verification cannot be disabled |

Numeric aliases are supported: `SESSION_TIMEOUT_MINUTES`, `NAVIGATION_TIMEOUT_SECONDS`, `REQUEST_TIMEOUT_SECONDS`, and `MAX_BROWSER_SESSIONS`. They accept positive whole numbers with the same limits as the original settings. If both names for a setting are supplied, their values must agree. The [Webshare example](configs/webshare.env.example) sets a 15-minute normal-user session lifetime, four sessions, and 30-second navigation/request timeouts.

Four Chromium sessions may be too much for a small laptop. Set `MAX_GLOBAL_SESSIONS=1` when resources are limited. Each process needs memory in addition to the Go server; the session limit is not an OS resource quota.

The active configured countries are **US, GB, DE, ES and JP**. Other existing registry entries remain disabled. Country code, display name, enabled flag, gateway label and timezone hints stay configuration-driven. Gateway labels select environment-configured egress infrastructure in provider mode; Webshare mode uses country codes directly. Timezone/locale only suggests a country; it is not physical-location evidence, and manual selection always works.

## Architecture

```text
Browser UI (plain JS / canvas)
  │ create session / Bearer-protected read and delete
  │ same-origin WebSocket, first-message token authentication
  ▼
Go API → account/entitlement store (private SQLite)
         → session manager → browser.Worker / browser.Handle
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
| `GET /api/health` | `{"status":"ok","mode":"local"}` (or provider/webshare); process liveness |
| `GET /api/regions` | Registry, default region and local mode |
| `GET /api/auth/csrf` | Token exchange for login/signup and authenticated mutations |
| `POST /api/auth/signup` | Email, password and confirm_password; always USER |
| `GET /api/pricing` | Database-configured free offer and enabled plans |
| `GET /api/account` | Current account, access, allowances and private notifications |
| `GET, PUT /api/preferences` | Own appearance, launch defaults, pricing currency and saved destinations; writes require CSRF |
| `GET /api/notifications` | Current user notifications and unread count |
| `POST /api/notifications/{id}/read`, `POST /api/notifications/read-all` | User-scoped read actions |
| `POST /api/auth/login` | Email/password JSON; issues the protected login cookie |
| `GET /api/auth/me` | Current logged-in account |
| `POST /api/auth/logout` | Revokes login and closes the user's browser sessions |
| `POST /api/sessions` | Requires login; accepts only `url` and `region`; returns 201 after initial navigation |
| `GET /api/sessions/{id}` | Requires owner login and `Authorization: Bearer <token>` |
| `DELETE /api/sessions/{id}` | Requires owner login and matching Bearer token; closes the worker; returns 204 |
| `GET /api/sessions/{id}/ws` | Owner login, allowed Origin and first-message capability authentication |
| `GET, POST /api/admin/users` | ADMIN/SUPER_ADMIN user listing and permitted account creation |
| `PATCH /api/admin/users/{id}` | Permitted role/status changes; protected owner and self changes rejected |
| `GET /api/admin/sessions` | ADMIN/SUPER_ADMIN session metadata, without URLs or capability tokens |
| `DELETE /api/admin/sessions/{id}` | Permitted administrator termination |
| `GET /api/admin/system` | ADMIN/SUPER_ADMIN health, configured regions, last routing observations and infrastructure limits |
| `GET /api/admin/overview`, `GET /api/admin/audit` | Persistent usage metrics and latest audit entries |
| `GET /api/admin/users/{id}` | Account detail and subscriptions |
| `POST /api/admin/users/{id}/access` | Free/paid extension or exact expiry |
| `POST /api/admin/users/{id}/subscriptions` | Manual plan activation |
| `PATCH /api/admin/users/{id}/subscriptions/{sub}` | Cancellation, suspension or restore |
| `GET, POST /api/admin/plans`, `PUT /api/admin/plans/{id}` | Plan and independent currency-price management |
| `GET, PUT /api/admin/settings` | Free mode and reminder settings |

All non-read authenticated HTTP requests require `X-CSRF-Token`, tied to the login cookie. Anonymous signup/login uses an HttpOnly SameSite=Strict CSRF cookie from `/api/auth/csrf`; the returned token is sent in the header. Exact origin checks and JSON/body limits remain enforced. HTTPS auth and CSRF cookies are Secure, including behind explicitly trusted proxies. Admin read requests use a separate bounded allowance so dashboard refreshes do not exhaust mutation limits.

Use the logged-in main page to create sessions. The existing HTTP diagnostic prompts privately for a login and checks creation, deletion and SSRF policy:

```sh
python3 scripts/check-local.py http://127.0.0.1:8080
```

The response includes `id`, `access_token`, `url`, `region`, `status`, `mode`, `created_at`, `expires_at`, `width`, `height`, and the local-mode message. Treat the token as a temporary capability. It is generated from 32 random bytes and returned only once. The server stores its SHA-256 hash and compares it in constant time. IDs use a separate 16 random bytes. Wrong tokens and missing sessions both return 404.

The first WebSocket message must be `{"type":"authenticate","token":"..."}` within five seconds. Tokens are never placed in URLs. After a `ready` event, the server sends JSON `state` events followed by binary JPEG frames. The client sends `{"type":"ack"}` after decoding an image. Navigation uses `{"type":"navigate","url":"https://example.com"}`; the other command fields are defined in `internal/browser/control.go`. Errors and terminal lifecycle events are separate JSON messages. Input sizes and pending command queues are bounded; heartbeat and write deadlines detect dead connections.

The frontend stores the capability in **sessionStorage for the current tab** to survive reloads. Ending or expiring the session clears it. A copied tab may inherit storage depending on browser behavior, but the server still permits only one controller. The capability requires a valid login for the owning account; possessing another user's token does not grant access.

Initial request bodies are capped at 4096 bytes and URLs at 2048. Invalid URLs/regions return 400, DNS failures and navigation failures 422, capacity exhaustion 429, and launch failures 503. The API rejects origins outside its same-origin or explicitly configured origin policy. For a Cloudflare Quick Tunnel, configure its exact public origin and the local proxy peer as described in [deployment.md](docs/deployment.md#cloudflare-quick-tunnel). Debugging interfaces stay inside the worker's network namespace; only the app's HTTP port is exposed.

## Destination security

The Phase 1 policy remains: only unambiguous HTTP/HTTPS URLs on their standard ports; no userinfo, local names, private/loopback/link-local/metadata/special-use addresses, scoped IPv6, legacy numeric IP spellings, or unsupported schemes. All DNS A/AAAA answers must be safe.

Every outbound TCP connection repeats that policy, then dials the exact validated IP rather than resolving the hostname again. A public answer during initial validation cannot authorize a later private DNS answer. HTTP redirects are passed back to Chromium, which makes a new request through the same checked path. HTTPS uses a CONNECT tunnel without decrypting TLS or disabling certificate verification. Page resources and WSS connections use this same network exit.

The browser has no external network interface or host loopback access. This prevents direct networking, WebRTC, QUIC, or a proxy bypass from reaching private services. Chromium's implicit localhost proxy bypass is removed, and only the local relay is exempted from browser DNS suppression. The egress service itself listens on a private Unix socket, not a public proxy port. The browser gets no host home directory, environment secrets, or other sessions' files. Its filesystem is minimal, with read-only runtime files and a temporary writable profile. Downloads are denied; up to four pages share a session, while downloads are denied and dialogs dismissed. Browser crashes, process death, timeout, abandonment and server shutdown release sessions.

This is a local development implementation, not a hardened public browser hosting service. Keep the Go listener private behind the configured reverse proxy. For production, use HTTPS and trusted-peer configuration in [the deployment guide](docs/deployment.md); verify the sandbox on the selected host before exposing it. It does not provide CAPTCHA/anti-bot evasion, fingerprint evasion, DRM bypasses, credential interception or website-security bypasses.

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

The default suite also verifies signup normalization/role safety, fixed trial dates, expired login, atomic daily/concurrent quotas, plan pricing and snapshots, manual subscriptions, reminder windows/idempotency, notification ownership, admin authorization, secret-free audits, SQLite import and verified-payment settlement.

The default suite uses deterministic mock workers and DNS; it does not launch Chromium or require public network access. It covers the original URL policy, connection-time DNS rebinding rejection, redirect blocking, private egress lifecycle, ownership, cross-session tokens, capacity, expiry, reconnects, origin restrictions and streaming authentication.

With the application running, an opt-in real-browser smoke check is:

```sh
BROWSER_PATH=/usr/bin/google-chrome go run ./scripts/smoke http://127.0.0.1:8080
```

It launches a temporary frontend browser, creates a real worker session, checks the live display, rejects a private URL, reloads the frontend to reconnect, and ends the session. It contacts `example.com`, `example.org`, and an HTML interaction fixture served by `httpbin.org`, and saves a local screenshot to `/tmp/global-browser-smoke.png`. Use a native Chromium executable for `BROWSER_PATH` on Debian. The check needs enough memory for the frontend browser and worker together.

Append `--public-only` to check the two public HTTPS pages without depending on the third-party interaction fixture. The smoke and HTTP diagnostic scripts prompt privately for an existing application account; run them from an interactive terminal. Run the controlled Chromium integration checks below to verify click, typing, scrolling and failed-site recovery using temporary accounts. Set `REGION` to one of US, GB, DE, ES or JP for a specific route. The smoke check requires visible canvas pixels; in Webshare mode it also checks and reports the observed IP/country.

## Limits

The display is a low-frame-rate image stream, not video/audio streaming. Up to four pages share each session. Website popups remain visible in the viewer; use Tabs to switch and Close tab to close a popup. The initial tab stays open until End session. Downloads, uploads, clipboard readback, persistent profiles, extensions and media capture are unsupported. Both `ws://` (port 80) and `wss://` (port 443) traverse the same validated egress route. Headless-incompatible sites, unsupported URL ports, certificate errors, and some browser keyboard shortcuts will not work. Large pasted text is limited. There is no semantic remote DOM for screen readers, full IME/mobile keyboard support, or guaranteed compatibility with every website.

Browser and login sessions disappear on restart; account and business records persist. Datacenter proxy IPs may be rejected by some websites. Geographic egress does not guarantee every website accepts the connection. Cloudflare Quick Tunnel is for testing and its URLs are temporary. Actual payment processing is not implemented yet. Cleanup of the browser/profile is enforced by the namespace process lifetime, including parent death. A hard crash may leave an empty private host IPC directory under `/tmp`; normal shutdown removes it. Health reports server liveness, not a completed browser launch. CPU/memory quotas per individual session, persistent observability and horizontal scaling are future work.

The next deployment step is to select a Linux host, provision the existing five country routes and configure the HTTPS reverse proxy. Follow [the deployment guide](docs/deployment.md); no new feature work is required for that preparation.

See [the Phase 3 handoff](docs/phase3-report.md) for the project tree, changed files, commands and verification results.

## Configurable geographic routing

`ROUTING_MODE=local` needs no credentials. The UI states: “Local routing mode — selected region does not change the external IP.” `ROUTING_MODE=provider` selects the region's `gateway_id` from `EGRESS_GATEWAYS`, an environment-only JSON object. Example using placeholders:

```sh
export ROUTING_MODE=provider
export EGRESS_GATEWAYS='{"gateway-a":"https://USER:PASSWORD@proxy.example.com:443"}'
export ROUTING_VERIFY_URL=https://ipapi.co/json/
go run ./cmd/server
```

Replace placeholders with authorized infrastructure; URL-encode credential characters. Never commit real values. A generic provider gateway must implement **HTTPS CONNECT to IP literals on both ports 80 and 443**, with trusted TLS certificates. HTTP proxies are accepted in Webshare mode; SOCKS proxies are not supported. The proxy is trusted infrastructure, configured by the operator, and may be on a private network; page destinations remain public-only. Generic provider credentials go only to that gateway over TLS. They never enter Chromium, API responses, or application logs.

### Webshare country proxies

Webshare mode accepts the per-country settings in [configs/webshare.env.example](configs/webshare.env.example). Use static Direct connection addresses and the shared proxy username/password from your Webshare account. Webshare documents this format in its [connection types guide](https://help.webshare.io/en/articles/8375305-understanding-proxy-connection-types-direct-rotating-and-backbone). No Webshare API key is needed.

The recommended local setup uses Python 3 and Bash, plus curl for diagnostics:

```sh
./scripts/configure-webshare.sh
./scripts/test-proxy.sh
./scripts/run-local.sh
```

Enter credentials only in your own terminal. The setup helper hides the password, validates Direct proxy endpoints, preserves unrelated `.env` settings, and atomically saves `.env` with permissions `600`. Enter skips a country, clearing its existing endpoint. If `.env` is missing, the helper starts with `.env.example`. Real credentials never belong in examples or Git. The launcher reads `.env` assignments as data without executing shell expressions; exported environment variables take precedence. Use single-quoted values for literal shell-special characters. Variable expansion and multiline values are unsupported. The launch scripts require an explicit `ROUTING_MODE` in `.env` or the exported environment; absent configuration returns `PROXY_CONFIGURATION_ERROR` instead of starting a default local preview. Go itself still does not load `.env`, so use the launcher for saved configuration.

`REGION=JP ./scripts/test-proxy.sh` tests one country; omitting `REGION` tests only the five active MVP countries and reports missing entries. Its states are `VERIFIED`, `MISMATCH`, `AUTH_FAILED`, `CONNECTION_FAILED`, and `UNCONFIGURED`. The diagnostic uses CONNECT, requires a public IP and matching country, refuses redirects, ignores curl configuration files and direct-connect exclusions, and passes credentials through stdin rather than process arguments. Diagnostic success is preliminary: actual browser sessions independently verify the same IP-pinned route from inside Chromium before navigating to the destination. They display selected region, routing mode, observed IP/country, verification, state, and countdown.

With the Webshare server running, `python3 scripts/check-webshare.py` creates and ends an actual Chromium session for every configured enabled country, checks verified routing metadata, confirms unconfigured countries fail closed, and tests unsafe destinations. It refuses a local-mode preview. Use `BROWSER_PATH=/usr/bin/google-chrome go run ./scripts/smoke` separately to exercise the existing frontend controls with its selected region configured.

HTTP 407 means `PROXY_AUTH_ERROR`, never a verified route. Check that the username/password are the current **Direct proxy credentials**, the endpoint belongs to your allocated list, and values have no accidental whitespace or line breaks. Rerun the setup helper locally to correct them. Do not paste credentials into logs or chat. Other configured countries can still be tested when one fails. An absent country endpoint produces “geographic routing for this region is not configured,” with no local fallback. The server refuses startup when Webshare credentials or all endpoints are missing; run the setup helper first.

For an explicitly local preview while credentials are pending, use `ROUTING_MODE=local ./scripts/run-local.sh`. This command overrides only that process and leaves the saved Webshare configuration intact. Local mode does not claim geographic routing.

The manual export approach is also available for trusted shell-compatible `.env` files:

```sh
cp configs/webshare.env.example .env
# Edit .env with real credentials and IP:port addresses before continuing.
set -a
. ./.env
set +a
go run ./cmd/server
```

Quote shell-special characters in `.env` values. Credentials are separate from proxy URLs, so the application encodes authentication without requiring URL-encoded passwords. Literal template credentials and malformed proxy URLs are rejected at startup. Remove country proxy lines you do not configure; selecting one of those countries returns `503 PROXY_CONFIGURATION_ERROR` and never uses another country or a local route. Country entries remain visible in the selector. For Docker Compose, the same `.env` is passed through automatically; run `docker compose up --build` after replacing the placeholders.

Each `<COUNTRY>_PROXY_SERVER` must be `http://host:port` or `https://host:port`, with an explicit port and no embedded credentials, path, query or fragment. Both website ports 80 and 443 use IP-pinned CONNECT tunnels. If one checked DNS address is unavailable (for example, the proxy rejects IPv6), the backend retries other checked addresses through the same selected gateway within the request timeout. A private DNS answer blocks the entire destination; authentication failures stop retries. For `http://` proxies, proxy authentication and CONNECT metadata travel without TLS to Webshare; destination HTTPS remains encrypted end to end. An `https://` proxy requires a gateway that actually supports TLS with a trusted certificate.

If the configured primary inspection service returns HTTP 429, timeout, temporary 5xx or unusable JSON, the backend tries `ROUTING_VERIFY_FALLBACK_URL` through the same selected proxy. A compatible HTTPS endpoint returning `ip` and `country_code` can be tested as an explicit runtime override without editing the saved setting:

```sh
ROUTING_VERIFY_URL='https://ipwho.is/?fields=ip,country_code,success' ./scripts/test-proxy.sh
ROUTING_VERIFY_URL='https://ipwho.is/?fields=ip,country_code,success' ./scripts/run-local.sh
```

The [IPWhois response format](https://ipwhois.io/documentation) supports those fields. The backend tries the primary first and automatically uses the configured fallback for temporary provider failures. A `MISMATCH` requires correcting the assigned region endpoint locally; do not weaken verification to accept another country.

`ALLOW_LOCAL_ROUTING_FALLBACK=false` and `EGRESS_VERIFY_ENABLED=true` are enforced. Authentication failures, proxy outages, exhausted verification providers, redirects and country mismatches prevent session creation. After the gateway probe, the actual isolated Chromium session navigates to `https://ipwho.is/?fields=ip,country_code,success`. A successful response, public IP and matching country are required before destination navigation or session readiness. Session metadata includes `proxy_configured` and `verified_by: "chromium"`; the UI uses that session metadata to display “Webshare routing — US verified” for a verified US session. Configuration examples contain placeholders; live Webshare routing requires your actual account settings. See the current business MVP report for the independently recorded live results; deterministic fixtures do not certify live egress.

`internal/routing.Provider` offers session configuration and region availability; `Router.HealthCheck` verifies egress. The same selected dialer handles verification and all browser HTTP/HTTPS connections through the existing sandbox bridge. Destination DNS is checked locally, all answers must be public, and CONNECT receives a pinned IP literal, preventing a proxy from re-resolving page hostnames. TLS to destination websites remains end-to-end with Chromium. Local DNS means region-specific DNS/CDN responses are not guaranteed.

Before launching Chromium, the provider requests `ROUTING_VERIFY_URL` through the selected tunnel. The endpoint must return JSON `{"ip":"PUBLIC_IP","country_code":"JP"}` with the selected two-letter country code. The default is a third-party IP inspection service; its availability, rate limits and location accuracy affect verification. Redirects, private/invalid observations and mismatched countries fail closed with HTTP 503 `PROXY_VERIFICATION_FAILED`. Missing routes return `PROXY_CONFIGURATION_ERROR`; rejected credentials return `PROXY_AUTH_ERROR`; failed proxy connections return `PROXY_CONNECTION_ERROR`. There is no fallback to local routing. API/session UI show verified country and observed IP only on success. Missing gateway mappings also fail closed; only the five active countries are selectable in local mode.

Verification is a **session-start observation**, not a guarantee that a rotating gateway will retain its IP. Use stable regional egress. An authorized VPS running a compatible gateway can use this same implementation. Remote browser workers can later implement `browser.Worker` without changing frontend control transport.

The UI includes light/dark/system themes, loading/error messages, and a live expiration countdown. Session lifecycle logs contain IDs, region and cleanup reason, never tokens or visited form contents.

See [the current business MVP report](docs/business-mvp-report.md) for the final account-layer checks, live routing results and remaining limitations. [Earlier reports](docs/final-report.md) remain historical records.

Start the current application using its supported script, with the configured listen address and the default four-session limit:

```sh
./scripts/run-local.sh
# In a second terminal:
GOMAXPROCS=2 GOMEMLIMIT=256MiB BROWSER_PATH=/usr/bin/google-chrome go run ./scripts/smoke http://127.0.0.1:8080 --public-only
python3 scripts/check-local.py http://127.0.0.1:8080
```

To repeat the real abandoned-session cleanup check, start a separate server:

```sh
LISTEN_ADDR=127.0.0.1:8081 MAX_SESSIONS=4 SESSION_TIMEOUT=30s DISCONNECT_TIMEOUT=6s ./scripts/run-local.sh
# In another terminal:
python3 scripts/check-local.py http://127.0.0.1:8081 --timeout-check
```

The optional Linux integration checks use real Chromium and the existing viewer with controlled pages for reliable click/type/scroll, timeout, blocked-site recovery and cleanup checks:

```sh
GLOBAL_BROWSER_INTEGRATION=1 BROWSER_PATH=/usr/bin/google-chrome go test -p 1 -v ./internal/worker ./internal/api -timeout 4m
```

These controlled-page checks do not certify Webshare routing. Adding future regions requires separate authorization, a configured country proxy and an observed matching country; this MVP keeps every other registry entry disabled.


Repeat isolated live routing QA against the configured proxy environment, without altering production accounts or settings:

```sh
go build -o bin/server ./cmd/server
python3 - <<'PY_QA'
import subprocess, sys
sys.path.insert(0, 'scripts')
from webshare_env import environment
subprocess.run(['go', 'run', './scripts/liveqa'],
               env={**environment(), 'GLOBAL_BROWSER_LIVE_QA': '1'}, check=True)
PY_QA
python3 -m unittest discover -s scripts -p 'test_*.py'
```

Cloudflare Quick Tunnel URLs change when a tunnel restarts. Keep its current **exact** HTTPS origin in ALLOWED_ORIGINS and trust only the actual local proxy peer. Never allow `*.trycloudflare.com` or arbitrary origins. The app's cookie security and CSRF exchange work through that trusted HTTPS path. Follow [the deployment guide](docs/deployment.md#cloudflare-quick-tunnel); Quick Tunnel is a testing service, not permanent hosting.


## Browser self-test and compatibility diagnostics

From the project root, run:

```sh
./scripts/browser-self-test.sh
```

This loads the same browser configuration as the foreground launcher and user service. It checks the native executable, bubblewrap, namespace creation, writable temporary storage, a real blank-page frame and cleanup. It does not load accounts, authenticate to Webshare or contact a public site. Local native Chrome remains `BROWSER_PATH=/usr/bin/google-chrome`; an explicit configured path is preserved, and ARM64 hosts can select native Debian Chromium.

Startup errors distinguish `BROWSER_BINARY_NOT_FOUND`, `BWRAP_NOT_FOUND`, `USER_NAMESPACE_UNAVAILABLE`, `SANDBOX_PERMISSION_DENIED`, `SERVICE_SANDBOX_RESTRICTION`, `RUNTIME_DIRECTORY_UNWRITABLE` and `BROWSER_LAUNCH_FAILED`. Raw browser stderr is retained only in a bounded private buffer for classification and is never returned to users or logged.

The viewer's Site compatibility diagnostics panel reports bounded, per-tab summaries of JavaScript exceptions, failed requests and HTTP errors. It excludes visited URLs, query strings, console contents, form data, cookies and credentials. A website's HTTP rejection is separate from an inability to connect through a proxy. Diagnostics are ephemeral; they do not bypass CAPTCHA, anti-fraud, proxy/VPN restrictions or geographic access controls.

Controlled Chromium compatibility tests cover form submission, HttpOnly cookies, Secure-cookie enforcement on HTTP, redirects (301/302/303/307/308), local/session storage, XHR/fetch, WebSocket traffic through the configured route, popup/opener behavior and cleanup. They do not claim successful registration on a third-party service or live Webshare country verification.

```sh
GLOBAL_BROWSER_INTEGRATION=1 BROWSER_PATH=/usr/bin/google-chrome go test -p 1 ./internal/worker ./internal/api -timeout 4m
```

## Foreground and background use

Both launchers load the same ignored `.env` file and exported environment overrides. No browser path, sandbox flag or Webshare setting needs to change between modes.

```sh
./scripts/run-local.sh
./scripts/install-local-service.sh
systemctl --user start global-browser
systemctl --user stop global-browser
systemctl --user restart global-browser
systemctl --user status global-browser
```

The service runs as the current normal user. It builds the native binary, loads configuration through the same helper and sets a service-context marker for safe diagnostics. Host restrictions must be resolved through scoped runtime policy; the application never retries without its sandbox.

On this Ubuntu host, the systemd user manager's default AppArmor context denies bubblewrap's loopback initialization, while the interactive execution context permits it. The service preflight reports `SERVICE_SANDBOX_RESTRICTION`. Use the detached user-space launcher from the same shell where foreground mode works:

```sh
./scripts/background.sh start
./scripts/background.sh status
./scripts/background.sh restart
./scripts/background.sh stop
```

It inherits the caller's permitted execution context and loads the same configuration. It does not change AppArmor policy, enable extra privileges or disable namespaces. Runtime state and logs are private; stop checks process identity and birth time before sending a graceful signal. This launcher does not provide automatic restart or boot-time startup. Use the systemd service only on a host where its runtime preflight passes.

## Production configuration

[.env.production.example](.env.production.example) documents infrastructure variables without credentials. Business settings remain database/admin controlled. [configs/nginx.conf.template](configs/nginx.conf.template) prepares HTTPS and WebSocket forwarding. No deployment or purchase is performed.

The Docker image includes a native-binary `/app/server --health-check` probe. It checks process liveness only; use the browser self-test and live country checks separately. Linux ARM64 is cross-built for Oracle preparation; a successful cross-build does not prove a live ARM64 browser or Docker sandbox. Docker remains non-root and retains the existing documented namespace requirements. See [the current verification report](docs/recovery-verification.md) for tested results and environment limitations.
