#!/usr/bin/env python3
"""Independent Direct proxy diagnostic. Browser verification remains authoritative."""
import ipaddress
import json
import os
import subprocess
import sys
import tempfile
from urllib.parse import urlsplit
from webshare_env import COUNTRIES, environment, valid_proxy


def curl_value(value):
    return '"' + value.replace('\\', '\\\\').replace('"', '\\"') + '"'


def probe(region, env):
    result = {'Region': region, 'Configured': 'no', 'Auth': '—', 'Observed IP': '—',
              'Observed Country': '—', 'Status': 'UNCONFIGURED'}
    proxy = env.get(f'{region}_PROXY_SERVER', '')
    if not proxy:
        return result
    result['Configured'] = 'yes'
    username, password = env.get('WEBSHARE_USERNAME', ''), env.get('WEBSHARE_PASSWORD', '')
    if not username or not password:
        result['Auth'] = 'missing credentials'
        return result
    verify = env.get('ROUTING_VERIFY_URL') or 'https://ipapi.co/json/'
    endpoint = urlsplit(verify)
    if (not valid_proxy(proxy) or endpoint.scheme != 'https' or not endpoint.hostname
            or endpoint.username is not None or any(c in username + password + verify for c in '\r\n\x00')):
        result['Status'] = 'CONNECTION_FAILED'
        return result
    # Secrets go through stdin, never curl command arguments, stdout or stderr.
    with tempfile.TemporaryDirectory(prefix='global-browser-probe-') as directory:
        body = os.path.join(directory, 'body')
        config = '\n'.join([
            'silent', 'proxytunnel', 'noproxy = ""', 'proto = "=https"', 'max-time = 30',
            'max-filesize = 16384', 'proxy = ' + curl_value(proxy),
            'proxy-user = ' + curl_value(username + ':' + password),
            'url = ' + curl_value(verify), 'output = ' + curl_value(body),
            'write-out = "%{http_connect} %{http_code}"',
        ]) + '\n'
        try:
            process = subprocess.run(['curl', '--disable', '--config', '-'], input=config,
                                     capture_output=True, text=True, timeout=35)
        except (OSError, subprocess.TimeoutExpired):
            result['Status'] = 'CONNECTION_FAILED'
            return result
        codes = process.stdout.split()
        if codes and codes[0] == '407':
            result.update(Auth='failed', Status='AUTH_FAILED')
            return result
        if codes and codes[0] == '200':
            result['Auth'] = 'accepted'
        if process.returncode or codes != ['200', '200']:
            result['Status'] = 'CONNECTION_FAILED'
            return result
        try:
            with open(body) as response:
                observed = json.load(response)
            address = ipaddress.ip_address(observed['ip'])
            country = observed['country_code']
            if not address.is_global or not isinstance(country, str) or len(country) != 2 or not country.isascii() or not country.isalpha() or not country.isupper():
                raise ValueError()
            result.update({'Observed IP': str(address), 'Observed Country': country,
                           'Status': 'VERIFIED' if country == region else 'MISMATCH'})
        except (OSError, ValueError, KeyError, TypeError):
            result['Status'] = 'CONNECTION_FAILED'
    return result


def main():
    env = environment()
    selected = os.environ.get('REGION', '').upper()
    if selected and (len(selected) != 2 or not selected.isascii() or not selected.isalpha()):
        raise ValueError('REGION must be a two-letter country code')
    if selected and selected not in COUNTRIES:
        raise ValueError('REGION must select one of the five active MVP regions')
    regions = [selected] if selected else list(COUNTRIES)
    for key in ('ROUTING_MODE', 'WEBSHARE_USERNAME', 'WEBSHARE_PASSWORD'):
        print(f'{key} loaded: {"yes" if env.get(key) else "no"}')
    print('Region | Configured | Auth | Observed IP | Observed Country | Status', flush=True)
    results = []
    for region in regions:
        result = probe(region, env)
        print(' | '.join(result.values()), flush=True)
        results.append(result)
    return 0 if any(r['Status'] == 'VERIFIED' for r in results) and all(
        r['Status'] in ('VERIFIED', 'UNCONFIGURED') for r in results) else 1


if __name__ == '__main__':
    try:
        sys.exit(main())
    except (ValueError, OSError):
        print('Unable to read configuration; check .env syntax.', file=sys.stderr)
        sys.exit(1)
