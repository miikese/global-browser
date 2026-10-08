# Deploying the existing Global Browser MVP

The repository is prepared for a Linux server with an HTTPS reverse proxy. No provider has been selected and nothing has been deployed. Before opening access, verify the container sandbox and all five live proxy routes on the chosen host. This checkout has no live proxy configuration; local-mode tests do not certify country routing.

```text
Internet
  ↓
HTTPS reverse proxy
  ↓
Global Browser Go server
  ↓
Isolated Chromium sessions
  ↓
Webshare proxies
```

The only active MVP regions are US, GB, DE, ES and JP. Existing other-country entries appear as “Not configured” and cannot create sessions. Application login protects session creation, session control and administration. The protected SUPER_ADMIN owner is `emmanlemichel2019@gmail.com`; no owner password is included or created automatically. Payments are outside this MVP.

## Account setup

For a native deployment, run `./scripts/create-owner.sh` in a terminal using the same `ACCOUNT_DATA_DIR` as the server. It reads the ignored `.env` as data, prompts privately for a password and confirmation, and creates or rotates the owner through the Go helper. It refuses noninteractive input and echoed password fallback. Do not put passwords in arguments, environment templates or logs. For a running container on a deployment host with Docker daemon access, the existing helper supports `./scripts/create-owner.sh --docker`; it invokes the owner binary inside the server with credentials on stdin. Docker commands were not run in this environment.

Account records use bcrypt hashes and atomic mode-0600 writes in a mode-0700 directory, protected by an OS lock shared by the server and owner helper. Compose persists this directory in its accounts volume. Protect and back up that volume separately. Restart invalidates all logins and browser sessions while retaining accounts.

Passwords must contain 6 to 72 UTF-8 bytes. The owner helper checks the byte length before sending the password through stdin, and the account store enforces the same limit before bcrypt hashing. Terminal password and confirmation input stay hidden.

`go.mod` pins Go 1.26.8. An older system Go selects that toolchain automatically; toolchain verification requires the checksum database. If owner setup fails with `checksum database disabled by GOSUMDB=off`, restore the official checksum setting with `GOTOOLCHAIN=local go env -w GOSUMDB=sum.golang.org`, then rerun `./scripts/create-owner.sh`. If `GOSUMDB=off` is also exported in the shell or supplied by `.env`, remove that override. Keep the pinned project toolchain and checksum verification enabled.

Log in on the main page, then open `/admin` to add USER/ADMIN accounts. USER can access only its own browser sessions. ADMIN can manage USER accounts and terminate USER sessions. SUPER_ADMIN can also manage ADMIN accounts and terminate any session. The owner cannot be disabled or demoted through the API. Role/status changes revoke the affected user's logins and close its sessions. SUPER_ADMIN bypasses per-user session count and browser duration, while global capacity, rate limiting, authentication lifetime, disconnect cleanup, SSRF policy and routing/sandbox protections remain enforced.

## Environment variable names

Supply settings through a protected server environment file or the deployment provider's secret store. Go reads environment variables directly; `scripts/run-local.sh` also reads the ignored local `.env`. Docker Compose substitutes settings from `.env`, but the image never contains that file. Restrict secret files to the service owner and keep them outside source control and image layers. Never place credentials in commands, build arguments, logs or proxy URLs returned to clients.

Required regional routing and operational settings:

- `ROUTING_MODE`
- `WEBSHARE_USERNAME`
- `WEBSHARE_PASSWORD`
- `US_PROXY_SERVER`
- `GB_PROXY_SERVER`
- `DE_PROXY_SERVER`
- `ES_PROXY_SERVER`
- `JP_PROXY_SERVER`
- `ROUTING_VERIFY_URL`
- `ROUTING_VERIFY_FALLBACK_URL`
- `ALLOW_LOCAL_ROUTING_FALLBACK`
- `EGRESS_VERIFY_ENABLED`
- `MAX_SESSIONS`
- `MAX_GLOBAL_SESSIONS`
- `ACCOUNT_DATA_DIR`
- `AUTH_SESSION_TIMEOUT`
- `SESSION_TIMEOUT`
- `NAVIGATION_TIMEOUT`
- `REQUEST_TIMEOUT`
- `LISTEN_ADDR`
- `PORT`
- `TRUSTED_PROXY_CIDRS`
- `RATE_LIMIT_PER_MINUTE`
- `RATE_LIMIT_BURST`

Additional existing runtime settings:

