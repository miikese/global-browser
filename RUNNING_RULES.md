# GLOBAL BROWSER — RUNNING RULES

Supported runtime: **Linux, as a normal user**, Python 3, Go 1.26+ (module selects 1.26.8), native Chrome/Chromium under `/usr` or `/opt`, bubblewrap, and permitted user/network namespaces. Windows/macOS need a Linux host or VM. Setup detects OS/CPU and tests real browser isolation. Ask your host administrator to install architecture-compatible Python 3, bubblewrap, certificates, fonts and a native browser. A user-owned Go installation on PATH is supported. No sudo access is assumed; setup never changes host security policy.

## A. Starting on the same computer

In the project directory, after initial setup:

```sh
./scripts/run-local.sh
```

Existing `.env`, Webshare settings and account database are reused. Valid browser selections stay intact; empty/missing standard browser paths enable native detection. Keep one server per database. No repeated account creation or credential entry is needed.

## B. Starting after a fresh GitHub clone

```sh
git clone https://github.com/miikese/global-browser.git
cd global-browser
./scripts/setup-local.sh
./scripts/run-local.sh
```

The general form is `git clone <repository-url>`; private repositories require GitHub authentication. A clone contains source, not credentials/users. Setup safely creates private directories and a mode-0600 `.env` from the template, asks for Webshare credentials privately or an explicit local-preview choice, and creates the first SUPER_ADMIN with your own password. No default password exists. Local preview does not change external country. Existing configuration, accounts, subscriptions and owners are preserved on repeated setup.

Restore previous users **before creating a new database/owner**:

```sh
./scripts/setup-local.sh --restore /absolute/private/snapshot.gbbackup
./scripts/run-local.sh
```

See G for importing configuration before setup. `--non-interactive` fails with guidance if private input is needed. `--local` explicitly selects local preview for unconfigured routing. `--skip-owner` explicitly defers owner creation for restoration/testing; complete restoration/owner creation before public exposure.

## C. Checking the server

```sh
./scripts/doctor.sh
./scripts/background.sh status
ss -ltnp 'sport = :8080'
curl --fail http://127.0.0.1:8080/api/health
```

Open **http://127.0.0.1:8080**. For another configured `LISTEN_ADDR`, substitute its port. Public health needs no login and returns HTTP 200, `"status":"ok"`, and `"mode":"webshare"` in Webshare mode. Health alone does not verify a proxy country.

Foreground startup logs appear in the terminal. For the user service:

```sh
systemctl --user status global-browser.service
journalctl --user -u global-browser.service -n 50 --no-pager
```

The detached helper prints its private log path: normally `$XDG_RUNTIME_DIR/global-browser/background.log`, or `~/.cache/global-browser/background.log` when the runtime directory is unset. Read the printed path locally; never publish private logs/configuration.

## D. Stopping and restarting

Stop foreground with **Ctrl+C** and wait for shutdown. Stop the background mode you used:

```sh
systemctl --user stop global-browser.service
# Detached helper instead:
./scripts/background.sh stop
```

Restart foreground with `./scripts/run-local.sh`. Background uses `systemctl --user restart global-browser.service` or `./scripts/background.sh restart`. The detached helper validates owner, executable and process start time before graceful signaling; it never signals unrelated processes or forces termination.

Do not run two modes together. Use an existing server or stop it through its terminal/service/helper. Never delete `server.lock` or `accounts.lock` to bypass an active process. Old lock files are harmless after the OS releases the exited process's lock.

## E. Browser problems

```sh
./scripts/doctor.sh
./scripts/browser-self-test.sh
command -v google-chrome
command -v chromium
command -v bwrap
```

The actual runtime test checks native executable detection, bubblewrap, user namespaces, temporary permissions, and a real sandboxed Chromium frame. Snap launchers/custom wrappers are unsupported. Empty `BROWSER_PATH` enables detection; valid explicit native selections are preserved. Install a browser matching your architecture.

Ask the host operator to review scoped namespace/sandbox policy and native sandbox permissions if checks fail. Never use `--no-sandbox`, disable AppArmor globally, or disable OS security. If user-service isolation is blocked but foreground passes, the detached helper may work in the existing permitted user context; it retains the same sandbox and fails closed.

## F. Webshare routing

`.env` is ignored by Git because it holds private infrastructure credentials. Examples contain no real credentials. Configure privately:

```sh
./scripts/configure-webshare.sh
./scripts/test-proxy.sh
REGION=US ./scripts/test-proxy.sh
./scripts/doctor.sh --verify-proxies
```

