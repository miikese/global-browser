#!/usr/bin/env python3
"""Idempotent setup: explicit routing choice, production migrations, no defaults."""
import argparse
import os
import platform
import subprocess
import sys
import sqlite3

from local_common import (ROOT, data_directory, database_status, dependencies,
                          private_directory, private_file, run_check, storage_locks)
from webshare_env import read_env, runtime_environment, update_env


def ensure_env():
    path = ROOT / '.env'
    if path.exists() or path.is_symlink():
        private_file(path)
        read_env(path)
        print('PASS existing .env preserved')
        return False
    text = (ROOT / '.env.example').read_text().replace('ROUTING_MODE=local', 'ROUTING_MODE=')
    fd = os.open(path, os.O_WRONLY | os.O_CREAT | os.O_EXCL | os.O_NOFOLLOW, 0o600)
    with os.fdopen(fd, 'w') as output:
        output.write(text)
        output.flush()
        os.fsync(output.fileno())
    print('PASS private .env created from safe template')
    return True


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--non-interactive', action='store_true', help='fail with guidance when private input is needed')
    parser.add_argument('--local', action='store_true', help='explicitly select local preview for an unconfigured installation')
    parser.add_argument('--skip-owner', action='store_true', help='explicitly defer owner creation until after restoring data')
    parser.add_argument('--restore', metavar='BACKUP', help='restore into an empty account directory before setup')
    args = parser.parse_args()
    os.umask(0o077)
    print(f'Platform: {platform.system()} / {platform.machine()}', flush=True)
    dependencies()
    ensure_env()
    values = runtime_environment()
    if args.local and values.get('ROUTING_MODE') not in ('', None, 'local'):
        raise ValueError('Existing routing settings preserved. Use configure-webshare.sh or explicitly edit .env to change routing.')
    if not values.get('ROUTING_MODE'):
        if args.local:
            update_env({'ROUTING_MODE': 'local'})
        elif args.non_interactive or not sys.stdin.isatty():
            raise ValueError('Routing choice required. Run setup in your terminal to configure Webshare privately, or use --local for an explicit local preview.')
        else:
            choice = input('Routing: [W]ebshare country proxies or [L]ocal preview? ').strip().lower()
            if choice in ('l', 'local'):
                update_env({'ROUTING_MODE': 'local'})
            elif choice in ('w', 'webshare'):
                subprocess.run([str(ROOT / 'scripts/configure-webshare.sh')], cwd=ROOT, check=True)
            else:
                raise ValueError('Choose Webshare or local preview; no routing choice was assumed.')
    values = runtime_environment(require_routing=True)
    if values['ROUTING_MODE'] == 'webshare' and not (values.get('WEBSHARE_USERNAME') and values.get('WEBSHARE_PASSWORD')):
        if args.non_interactive or not sys.stdin.isatty():
            raise ValueError('Webshare private configuration needed. Run ./scripts/configure-webshare.sh in your terminal.')
        subprocess.run([str(ROOT / 'scripts/configure-webshare.sh')], cwd=ROOT, check=True)
        values = runtime_environment(require_routing=True)
    directory = private_directory(data_directory(values), create=True)
    for name in ('bin', 'backups'):
        path = ROOT / name
        if not path.exists():
            private_directory(path, create=True)
        elif path.is_symlink() or not path.is_dir() or path.stat().st_uid != os.getuid():
            raise ValueError('Application directories must be real directories owned by your user.')
    if args.restore:
        from account_backup import restore
        restore(args.restore, directory)
    database = directory / 'global-browser.sqlite'
    # Holding the server lease prevents a server starting during initialization;
    # the Go migration code acquires accounts.lock itself.
    with storage_locks(directory, create=True, names=('server.lock',)):
        if database.exists() or database.is_symlink():
            private_file(database)
        run_check(values, '--initialize-storage')
        status = database_status(database)
    if status['owners']:
        print('PASS existing SUPER_ADMIN preserved; no credentials changed')
    elif args.skip_owner:
        print('WARNING owner creation deferred explicitly. Restore data or run ./scripts/create-owner.sh before public use.')
    elif args.non_interactive or not sys.stdin.isatty():
        raise ValueError('No protected owner exists. Run ./scripts/create-owner.sh privately in your terminal, then rerun setup. For planned restoration use --skip-owner.')
    else:
        print('Create the first SUPER_ADMIN privately; there is no default password.')
        subprocess.run([str(ROOT / 'scripts/create-owner.sh')], cwd=ROOT, check=True)
    run_check(values, '--check-config')
    run_check(values, '--browser-self-test')
    print('PASS setup complete. Start: ./scripts/run-local.sh')
    if values['ROUTING_MODE'] == 'webshare':
        print('Verify configured countries: ./scripts/test-proxy.sh. Each browser launch also requires live egress verification.')


if __name__ == '__main__':
    try:
        main()
    except ValueError as error:
        print(str(error), file=sys.stderr)
        sys.exit(1)
    except (OSError, sqlite3.Error, subprocess.SubprocessError, EOFError, KeyboardInterrupt):
        print('Setup stopped. Existing data and configuration were preserved; check permissions and dependencies.', file=sys.stderr)
        sys.exit(1)