- `BROWSER_PATH`
- `REGIONS_FILE`
- `DEFAULT_REGION`
- `DNS_TIMEOUT`
- `DISCONNECT_TIMEOUT`
- `SHUTDOWN_TIMEOUT`
- `EGRESS_GATEWAYS`

Nginx template settings:

- `GLOBAL_BROWSER_HOST`
- `GLOBAL_BROWSER_UPSTREAM`

Use Webshare mode for live regional browsing, provide all five endpoints, keep routing verification enabled and local routing fallback disabled, and retain a maximum of four sessions. The primary provider is always tried first. HTTP 429, temporary 5xx, timeout and unusable JSON can trigger the fallback over the exact same country proxy. A country mismatch, private IP observation, authentication failure, redirect or permanent HTTP rejection fails closed without fallback. The default fallback uses the existing [IPWhois JSON provider](https://ipwhois.io/documentation); provider availability and geolocation accuracy still require a live check.

`LISTEN_ADDR` accepts a literal IPv4/IPv6 address and port and takes precedence over `PORT`. Without an explicit address, `PORT` changes the loopback listener. For a native process behind a same-host reverse proxy, retain loopback binding. Inside a container, listen on the container interface while publishing the host port on loopback, as Compose does. `EXPOSE` is image metadata; it does not publish a port or override the listener.

## HTTPS reverse proxy

[configs/nginx.conf.template](../configs/nginx.conf.template) supplies TLS termination, WebSocket upgrade headers, timeouts and forwarding metadata. Application cookies and roles authorize requests; preserve the session Authorization header. Install certificates at the paths in the template. Render only its two deployment variables, preserving Nginx's own variables:

```sh
envsubst '${GLOBAL_BROWSER_HOST} ${GLOBAL_BROWSER_UPSTREAM}' < configs/nginx.conf.template > /tmp/global-browser.nginx.conf
```

Have the server administrator install the rendered file, run `nginx -t`, then reload Nginx through the host's normal service management. This preparation does not purchase infrastructure or change system users/groups.

Set `TRUSTED_PROXY_CIDRS` to only the actual peer address seen by Go. With a native same-host proxy this is the exact loopback address. With host Nginx and a Docker-published port, the peer may be the Docker bridge gateway; confirm it rather than trusting an entire private network. Leave the setting empty for direct development. All-peers CIDRs are rejected.

Only a configured trusted peer can set `X-Forwarded-Proto`, `X-Forwarded-Host` or `X-Forwarded-For`. The app accepts a single HTTP/HTTPS protocol and a single valid host, validates all addresses, and selects the first untrusted client from the right of the chain. Duplicate or malformed trusted headers are rejected; untrusted forwarding headers are ignored. The template overwrites incoming forwarding metadata with the actual request host, protocol and client address and preserves `Host`. If introducing more proxy hops, each hop must overwrite untrusted forwarding metadata, and only known hops may be configured as trusted.

The frontend chooses WSS from the HTTPS page's origin and WS in local HTTP development. There is no hardcoded browser WebSocket hostname. An allowed external Origin and a session token in the first WebSocket message are required. Configure access checks before upgrading the WebSocket; keep idle proxy timeouts longer than the heartbeat interval. The HTTPS configuration must be tested through the final domain after certificate setup.

### Cloudflare Quick Tunnel

For a native same-host `cloudflared` process forwarding to `http://127.0.0.1:8080`, set these values in the ignored local `.env` and restart with `./scripts/run-local.sh`:

```dotenv
ALLOWED_ORIGINS=https://YOUR-EXACT-TUNNEL-HOST.trycloudflare.com
TRUSTED_PROXY_CIDRS=127.0.0.1/32
```

`ALLOWED_ORIGINS` is a comma-separated list of exact HTTP(S) origins, including any nonstandard port. Paths, credentials, queries, fragments and wildcard hosts are rejected at startup. With the list set, login, API requests and WebSocket upgrades reject unlisted public origins even when a request or trusted forwarded host matches them. Same-origin development on localhost and literal loopback addresses remains allowed. Without the list, the existing same-origin policy applies. Requests without Origin remain available to non-browser API clients; cross-site browser requests without Origin are rejected, and WebSockets always require Origin. This configures accepted origins for the app's own frontend; it does not enable cross-site credentialed CORS.

Update the exact allowed origin whenever the Quick Tunnel URL changes; `*.trycloudflare.com` is never an allowlist pattern. Cloudflare's `X-Forwarded-Proto: https` enables Secure login/logout cookies only through the configured trusted peer, including when the backend connection uses HTTP or its Host was rewritten. Origin alone never determines cookie security. For Docker or a remote proxy, configure the actual peer seen by Go instead of assuming loopback.

## Runtime and Docker

The Dockerfile builds with the module's pinned Go version, runs Go tests during its build, and copies the server/owner binaries and region registry into a Debian runtime. Chromium, bubblewrap, certificates and fonts are installed. The runtime is an unprivileged user, and the exec-form entrypoint receives SIGTERM directly. Compose adds an init process to reap children, ephemeral storage, a persistent accounts volume, a read-only root filesystem and CPU/memory/PID limits. Its stop grace exceeds the maximum configured HTTP shutdown timeout.

Build and start on a host where the operator has Docker daemon access:

```sh
docker compose build
docker compose up -d
```

Docker execution in this environment: **SKIPPED — NO DAEMON ACCESS**. Static review cannot prove image build success or nested namespace compatibility. The existing Compose namespace exceptions disable the outer seccomp/AppArmor profiles so bubblewrap can create worker namespaces. Have the selected host's operator review those exceptions and confirm unprivileged user namespaces are permitted. Chromium's sandbox and worker network isolation stay enabled; launch fails closed if isolation is unavailable. Never add a no-sandbox flag or privileged/host-network mode to work around failure.

The default temporary-storage and memory limits must be checked with four simultaneous real sessions on the chosen machine. Keep Chromium patched using normal image rebuilds. Persistent browser profiles are neither needed nor supported.

## Verification and shutdown

`GET /api/health` is process liveness only: it returns status and routing mode, exposes no credentials and performs no paid/proxy/browser operation. It remains available during client rate limiting. It does not prove Chromium startup or geographic routing. `GET /api/regions` reports only the active configured routes as selectable.

Session creation bodies, header sizes, WebSocket messages, pending commands and in-flight frames are bounded. Per-client token buckets cover creation and WebSocket handshakes, with a bounded address map. Session capacity also counts pending launches; closing or timing out a session releases capacity only after its worker stops. Tokens use cryptographic randomness, are stored as hashes, and never appear in URLs or logs. URL validation and IP-pinned connection checks reject private/local/metadata destinations and rebinding.

A failed website keeps Chromium alive, reports a destination error and permits another URL. Routing/authentication/startup errors remain distinct from DNS, HTTP, timeout, site, WebSocket and display errors.

`scripts/check-webshare.py` checks routing metadata and fail-closed configuration. Session creation alone does not prove that example.com loaded or the canvas rendered. Complete each of US, GB, DE, ES and JP with `REGION` selecting that country and `go run ./scripts/smoke` targeting the actual deployed HTTPS origin. Append `--public-only` for example.com/example.org navigation and display checks; use the opt-in controlled Chromium integration tests in README for all controls and failed-site recovery. The diagnostic scripts prompt privately for an application login and use its cookie. Do not put credentials in the origin URL or shell arguments.

SIGINT/SIGTERM cancels pending launches and active workers, closes session streams and contexts, waits for tracked work and shuts down HTTP within its configured timeout. Recheck this with active sessions on the target host. All sessions are ephemeral and restart ends them.

Before exposing the server:

1. Choose a Linux host and domain; configure DNS and HTTPS certificates.
2. Provision the protected runtime environment with all five proxy endpoints and the exact trusted proxy peer.
3. Build and run the container, or install the pinned Go/Chromium/bubblewrap runtime and supervise the native binary.
4. Create the owner privately and test application login, reverse proxy WSS upgrade handling and firewall rules; expose HTTPS and keep the Go listener private.
5. Verify health/regions and run `scripts/check-webshare.py` plus the browser smoke test through the deployed origin. Verify all five observed countries, example.com frames and all controls.
6. Check four-session capacity, expiry, failed-site recovery and active-session SIGTERM; configure process supervision, logs and image updates.

A server/provider, TLS, access policy, real proxy configuration and an on-host Docker/runtime test remain operator actions. Do not label live routing verified until those tests pass.


## Runtime preflight

Use `./scripts/browser-self-test.sh` before starting the service, and repeat it in the target runtime environment. Foreground and background launchers share configuration and native executable selection. `.env.production.example` is an infrastructure reference with empty proxy credentials; prices and access durations remain in the database.

The Docker image uses `/app/server --health-check` for loopback liveness without curl or credentials. An ARM64 cross-build verifies Go compilation only; test the installed ARM64 Chromium, bubblewrap, persistent data, reverse-proxy WebSockets and country routes on the eventual host before deployment. No cloud resources have been purchased or deployed.
