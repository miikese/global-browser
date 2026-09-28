# Global Browser — Phase 1

A small, production-oriented **local foundation**, written in Go with a plain HTML/CSS/JavaScript frontend. Choose a configured region, enter a public URL, and receive a mock session receipt.

**Phase 1 does not launch Chromium, load the destination website, change your IP address, or route traffic through another country.** A successful response means the input passed validation and a mock receipt was created. This is not yet a production remote browsing service.

## Start locally

To save this project to GitHub and schedule regular backups, see
[GitHub backups](docs/backups.md).

From this project directory, with Go installed:

```sh
go run ./cmd/server
```

Open **http://127.0.0.1:8080**. Enter `https://example.com`, choose a country, and click **Open Browser**. Stop the server with Ctrl+C.

The code supports Go 1.22.2 or newer; use a currently supported Go release for deployment. The Docker build defaults to Go 1.27.1. There are no third-party Go modules, npm packages, frontend build steps, API keys, or database requirements. Consequently, no `go.sum` is needed.

Domain validation performs DNS lookups, so your machine needs working DNS. The mock makes no HTTP requests to destination websites. Public IP literals can be validated without DNS, for example `https://1.1.1.1`.

To choose another local port:

```sh
LISTEN_ADDR=127.0.0.1:9090 go run ./cmd/server
```

If port 8080 shows `404 page not found`, another application may already be using
that port. Check the server terminal for `address already in use`, then start this
project on an unused port:

```sh
LISTEN_ADDR=127.0.0.1:8081 go run ./cmd/server
```

Open **http://127.0.0.1:8081/**. The homepage is at `/`, not `/web/` or
`/web/public/`. Confirm that you reached this application using
`http://127.0.0.1:8081/api/health`; it should return `mode: mock` and `status: ok`.

To build a standalone binary:

```sh
mkdir -p bin
go build -o bin/server ./cmd/server
./bin/server
```

Run the binary from the project root, or set `REGIONS_FILE` to an absolute path. The frontend is embedded in the binary; region configuration remains an external file. Restart `go run` or rebuild the binary after frontend changes.

## Docker

Install Docker Engine/Desktop and the Docker Compose plugin, then run:

```sh
docker compose up --build
```

Open **http://127.0.0.1:8080**. Stop with Ctrl+C, then remove the stopped container using `docker compose down`.

Without Compose:

```sh
docker build -t global-browser:phase1 .
docker run --rm --read-only --cap-drop=ALL --security-opt=no-new-privileges \
  -p 127.0.0.1:8080:8080 global-browser:phase1
```

The image uses a separate build stage, runs the Go tests during the build, and runs a static binary as an unprivileged numeric user in an empty runtime image. Compose also limits memory, CPU, and processes. Its port is published on the host's loopback interface. These are API container controls, not Chromium isolation.

Compose mounts `configs/regions.json` read-only. After changing regions, restart the service with `docker compose restart server`. Frontend or Go changes require `docker compose up --build`. A plain `docker run` uses the region file baked into the image.

## Files and responsibilities

```text
global-browser/
├── cmd/server/main.go             # Wiring, HTTP timeouts, graceful shutdown
├── internal/
│   ├── api/
│   │   ├── api.go                  # JSON endpoints, errors, HTTP protections
│   │   └── api_test.go
│   ├── browser/
│   │   ├── browser.go              # Provider interface and safe mock
│   │   └── browser_test.go
│   ├── config/
│   │   ├── config.go               # Environment settings and validation
│   │   └── config_test.go
│   ├── regions/
│   │   ├── regions.go              # JSON registry and enabled-region lookup
│   │   └── regions_test.go
│   ├── security/
│   │   ├── url.go                  # URL, IP and DNS destination validation
│   │   └── url_test.go
│   └── sessions/
│       ├── service.go              # Region → validation → browser provider
│       └── service_test.go
├── web/
│   ├── embed.go                    # Serves only the listed embedded assets
│   └── public/
│       ├── index.html
│       ├── styles.css
│       ├── app.js
│       └── country.js             # Local browser-based country suggestion
├── configs/regions.json            # Regions, gateway labels and timezone hints
├── .dockerignore
├── .env.example
├── .gitignore
├── Dockerfile
├── docker-compose.yml
├── go.mod
└── README.md
```

The request path is:

```text
HTML form → Go API → session service → enabled region lookup
                                    → URL / DNS validation
                                    → browser.Provider → Mock → JSON receipt
```

`main.go` only assembles the components and manages the server lifecycle. The session service owns orchestration, so HTTP handlers do not need to understand gateways or future workers. The provider interface is the future worker boundary; it deliberately has only the operation needed now. A real worker will need explicit lifecycle, isolation, networking, and cleanup design before it is connected.

