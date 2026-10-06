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
ExecStart=/usr/bin/python3 "{root}/scripts/run_installed.py"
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
systemctl --user enable global-browser.service
systemctl --user restart global-browser.service
systemctl --user is-active --quiet global-browser.service
printf '%s\n' 'Global Browser is running. Inspect it with: systemctl --user status global-browser.service'
