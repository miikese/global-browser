#!/usr/bin/env python3
import getpass
import sys
import warnings
from webshare_env import COUNTRIES, read_env, update_env, valid_proxy


def main():
    warnings.simplefilter('error', getpass.GetPassWarning)
    if not sys.stdin.isatty() or not sys.stderr.isatty():
        raise ValueError('Run this setup in your own interactive terminal; password input is hidden.')
    read_env()
    print('Global Browser Webshare Setup\n')
    username = input('Webshare username: ').strip()
    password = getpass.getpass('Webshare password (hidden): ')
    if (not username or not password.strip() or any(c in username for c in ':\r\n\x00')
            or any(c in password for c in '\r\n\x00')
            or username == 'YOUR_CURRENT_WEBSHARE_USERNAME' or password == 'YOUR_NEW_ROTATED_PASSWORD'):
        raise ValueError('Enter current credentials, without line breaks or a colon in the username.')
    updates = {'ROUTING_MODE': 'webshare', 'WEBSHARE_USERNAME': username, 'WEBSHARE_PASSWORD': password}
    print('Enter replaces a region with an unconfigured value. Unrelated settings are preserved.')
    for code, name in COUNTRIES.items():
        while True:
            value = input(f'{name} proxy (http://IP:PORT, Enter to skip): ').strip()
            if not value or valid_proxy(value):
                updates[f'{code}_PROXY_SERVER'] = value
                break
            print('Use http://host:port or https://host:port, with no credentials or trailing path.')
    update_env(updates)
    print('\nConfiguration saved to .env\nROUTING_MODE=webshare\n.env permissions set to 600')
    print('Test: ./scripts/test-proxy.sh\nStart: ./scripts/run-local.sh')


if __name__ == '__main__':
    try:
        main()
    except (ValueError, OSError, EOFError, KeyboardInterrupt, getpass.GetPassWarning) as error:
        print('Setup cancelled.' if not isinstance(error, ValueError) else str(error), file=sys.stderr)
        sys.exit(1)
