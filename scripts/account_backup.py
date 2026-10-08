#!/usr/bin/env python3
"""Private SQLite snapshots; restore only to empty storage, never over live data."""
import argparse
import datetime
import os
from pathlib import Path
import shutil
import sqlite3
import sys
import tempfile
import time

from local_common import (ROOT, data_directory, database_status, private_directory,
                          private_file, storage_locks)
from webshare_env import environment, read_env


def snapshot(source, destination):
    """SQLite online backup includes committed WAL content, with a deadline."""
    deadline = time.monotonic() + 30

    def progress(status, remaining, total):
        if time.monotonic() > deadline:
            raise ValueError('SQLite backup timed out; retry when storage is idle.')

    fd = os.open(destination, os.O_CREAT | os.O_EXCL | os.O_WRONLY | os.O_NOFOLLOW, 0o600)
    os.close(fd)
    source_db = sqlite3.connect(Path(source).absolute().as_uri() + '?mode=ro', uri=True, timeout=2)
    destination_db = sqlite3.connect(destination, timeout=2)
    try:
        source_db.backup(destination_db, pages=256, progress=progress, sleep=.1)
    finally:
        source_db.close()
        destination_db.close()
    database_status(destination)
    with open(destination, 'rb') as output:
        os.fsync(output.fileno())


def backup(directory, output=None, include_env=False):
    directory = private_directory(directory)
    if output is None:
        base = private_directory(ROOT / 'backups', create=True)
        stamp = datetime.datetime.now(datetime.timezone.utc).strftime('%Y%m%dT%H%M%S%fZ')
        output = base / (stamp + '.gbbackup')
    output = Path(output).absolute()
    private_directory(output.parent)
    if output.exists() or output.is_symlink():
        raise ValueError('Backup destination already exists; choose a new name. No backup was overwritten.')
    # New private folder is a recovery artifact, never a Git source backup.
    output.mkdir(mode=0o700)
    try:
        with storage_locks(directory, names=('accounts.lock',)):
            database_status(directory / 'global-browser.sqlite')
            snapshot(directory / 'global-browser.sqlite', output / 'global-browser.sqlite')
        if include_env:
            private_file(ROOT / '.env')
            read_env(ROOT / '.env')
            fd = os.open(output / '.env', os.O_WRONLY | os.O_CREAT | os.O_EXCL, 0o600)
            with os.fdopen(fd, 'wb') as destination:
                destination.write((ROOT / '.env').read_bytes())
                destination.flush()
                os.fsync(destination.fileno())
    except BaseException:
        # Only our newly created, incomplete snapshot is removed.
        shutil.rmtree(output)
        raise
    print('PASS private SQLite backup created:', output, flush=True)
    if include_env:
        print('Private configuration included. Transport/store this folder using encrypted storage or an authenticated encrypted connection.', flush=True)
    return output


def restore(source, directory, import_env=False):
    source = private_directory(source)
    source_db = source / 'global-browser.sqlite'
    database_status(source_db)
    directory = private_directory(directory, create=True)
    env_path = ROOT / '.env'
    if import_env:
        private_file(source / '.env')
        read_env(source / '.env')
        if env_path.exists() or env_path.is_symlink():
            raise ValueError('Existing .env preserved. Configuration import requires a missing .env; review the backup privately instead.')
    # Hold both lease and account lock throughout the atomic restoration.
    with storage_locks(directory, create=True):
        if any(p.name not in ('server.lock', 'accounts.lock') for p in directory.iterdir()):
            raise ValueError('Restore requires an empty private account directory. Existing data preserved; use --target with a new directory.')
        fd, name = tempfile.mkstemp(prefix='.restore-', dir=directory)
        os.close(fd)
        temporary = Path(name)
        temporary.unlink()
        try:
            snapshot(source_db, temporary)
            # link refuses to overwrite any concurrently created destination.
            os.link(temporary, directory / 'global-browser.sqlite', follow_symlinks=False)
        finally:
            temporary.unlink(missing_ok=True)
        if import_env:
            fd = os.open(env_path, os.O_WRONLY | os.O_CREAT | os.O_EXCL | os.O_NOFOLLOW, 0o600)
            with os.fdopen(fd, 'wb') as destination:
                destination.write((source / '.env').read_bytes())
                destination.flush()
                os.fsync(destination.fileno())
        fd = os.open(directory, os.O_RDONLY | os.O_DIRECTORY)
        try:
            os.fsync(fd)
        finally:
            os.close(fd)
    print('PASS database restored; users, owner, plans, subscriptions and settings preserved:', directory, flush=True)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    commands = parser.add_subparsers(dest='action', required=True)
    save = commands.add_parser('backup', help='SQLite online backup; existing server may remain running')
    save.add_argument('--output', help='new folder under a private 0700 parent directory')
    save.add_argument('--include-env', action='store_true', help='include private .env for secure off-Git transfer')
    load = commands.add_parser('restore', help='restore to empty storage; stop the server first')
    load.add_argument('backup')
    load.add_argument('--target', help='empty private directory; defaults to ACCOUNT_DATA_DIR')
    load.add_argument('--import-env', action='store_true', help='also import configuration only if .env is absent')
    args = parser.parse_args()
    os.umask(0o077)
    if args.action == 'backup':
        backup(data_directory(environment()), args.output, args.include_env)
    else:
        directory = Path(args.target).absolute() if args.target else data_directory(environment())
        restore(args.backup, directory, args.import_env)


if __name__ == '__main__':
    try:
        main()
    except ValueError as error:
        print(str(error), file=sys.stderr)
        sys.exit(1)
    except (OSError, sqlite3.Error, KeyboardInterrupt):
        print('Account recovery failed. Existing data was preserved; check private permissions, storage locks and backup integrity.', file=sys.stderr)
        sys.exit(1)
