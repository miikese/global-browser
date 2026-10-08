#!/usr/bin/env python3
import os
import sys
from webshare_env import ROOT, runtime_environment

try:
    env = runtime_environment()
    if not (ROOT / '.env').exists():
        print('No .env file; using exported settings and application defaults.', flush=True)
    if env.get('ROUTING_MODE', 'local') == 'webshare':
        print('Routing mode: webshare', flush=True)
        for key in ('WEBSHARE_USERNAME', 'WEBSHARE_PASSWORD'):
            print(f'{key}: {"configured" if env.get(key) else "missing"}', flush=True)
        if not env.get('WEBSHARE_USERNAME') or not env.get('WEBSHARE_PASSWORD'):
            print('RUN THIS IN YOUR TERMINAL:\n./scripts/configure-webshare.sh', file=sys.stderr)
            sys.exit(1)
    os.chdir(ROOT)
    os.execvpe('go', ['go', 'run', './cmd/server'], env)
except (ValueError, OSError):
    print('Unable to load local configuration or start Go. Check .env syntax and Go installation.', file=sys.stderr)
    sys.exit(1)
