#!/usr/bin/env python3
import os
import sys
from webshare_env import COUNTRIES, ROOT, runtime_environment

try:
    env = runtime_environment(require_routing=True)
    if not (ROOT / '.env').exists():
        print('No .env file; using explicitly exported routing settings.', flush=True)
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
    os.execvpe('go', ['go', 'run', './cmd/server'], env)
except ValueError as error:
    print(str(error), file=sys.stderr)
    sys.exit(1)
except OSError:
    print('Unable to load local configuration or start Go. Check .env syntax and Go installation.', file=sys.stderr)
    sys.exit(1)