There is no session store yet. Receipts are returned to the caller and displayed in the page, but cannot be retrieved by ID. Each receipt gets a random 128-bit identifier and a UTC timestamp. No cookies, browser processes, persistent sessions, user accounts, or browsing history are created. Reloading the page clears the displayed receipt. PostgreSQL and Redis will be introduced when persistence and session coordination are actually needed.

## Environment configuration

| Variable | Default | Purpose |
| --- | --- | --- |
| `LISTEN_ADDR` | `127.0.0.1:8080` | Literal bind IP and port; defaults to local access |
| `REGIONS_FILE` | `configs/regions.json` | Region configuration file, relative to working directory or absolute |
| `DEFAULT_REGION` | `US` | Fallback selection; must be an enabled configured region |
| `DNS_TIMEOUT` | `3s` | DNS validation deadline; positive, at most `10s` |
| `SHUTDOWN_TIMEOUT` | `5s` | Graceful shutdown deadline; positive, at most `1m` |
| `PORT` | `8080` | Compose host port only; ignored by the Go server |

Go does not automatically read `.env`. Export variables in your shell or prefix the run command. `.env.example` documents the settings. Compose reads a local `.env` for variable substitution; copy the example if desired. Compose intentionally sets its internal bind address to `0.0.0.0:8080` and its region path to `/app/configs/regions.json`, while keeping the host port on loopback.

No secrets are needed in Phase 1. Never commit credentials or put future proxy passwords into region JSON. `.env`, key files, build output and future worker artifacts are excluded from Git. Future credentials should come from environment variables or a secret manager.

## Configurable countries and gateways

The supplied configuration enables **11 mock regions**: US, GB, CA, DE, FR, NL, JP, SG, AU, ZA, NG. These are simulated choices, not claims of live geographic availability. The registry accepts up to 300 entries, so a future catalog of 190 countries requires configuration and infrastructure, not 190 separate implementations.

Each entry looks like:

```json
{
  "code": "JP",
  "name": "Japan",
  "enabled": true,
  "gateway_id": "gateway-c",
  "timezones": ["Asia/Tokyo"]
}
```

`code` must be two uppercase letters; use the appropriate ISO country code. `name` is displayed to the user. `enabled` controls whether the UI and session service allow selection. `gateway_id` is an opaque label passed to the browser provider, **not a proxy address**. `timezones` supplies browser timezone hints. Codes must be unique, and timezone strings must not appear in multiple entries. Unknown fields, malformed JSON and a disabled/missing default region cause startup to fail.

The requested mappings are present:

| Region | Placeholder gateway |
| --- | --- |
| US | `gateway-a` |
| GB | `gateway-b` |
| JP | `gateway-c` |
| ZA | `gateway-d` |
| NG | `gateway-e` |

The mock ignores gateway routing. Other example countries have `mock-*` labels. Add or disable a JSON entry and restart the server to update the selector; no Go or JavaScript country branches are needed. In later phases, only enable real regions after their infrastructure is deployed and verified.

## Automatic country suggestion

On page load, JavaScript tries to match the browser's IANA timezone to an enabled region's configured `timezones`. If none matches, it tries explicit country tags from browser languages, such as `en-GB`. It does not assume that a language-only setting such as `en` means a particular country. If neither matches, it selects `DEFAULT_REGION` and asks the user to choose manually.

This is **approximate preference detection, not physical location or IP geolocation**. Timezone aliases, travel, shared timezones and language preferences can produce an incorrect suggestion. The UI explains the source, permits manual changes, and never uses the hint as an authorization or routing fact. No external geolocation API is called, and timezone/language values are not sent to the server. Reliable IP-based country detection can be designed later using a local geolocation database or a trusted service.

## API

### `GET /api/health`

```json
{"status":"ok","mode":"mock"}
```

This is process liveness, not proof that DNS or future geographic gateways work.

### `GET /api/regions`

Returns `{ "regions": [...], "default_region": "US", "mode": "mock" }`. All configured entries include their `enabled` flag; the frontend offers only enabled entries.

### `POST /api/sessions`

```sh
curl -i http://127.0.0.1:8080/api/sessions \
  -H 'Content-Type: application/json' \
  --data '{"url":"https://example.com","region":"JP"}'
```

Returns `201 Created`:

```json
{
  "id": "<random 32-character hexadecimal ID>",
  "url": "https://example.com",
  "region": "JP",
  "status": "mock_ready",
  "mode": "mock",
  "created_at": "<UTC timestamp>",
  "message": "Mock session created. No browser was launched and no traffic was routed through the selected country."
}
```

Only `url` and `region` are accepted. Bodies must contain one JSON object and be at most 4096 bytes; URLs are limited to 2048 bytes. Region codes are normalized to uppercase. Unknown or disabled regions are rejected.