Invoking configure-webshare intentionally updates credentials/endpoints and preserves unrelated settings. Blank country input leaves it unconfigured. Optional probes need curl; secrets stay out of command arguments/output. They report VERIFIED, MISMATCH, AUTH_FAILED, CONNECTION_FAILED or UNCONFIGURED for US, GB, DE, ES and JP.

Webshare requires real credentials and at least one country endpoint. Validation checks public verification DNS; browser launches also verify actual egress country. Unconfigured/failing proxies fail closed. Required invariants are `ALLOW_LOCAL_ROUTING_FALLBACK=false` and `EGRESS_VERIFY_ENABLED=true`. Never silently switch required Webshare routing to local.

## G. Account database recovery

Account storage is `ACCOUNT_DATA_DIR/global-browser.sqlite`, default `data/global-browser.sqlite`. It includes users, SUPER_ADMIN, password hashes, subscriptions, plans/prices, notifications, preferences, admin/system configuration and audits. Private directories require owner-only mode 0700; files require 0600. Setup checks existing permissions rather than replacing data.

Run doctor first. Inspect port and lock results separately. Linux `lslocks`, or `lsof data/server.lock data/accounts.lock` if installed, can identify holders. Doctor reports a PID and verified Global Browser identity where accessible. A public health response alone cannot prove process ownership. Inspect the expected process locally and stop it gracefully. Never casually delete `data`, SQLite sidecars or lock files.

```sh
./scripts/account-backup.sh backup
./scripts/account-backup.sh backup --include-env
```

These create new private `backups/TIMESTAMP.gbbackup` folders using SQLite's online backup API, including committed WAL content. A busy writer causes a safe retry error. This differs from `scripts/backup.py`, which backs up **source to GitHub**, not accounts/configuration. Transfer/store snapshots through encrypted storage or authenticated encrypted transport (SSH/SCP); permissions alone do not encrypt files. Never commit private backups or credentials. Snapshot folders, SQLite and `.env` are ignored.

On a fresh clone, restore before setup:

```sh
./scripts/account-backup.sh restore /absolute/private/snapshot.gbbackup
./scripts/setup-local.sh
./scripts/run-local.sh
```

To import configuration too, use a snapshot made with `--include-env`, **before setup creates `.env`**:

```sh
./scripts/account-backup.sh restore /absolute/private/snapshot.gbbackup --import-env
./scripts/setup-local.sh
```

Restore refuses active locks, nonempty destinations, symlinks, insecure permissions, damaged databases and existing `.env` on import. For an installation with existing data: stop the server, preserve its backup, and restore into a **new** directory:

```sh
./scripts/account-backup.sh restore /absolute/private/snapshot.gbbackup --target /absolute/private/recovered-data
```

Verify recovery, then explicitly set `ACCOUNT_DATA_DIR` to that directory in `.env`, rerun setup and start. Original data remains intact. Review absolute data paths imported from another computer. Production migrations are transactional; restoration does not replace/duplicate an owner.

## H. Cloudflare testing

Install `cloudflared` separately. The local server must already be healthy. In another terminal:

```sh
cloudflared tunnel --url http://127.0.0.1:8080
```

Set private `.env` `ALLOWED_ORIGINS` to the **exact active HTTPS URL origin** printed by Cloudflare, without path, trailing slash or wildcard. For a same-host tunnel connecting to 127.0.0.1, set `TRUSTED_PROXY_CIDRS=127.0.0.1/32`. Restart Global Browser to load changes. Keep the tunnel terminal running. Restarting the tunnel may generate a new URL; update the allowed origin accordingly.

Quick Tunnels are for development/testing. Protect exposure with application authentication, a securely configured owner and suitable access restrictions. For ongoing public service see [deployment instructions](docs/deployment.md).

## I. Foreground vs background operation

Foreground:

```sh
./scripts/run-local.sh
```

Supported Linux systemd user service (requires a usable user manager):

```sh
./scripts/install-local-service.sh
systemctl --user status global-browser.service
systemctl --user restart global-browser.service
systemctl --user stop global-browser.service
systemctl --user disable --now global-browser.service
```

It builds the embedded app, checks sandboxing, restarts on failure and starts with your user session. Reinstall after code/frontend updates to rebuild. Host-level lingering is not changed. It uses the same `.env` and browser selection as foreground.

For hosts without a usable user service manager:

```sh
./scripts/background.sh start
./scripts/background.sh status
./scripts/background.sh restart
./scripts/background.sh stop
```

The detached helper survives terminal closure but is not a boot service or failure supervisor. Stop the active mode before switching. No Webshare changes, database reset or sandbox changes are needed.

## J. Common errors and fixes

