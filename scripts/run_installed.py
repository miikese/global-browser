#!/usr/bin/env python3
"""Run the compiled server with the existing private .env infrastructure values."""
import os
import sys
import sqlite3
import subprocess
from webshare_env import ROOT, runtime_environment
from local_common import configured_environment, startup_preflight

try:
    if sys.argv[1:] not in ([], ['--browser-self-test'], ['--health-check']):
        raise ValueError('Unsupported runtime command')
    env = runtime_environment(service=True, require_routing=not sys.argv[1:])
    binary = ROOT / 'bin' / 'server'
    if not binary.is_file():
        print('Build first: go build -o bin/server ./cmd/server', file=sys.stderr)
        sys.exit(1)
    if not sys.argv[1:]:
        env = configured_environment()
        env['GLOBAL_BROWSER_SERVICE'] = '1'
        startup_preflight(env, binary)
    os.chdir(ROOT)
    os.execve(binary, [str(binary), *sys.argv[1:]], env)
except ValueError as error:
    print(str(error), file=sys.stderr)
    sys.exit(1)
except (OSError, sqlite3.Error, subprocess.SubprocessError):
    print('Unable to load local configuration or run the server.', file=sys.stderr)
    sys.exit(1)
