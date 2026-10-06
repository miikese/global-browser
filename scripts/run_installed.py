#!/usr/bin/env python3
"""Run the compiled server with the existing private .env infrastructure values."""
import os
import sys
from pathlib import Path
from webshare_env import ROOT, environment

try:
    env = environment()
    binary = ROOT / 'bin' / 'server'
    if not binary.is_file():
        print('Build first: go build -o bin/server ./cmd/server', file=sys.stderr)
        sys.exit(1)
    if not env.get('BROWSER_PATH') and Path('/opt/google/chrome/chrome').is_file():
        env['BROWSER_PATH'] = '/opt/google/chrome/chrome'
    os.chdir(ROOT)
    os.execve(binary, [str(binary)], env)
except (ValueError, OSError):
    print('Unable to load local configuration or run the server.', file=sys.stderr)
    sys.exit(1)
