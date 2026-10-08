#!/usr/bin/env python3
"""Run the compiled server with the existing private .env infrastructure values."""
import os
import sys
from webshare_env import ROOT, runtime_environment

try:
    if sys.argv[1:] not in ([], ['--browser-self-test'], ['--health-check']):
        raise ValueError('Unsupported runtime command')
    env = runtime_environment(service=True)
    binary = ROOT / 'bin' / 'server'
    if not binary.is_file():
        print('Build first: go build -o bin/server ./cmd/server', file=sys.stderr)
        sys.exit(1)
    os.chdir(ROOT)
    os.execve(binary, [str(binary), *sys.argv[1:]], env)
except (ValueError, OSError):
    print('Unable to load local configuration or run the server.', file=sys.stderr)
    sys.exit(1)
