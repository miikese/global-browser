#!/bin/sh
set -eu

PROJECT_DIR=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
cd "$PROJECT_DIR"

# Verify one successful push before enabling unattended backups.
python3 scripts/backup.py

UNIT_DIR="${XDG_CONFIG_HOME:-$HOME/.config}/systemd/user"
mkdir -p "$UNIT_DIR"
cat > "$UNIT_DIR/global-browser-backup.service" <<EOF
[Unit]
Description=Back up Global Browser to GitHub

[Service]
Type=oneshot
WorkingDirectory="$PROJECT_DIR"
ExecStart=/usr/bin/python3 "$PROJECT_DIR/scripts/backup.py"
Environment=GIT_TERMINAL_PROMPT=0
Environment=GH_PROMPT_DISABLED=1
TimeoutStartSec=3min
UMask=0077
EOF

cat > "$UNIT_DIR/global-browser-backup.timer" <<'EOF'
[Unit]
Description=Back up Global Browser every five minutes

[Timer]
OnStartupSec=1min
OnUnitActiveSec=5min
AccuracySec=15s
Unit=global-browser-backup.service

[Install]
WantedBy=timers.target
EOF

systemctl --user daemon-reload
systemctl --user enable --now global-browser-backup.timer
printf '%s\n' 'Backups enabled every five minutes while this user session is running.'
