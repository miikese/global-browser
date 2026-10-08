"""Local .env handling: parse values as data, never execute shell code."""
import os
import getpass
import http.cookiejar
import json
from pathlib import Path
import re
import shlex
import tempfile
import sys
import urllib.request
import warnings
from urllib.parse import urlsplit

ROOT = Path(__file__).resolve().parents[1]
COUNTRIES = {'JP': 'Japan', 'US': 'United States', 'GB': 'United Kingdom',
             'DE': 'Germany', 'ES': 'Spain'}


def prompt_credentials():
    """Read diagnostic login credentials privately; never use process arguments."""
    warnings.simplefilter('error', getpass.GetPassWarning)
    if not sys.stdin.isatty() or not sys.stderr.isatty():
        raise ValueError('Secure interactive login is required. Run this check in your terminal.')
    print('Email [emmanlemichel2019@gmail.com]: ', end='', file=sys.stderr, flush=True)
    line = sys.stdin.readline()
    if not line:
        raise ValueError('Login input ended.')
    return {'email': line.strip() or 'emmanlemichel2019@gmail.com',
            'password': getpass.getpass('Password: ')}


def authenticated_opener(base):
    opener = urllib.request.build_opener(urllib.request.HTTPCookieProcessor(http.cookiejar.CookieJar()))
    credentials = prompt_credentials()
    with opener.open(base.rstrip('/') + '/api/auth/csrf', timeout=30) as response:
        csrf = json.load(response)['csrf_token']
    request = urllib.request.Request(base.rstrip('/') + '/api/auth/login',
                                     data=json.dumps(credentials).encode(),
                                     headers={'Content-Type': 'application/json', 'X-CSRF-Token': csrf})
    try:
        with opener.open(request, timeout=30) as response:
            result = json.load(response)
            opener.addheaders = [('X-CSRF-Token', result['csrf_token'])]
    finally:
        credentials['password'] = ''
    return opener


def read_env(path=None):
    path = ROOT / '.env' if path is None else Path(path)
    values = {}
    if not path.exists():
        return values
    for number, line in enumerate(path.read_text().splitlines(), 1):
        if not line.strip() or line.lstrip().startswith('#'):
            continue
        match = re.fullmatch(r'\s*(?:export\s+)?([A-Za-z_][A-Za-z0-9_]*)\s*=(.*)', line)
        if not match:
            raise ValueError(f'Invalid .env assignment on line {number}')
        tokens = shlex.split(match[2], comments=True, posix=True)
        if len(tokens) > 1:
            raise ValueError(f'Quote spaces in .env value on line {number}')
        values[match[1]] = tokens[0] if tokens else ''
    return values


def environment():
    return {**read_env(), **os.environ}


def runtime_environment(service=False, require_routing=False):
    """One browser/config selection policy for foreground and user services."""
    values = environment()
    if require_routing and not values.get('ROUTING_MODE'):
        raise ValueError('PROXY_CONFIGURATION_ERROR: set ROUTING_MODE explicitly in .env or the environment. '
                         'Run ./scripts/configure-webshare.sh for Webshare, or ROUTING_MODE=local ./scripts/run-local.sh for a local preview.')
    # Standard install paths can disappear when moving a private .env between
    # computers. Let production detect the new native installation in that case.
    # Keep valid explicit selections and custom selections intact.
    standard = ('/usr/bin/google-chrome', '/usr/bin/google-chrome-stable',
                '/opt/google/chrome/chrome', '/usr/bin/chromium',
                '/usr/lib/chromium/chromium', '/usr/lib/chromium-browser/chromium-browser')
    if values.get('BROWSER_PATH') in standard and not Path(values['BROWSER_PATH']).is_file():
        values['BROWSER_PATH'] = ''
    if not values.get('BROWSER_PATH') and Path('/usr/bin/google-chrome').is_file():
        values['BROWSER_PATH'] = '/usr/bin/google-chrome'
    if service:
        values['GLOBAL_BROWSER_SERVICE'] = '1'
    return values


def valid_proxy(value):
    try:
        u = urlsplit(value)
        return (u.scheme in ('http', 'https') and bool(u.hostname)
                and u.port is not None and 1 <= u.port <= 65535
                and u.username is None and u.password is None
                and not u.path and not u.query and not u.fragment
                and '?' not in value and '#' not in value
                and not any(c.isspace() or c in '_%\\' for c in u.hostname)
                and not any(c.isspace() for c in value))
    except ValueError:
        return False


def update_env(updates, path=None):
    path = ROOT / '.env' if path is None else Path(path)
    if path.is_symlink():
        raise ValueError('.env must be a regular file, not a symbolic link')
    text = path.read_text() if path.exists() else (ROOT / '.env.example').read_text()
    read_env(path)  # Refuse malformed existing configuration before changing it.
    lines, written = [], set()
    for line in text.splitlines():
        match = re.match(r'\s*(?:export\s+)?([A-Za-z_][A-Za-z0-9_]*)\s*=', line)
        key = match[1] if match else None
        if key in updates:
            if key not in written:
                lines.append(f'{key}={shlex.quote(updates[key])}')
                written.add(key)
        else:
            lines.append(line)
    for key, value in updates.items():
        if key not in written:
            lines.append(f'{key}={shlex.quote(value)}')
    fd, temporary = tempfile.mkstemp(prefix='.env.', dir=path.parent)
    try:
        with os.fdopen(fd, 'w') as output:
            output.write('\n'.join(lines) + '\n')
            output.flush()
            os.fsync(output.fileno())
        os.chmod(temporary, 0o600)
        os.replace(temporary, path)
    finally:
        if os.path.exists(temporary):
            os.unlink(temporary)
