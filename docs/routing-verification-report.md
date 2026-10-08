# Routing verification — 2026-10-08

The routing fix requires an observation from the actual isolated Chromium session before a regional browser can become ready. Webshare sessions navigate Chromium to `https://ipwho.is/?fields=ip,country_code,success`, require a successful response with a public IP and matching country, and fail closed on navigation failures, redirects, malformed responses, or mismatches. The existing gateway probe remains preliminary. All browser requests share the selected route through the sandbox's single egress bridge; the browser namespace has no direct external network connection.

## Cause of the local-mode preview

The original listener was `/home/student/global-browser/bin/server`, PID `57866`, started before these changes. Its process environment had no `ROUTING_MODE`, Webshare username/password, or US proxy. `/api/health` and `/api/regions` both reported `local`. This checkout had no `.env`, and the foreground environment contained none of the seven required Webshare credential/proxy settings. The observed server therefore started with the application default of local routing; there was no evidence of a Webshare connection failure triggering a fallback.

Launch scripts now require an explicit routing mode from `.env` or exported settings. Exported settings still take precedence. Missing configuration returns `PROXY_CONFIGURATION_ERROR`; the Webshare launcher reports only whether credentials and each regional proxy are configured. Direct `go run` and binary execution still require exported settings because Go does not load `.env`.

## Results

| Check | Result | Evidence / limitation |
| --- | --- | --- |
| `ROUTING_MODE=webshare` loaded | FAIL for live operation | `.env` is absent. An explicit Webshare launch recognized the mode and refused startup because credentials were missing. |
| US proxy configured | FAIL | `US_PROXY_SERVER` and both Webshare credential settings are absent. Other regional proxies are also absent. |
| Chromium proxy applied | PASS in controlled tests; live unverified | Actual sandboxed Chromium uses the selected route for document navigation, scripts, images, authenticated fetch, XHR, redirects, WebSockets, cookies/forms, and popups. Separate router tests check regional gateway selection and authenticated IP-pinned CONNECT. |
| Remote browser observed country US | PASS in controlled fixture; live unverified | Chromium's observed US/IP replaced the preliminary gateway observation. Wrong countries, private IPs, unsuccessful/missing-success responses, malformed JSON, redirects and HTTP failures rejected the browser before the destination was requested. |
| No silent local fallback | PASS | Missing routes, proxy authentication/connection errors, gateway-only verification and inconsistent modes return HTTP 503. Configuration tests reject `ALLOW_LOCAL_ROUTING_FALLBACK=true`. |
| UI routing label correct | PASS | Chromium executes the UI label module: local sessions show the local warning; a verified US Webshare session shows `Webshare routing — US verified`; stale messages and inconsistent/unverified metadata cannot claim verified routing. The full viewer regression also checks the local panel and proxy field. |
| Single current server on `127.0.0.1:8080` | PASS | The identified old Global Browser process was stopped with its existing supervisor. Current listener PID `69286` serves the rebuilt embedded routing assets with `Cache-Control: no-store`. It runs in explicitly selected local preview mode while credentials are unavailable. Unrelated processes were untouched. |
| `go test ./...` | PASS | All packages passed. |
| `go vet ./...` | PASS | No findings. |
| Python script regressions | PASS | All 29 tests passed, including explicit startup configuration and environment precedence. |
| `./scripts/test-proxy.sh` | FAIL / unconfigured | US, GB, DE, ES and JP all report `UNCONFIGURED`; exit status 1. |
| `./scripts/run-local.sh` without configuration | Expected refusal | Returns `PROXY_CONFIGURATION_ERROR`; no implicit local server starts. |

Session receipts report selected region (`region`), real routing mode (`mode` and `routing.mode`), `routing.proxy_configured`, verification status, `routing.verified_by`, observed country and observed IP. Regional readiness requires `verified_by: "chromium"`. API failures distinguish `PROXY_CONFIGURATION_ERROR`, `PROXY_AUTH_ERROR`, `PROXY_CONNECTION_ERROR`, and `PROXY_VERIFICATION_FAILED`.

## Remaining live check

Run `./scripts/configure-webshare.sh` in your own terminal to save real credentials and allocated country proxy endpoints privately. Then run `./scripts/test-proxy.sh`, stop the explicit local preview with `./scripts/background.sh stop`, and start `./scripts/run-local.sh`. Create a US session and confirm the remote browser at `https://ipwho.is/` reports `country_code: "US"`.

Peacock was not tested because a live US Webshare route was unavailable. After US verification, if Peacock still reports unavailable, classify the result as `SITE_REJECTED_CONNECTION` or `SITE_GEO/PROXY_RESTRICTION`. No circumvention was implemented. Existing account/login changes were preserved and excluded from this routing commit.
