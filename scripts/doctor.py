#!/usr/bin/env python3
"""Credential-free checks; live proxy probes are opt-in."""
import argparse
import platform
import shutil
import sqlite3
import subprocess
import sys

from local_common import (ROOT, check_port, configured_environment, data_directory,
                          database_status, dependencies, run_check, server_health, storage_locks)
from webshare_env import COUNTRIES


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--verify-proxies', action='store_true', help='perform live country proxy checks without displaying credentials')
    args = parser.parse_args()
    failures = 0

    def check(name, function, warning=False):
        nonlocal failures
        try:
            result = function()
            print('PASS ' + name, flush=True)
            return result
        except ValueError as error:
            print(('WARNING ' if warning else 'FAIL ') + name + ': ' + str(error), flush=True)
        except (OSError, sqlite3.Error, subprocess.SubprocessError):
            print(('WARNING ' if warning else 'FAIL ') + name + ': unavailable; inspect permissions, dependencies or private runtime logs.', flush=True)
        if not warning:
            failures += 1
        return None

    print(f'Platform: {platform.system()} / {platform.machine()}', flush=True)
    check('Go / bubblewrap / supported operating system', dependencies)
    values = check('Environment configuration', configured_environment)
    if values is None:
        return 1
    check('Production configuration / browser executable / verification DNS', lambda: run_check(values, '--check-config'))
    check('User namespaces / Chromium sandbox / runtime permissions', lambda: run_check(values, '--browser-self-test'))
    directory = data_directory(values)
    check('Account database integrity and private permissions', lambda: database_status(directory / 'global-browser.sqlite'))

    def locks():
        with storage_locks(directory):
            pass
    check('Database/server locks', locks, warning=True)
    check('Listen port availability (8080 by default)', lambda: check_port(values), warning=True)
    healthy = check('Health address configuration', lambda: server_health(values))
    print(('PASS' if healthy else 'WARNING') + ' Server health: ' +
          ('healthy endpoint on local configured port' if healthy else 'server is stopped or unhealthy'), flush=True)
    if values.get('ROUTING_MODE') == 'webshare':
        print(('PASS' if values.get('WEBSHARE_USERNAME') and values.get('WEBSHARE_PASSWORD') else 'FAIL') +
              ' Webshare credentials: ' + ('configured' if values.get('WEBSHARE_USERNAME') and values.get('WEBSHARE_PASSWORD') else 'missing'), flush=True)
        for code in COUNTRIES:
            print(('PASS' if values.get(code + '_PROXY_SERVER') else 'WARNING') +
                  f' Webshare {code}: ' + ('configured' if values.get(code + '_PROXY_SERVER') else 'unconfigured'), flush=True)
        if args.verify_proxies:
            from test_proxy import probe
            if not shutil.which('curl'):
                print('FAIL Proxy verification: install curl to use this optional diagnostic.', flush=True)
                failures += 1
            else:
                for code in COUNTRIES:
                    result = probe(code, values)
                    state = result['Status']
                    prefix = 'PASS' if state == 'VERIFIED' else ('WARNING' if state == 'UNCONFIGURED' else 'FAIL')
                    print(f'{prefix} Proxy verification {code}: {state}', flush=True)
                    failures += prefix == 'FAIL'
        else:
            print('WARNING Proxy verification not run. Use ./scripts/doctor.sh --verify-proxies or ./scripts/test-proxy.sh.', flush=True)
    else:
        print('WARNING Regional Webshare routing is not selected; current routing mode is explicit.', flush=True)
    return 1 if failures else 0


if __name__ == '__main__':
    sys.exit(main())
