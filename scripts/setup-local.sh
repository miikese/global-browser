#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
command -v python3 >/dev/null || { echo 'Python 3 is required. Ask your host administrator to install it, then retry.' >&2; exit 1; }
exec python3 scripts/setup_local.py "$@"
