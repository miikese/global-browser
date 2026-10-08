#!/bin/sh
# Keep the existing app running as the current unprivileged user's service.
set -eu
project_dir=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
cd "$project_dir"
mkdir -p bin
chmod 700 bin
go build -trimpath -o bin/server ./cmd/server
unit_dir="${XDG_CONFIG_HOME:-$HOME/.config}/systemd/user"
mkdir -p "$unit_dir"
python3 - "$project_dir" "$unit_dir/global-browser.service" <<'PY'
import os,sys
from pathlib import Path
root, output = sys.argv[1:]
if any(c in root for c in '\n\r%"\\'):
    raise SystemExit('The project path cannot be represented safely in a systemd unit.')
text = f'''[Unit]
Description=Global Browser local MVP
After=network-online.target
Wants=network-online.target

[Service]
Type=simple
WorkingDirectory={root}
ExecStartPre=/usr/bin/python3 "{root}/scripts/run_installed.py" --browser-self-test
ExecStart=/usr/bin/python3 "{root}/scripts/run_installed.py"
Environment=GLOBAL_BROWSER_SERVICE=1
Restart=on-failure
RestartSec=5
TimeoutStopSec=15
UMask=0077

[Install]
WantedBy=default.target
'''
Path(output).write_text(text)
os.chmod(output,0o600)
PY
systemctl --user daemon-reload
if ! systemctl --user restart global-browser.service; then
    # A failed sandbox preflight must not leave an endless restart loop.
    systemctl --user stop global-browser.service
    printf '%s\n' 'The user-service runtime preflight failed. Inspect: journalctl --user -u global-browser' 'If foreground mode works but this host restricts user-service namespaces, use: ./scripts/background.sh start' >&2
    exit 1
fi
systemctl --user is-active --quiet global-browser.service
systemctl --user enable global-browser.service
printf '%s\n' 'Global Browser is running. Inspect it with: systemctl --user status global-browser.service'