| Error | Safe recovery |
| --- | --- |
| `account storage is unavailable` | Doctor: check ownership, private permissions, integrity and lock holder. Reuse/gracefully stop the existing server. Recover damage into new storage; never reset data to fix a lock. |
| `address already in use` | Inspect port and health. Reuse the server or stop a verified instance. Another free port is an explicit choice, but does not allow two servers on one database. |
| `cross-origin requests are not allowed` | Match the actual origin exactly in `ALLOWED_ORIGINS`, especially after tunnel URL changes. Check scoped proxy trust and restart after editing `.env`. |
| `could not start isolated Chromium` | Doctor/self-test: check native browser, bubblewrap, runtime permissions and namespaces. Ask for scoped host-policy review; preserve sandboxing. |
| `routing verification URLs must resolve only to public addresses` | Inspect public endpoint DNS and local resolver/filter behavior; every answer must be public. Keep SSRF checks. Never substitute localhost or weaken validation. |
| `CONNECTION_FAILED` | Run proxy probes; check authorized proxy reachability, network/DNS, provider and verification endpoint availability. Keep required routing enabled. |
| Missing `.env` | Run setup; privately configure routing or restore it. A clone contains no credentials. |
| Missing browser executable | Install native Chrome/Chromium for your architecture under `/usr` or `/opt`; empty `BROWSER_PATH` enables detection. Rerun doctor. |
| Expired/unavailable proxy / `AUTH_FAILED` | Inspect your provider account privately, intentionally configure updated credentials/endpoints and retest. No local fallback. |
| Temporary browser connection loss | Keep the page open while it reconnects. The viewer checks session availability using your account cookie and browser token; an offline check alone does not mark it closed. A refreshed page can recover while the underlying session is still valid. |
| Browser session really ended | A server restart, logout, expiry, worker crash, administrator termination, or exceeding the configured disconnected-session grace period can end it. The viewer clears old tabs/images/controls. Open a new browser after resolving the cause. Logs include safe `browser stream disconnected` causes such as `heartbeat_timeout` or `frame_ack_timeout`; private URLs/tokens are excluded. |
| Website HTTP 403 / 404 | These describe the destination or a page resource, not a browser connection failure. A healthy session stays open so you can navigate elsewhere. Respect website access restrictions; do not bypass detection or anti-bot controls. |
| `undefined: localMaintenance` | Build the entire package with `go build ./cmd/server` or supplied launch scripts. `cmd/server/local.go` implements required maintenance; include it in source updates. Single-file `go run cmd/server/main.go` omits companion files. |

## K. Updating from GitHub

Git-tracked source/examples/docs differ from private `.env`, persistent SQLite and private backup snapshots. Ignored files normally survive pull, but destructive Git cleanup can erase them. Back up accounts/configuration, stop the active server and review source edits:

```sh
./scripts/account-backup.sh backup --include-env
git status
git pull --ff-only
./scripts/setup-local.sh
./scripts/run-local.sh
```

Use the appropriate background stop/start commands when applicable. Resolve conflicts/diverged history deliberately. Never use `git reset --hard` or `git clean -fdx` as setup/recovery shortcuts. Reinstall the user service to rebuild after updating. Private state is reused; pending migrations are transactional.

## L. Quick command reference

| Action | Command |
| --- | --- |
| First-time setup | `./scripts/setup-local.sh` |
| Normal start | `./scripts/run-local.sh` |
| Diagnostics | `./scripts/doctor.sh` |
| Configure proxies | `./scripts/configure-webshare.sh` |
| Verify proxies | `./scripts/test-proxy.sh` |
| Local website | `http://127.0.0.1:8080` |
| Health | `curl --fail http://127.0.0.1:8080/api/health` |
| Sandbox test | `./scripts/browser-self-test.sh` |
| Create owner / intentional password rotation | `./scripts/create-owner.sh` |
| Account backup | `./scripts/account-backup.sh backup` |
| Backup including configuration | `./scripts/account-backup.sh backup --include-env` |
| Restore into empty storage | `./scripts/account-backup.sh restore /absolute/private/snapshot.gbbackup` |
| Install/start user service | `./scripts/install-local-service.sh` |
| Service status / stop / restart | `systemctl --user status global-browser.service`, `stop`, `restart` |
| Service logs | `journalctl --user -u global-browser.service -n 50 --no-pager` |
| Detached start / status / stop / restart | `./scripts/background.sh start`, `status`, `stop`, `restart` |
| Public test tunnel (cloudflared required) | `cloudflared tunnel --url http://127.0.0.1:8080` |
| Build / tests / vet | `go build ./...`, `go test ./...`, `go vet ./...` |
| Helper tests | `python3 -m unittest discover -s scripts -p 'test_*.py'` |