Errors use `{"error":{"code":"destination_blocked","message":"..."}}`:

| Status | Meaning |
| --- | --- |
| `400` | Invalid JSON, URL, region, or blocked destination |
| `403` | Cross-origin session creation denied |
| `404` / `405` | Unknown endpoint / unsupported method |
| `413` / `415` | Oversized body / wrong content type |
| `422` | DNS failed, timed out, or returned no addresses |
| `429` | All 16 concurrent creation slots are busy; retry later |
| `500` | Unexpected session creation failure |

The concurrency cap bounds DNS work; it is not a per-user rate limiter. Requests from other browser origins are denied. Command-line clients without `Origin` can call the API. Authentication and public API abuse controls belong in later phases.

## Security boundary

The validator permits absolute HTTP/HTTPS URLs on their standard ports (HTTP 80, HTTPS 443). It rejects userinfo, control characters, raw whitespace, backslashes, IPv6 zones, single-label/local names, malformed hosts, and legacy integer/octal/hex IP forms. Internationalized hostnames must already be ASCII/punycode.

For literals and **every returned A/AAAA DNS answer**, it rejects loopback, private, link-local, unspecified, multicast, shared address space, documentation/benchmark ranges, IPv6 transition ranges and reserved addresses. This includes common cloud metadata addresses and Azure's special platform IP. The policy deliberately blocks some special-purpose ranges conservatively. Domain lookups are absolute, deadline-bound, uncached at the application layer, and use a resolver configured to reject partial results on temporary DNS errors.

**Initial URL validation alone cannot safely contain a real Chromium browser.** DNS can change after validation. Redirects, subresources, WebSockets, service workers, WebRTC, proxy-side DNS, and browser-initiated connections can reach new destinations. Before Phase 2 can load untrusted pages, enforce policy at connection time through a controlled egress path/firewall, validate actual resolved addresses, prevent direct-network escape, and apply the policy across navigation and subrequests. Never connect a real browser on the strength of this one-time check. There is no destination connection or redirect handling to bypass in this phase because the provider is a no-network mock.

The HTTP server also uses bounded request bodies and headers, timeouts, graceful shutdown, same-origin checks, restrictive content security headers, and a frontend that renders submitted URLs as text. Destination URLs are not written to application logs. Normal domain validation still reveals the requested hostname to the configured DNS resolver. The program defaults to loopback because it has no accounts, TLS termination, durable storage or production abuse controls yet.

Security references: [OWASP SSRF prevention](https://cheatsheetseries.owasp.org/cheatsheets/Server_Side_Request_Forgery_Prevention_Cheat_Sheet.html), [IANA IPv4 special-purpose ranges](https://www.iana.org/assignments/iana-ipv4-special-registry), [IANA IPv6 special-purpose ranges](https://www.iana.org/assignments/iana-ipv6-special-registry). Toolchain references: [Go downloads](https://go.dev/dl/), [Go support policy](https://go.dev/doc/devel/release).

## Verification

```sh
gofmt -w cmd internal web
go test ./...
go test -race ./...
go vet ./...
```

Tests cover URL parsing, special address ranges, metadata, mapped IPv6, mixed safe/unsafe DNS answers, DNS errors/deadlines, environment validation, configuration and disabled regions, service validation before worker invocation, gateway mapping, mock receipt uniqueness, cancellation, API errors, body limits, origin checks, and embedded assets. DNS is replaced with a deterministic fake in tests; no external network is required for the Go test suite.

Manual UI checks: load the page; review its automatic suggestion; switch region; create a session with `https://example.com`; confirm it says **Mock ready**; try `http://127.0.0.1` and confirm rejection; use a narrow/mobile window; stop the server and confirm the form reports a connection failure.

## Approved scope and roadmap

| Phase | Work |
| --- | --- |
| **1 — Foundation (this project)** | Go API, configuration, URL security, mock session, plain frontend, Docker and tests |
| 2 — Real Chromium session | Chromium + Playwright worker, browser isolation, connection-time network policy |
| 3 — Streaming/control | Live browser display and control; WebSockets where required |
| 4 — One geographic region | One real, verified egress gateway |
| 5 — Multi-country routing | Configuration-driven gateway selection and availability |
| 6 — Accounts + database | Authentication, authorization, PostgreSQL, session ownership; billing/payment design |
| 7 — Scaling + security | Redis where needed, queues, quotas, cleanup, observability, Docker clusters |
| 8 — Many countries | Expand toward 190 countries as actual infrastructure becomes available |

No real proxies, remote Chromium, authentication, payments, databases, WebSockets, or clusters are implemented in Phase 1. No CAPTCHA bypassing, DRM bypassing, anti-bot evasion, credential theft or website security bypasses are in scope. **Phase 2 requires your approval.**
