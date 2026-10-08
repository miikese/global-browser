#!/usr/bin/env python3
import os
import sys
import sqlite3
import subprocess
from webshare_env import COUNTRIES, ROOT
from local_common import configured_environment, startup_preflight

try:
    env = configured_environment()
    startup_preflight(env)
    print('Routing mode: ' + env['ROUTING_MODE'], flush=True)
    if env.get('ROUTING_MODE', 'local') == 'webshare':
        for key in ('WEBSHARE_USERNAME', 'WEBSHARE_PASSWORD'):
            print(f'{key}: {"configured" if env.get(key) else "missing"}', flush=True)
        for code in COUNTRIES:
            key = code + '_PROXY_SERVER'
            print(f'{key}: {"configured" if env.get(key) else "missing"}', flush=True)
        if not env.get('WEBSHARE_USERNAME') or not env.get('WEBSHARE_PASSWORD'):
            print('PROXY_CONFIGURATION_ERROR: Webshare credentials are missing.\nRUN THIS IN YOUR TERMINAL:\n./scripts/configure-webshare.sh', file=sys.stderr)
            sys.exit(1)
    os.chdir(ROOT)
    print('Open http://127.0.0.1:' + env.get('LISTEN_ADDR', '127.0.0.1:' + env.get('PORT', '8080')).rsplit(':', 1)[1], flush=True)
    os.execvpe('go', ['go', 'run', './cmd/server'], env)
except ValueError as error:
    print(str(error), file=sys.stderr)
    sys.exit(1)
except (OSError, sqlite3.Error, subprocess.SubprocessError):
    print('Unable to load local configuration or start Go. Check .env syntax and Go installation.', file=sys.stderr)
    sys.exit(1)
