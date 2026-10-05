#!/usr/bin/env python3
"""Prompt privately and send an owner password only through the helper's stdin."""
import getpass
import json
import subprocess
import sys
import warnings
from webshare_env import ROOT, environment


def main():
    # getpass must never fall back to echoed input if terminal control fails.
    warnings.simplefilter('error', getpass.GetPassWarning)
    if not sys.stdin.isatty() or not sys.stdout.isatty():
        raise ValueError('Secure interactive input is required. Run ./scripts/create-owner.sh in your terminal.')
    if sys.argv[1:] not in ([], ['--docker']):
        raise ValueError('Use ./scripts/create-owner.sh, optionally with --docker on the deployment host.')
    email = input('Owner email [emmanlemichel2019@gmail.com]: ').strip() or 'emmanlemichel2019@gmail.com'
    password = getpass.getpass('Password: ')
    confirmation = getpass.getpass('Confirm password: ')
    if not password or password != confirmation:
        raise ValueError('A matching password and confirmation are required.')
    if not 12 <= len(password.encode('utf-8')) <= 72:
        raise ValueError('Password must contain between 12 and 72 UTF-8 bytes.')
    command = ['go', 'run', './cmd/owner']
    if sys.argv[1:] == ['--docker']:
        command = ['docker', 'compose', 'exec', '-T', 'server', '/app/owner']
    result = subprocess.run(command, cwd=ROOT, env=environment(),
                            input=json.dumps({'email': email, 'password': password}).encode(),
                            check=False)
    password = confirmation = ''
    return result.returncode


if __name__ == '__main__':
    try:
        sys.exit(main())
    except (ValueError, OSError, EOFError, KeyboardInterrupt, getpass.GetPassWarning) as error:
        print(str(error) if isinstance(error, ValueError) else 'Owner setup stopped. No password was printed.', file=sys.stderr)
        sys.exit(1)
