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

FALLBACK_VERIFY_URL = 'https://ipwho.is/'


def curl_value(value):
    return '"' + value.replace('\\', '\\\\').replace('"', '\\"') + '"'


def valid_verification_url(value):
    try:
        endpoint = urlsplit(value)
        return (endpoint.scheme == 'https' and bool(endpoint.hostname)
                and endpoint.username is None and endpoint.password is None
                and not endpoint.fragment
                and (endpoint.port is None or 1 <= endpoint.port <= 65535)
                and not any(c.isspace() or c == '\x00' for c in value))
    except ValueError:
        return False


def verify_at(region, proxy, username, password, verify, result):
    """Return the observation and whether a temporary provider failure may retry."""
    result = {**result, 'Observed IP': '—', 'Observed Country': '—',
              'Status': 'CONNECTION_FAILED'}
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
        except subprocess.TimeoutExpired:
            return result, True
        except OSError:
            return result, False
        codes = process.stdout.split()
        if codes and codes[0] == '407':
            result.update(Auth='failed', Status='AUTH_FAILED')
            return result, False
        if codes and codes[0] == '200':
            result['Auth'] = 'accepted'
        # Curl 28 is a timeout; 63 is an oversized, unusable response.
        if process.returncode in (28, 63):
            return result, True
        if len(codes) != 2 or codes[0] != '200':
            return result, False
        if codes[1] != '200':
            retry = codes[1] == '429' or (codes[1].isdigit() and 500 <= int(codes[1]) <= 599)
            return result, retry
        if process.returncode:
            return result, False
        try:
            with open(body) as response:
                observed = json.load(response)
            if not isinstance(observed, dict) or not isinstance(observed.get('ip'), str):
                return result, True
            address = ipaddress.ip_address(observed['ip'])
            country = observed['country_code']
            country_name = observed.get('country')
            if (not isinstance(country, str) or len(country) != 2 or not country.isascii()
                    or not country.isalpha() or not country.isupper()
                    or (country_name is not None and not isinstance(country_name, str))):
                return result, True
            if not address.is_global:
                return result, False
            if country != region:
                result.update({'Observed IP': str(address), 'Observed Country': country,
                               'Status': 'MISMATCH'})
                return result, False
            # ipapi omits success; ipwho.is includes a boolean which must be true.
            if 'success' in observed and observed['success'] is not True:
                return result, True
            result.update({'Observed IP': str(address), 'Observed Country': country,
                           'Status': 'VERIFIED'})
        except (OSError, ValueError, KeyError, TypeError, UnicodeError):
            return result, True
    return result, False


def probe(region, env):
    result = {'Region': region, 'Configured': 'no', 'Auth': '—', 'Observed IP': '—',
              'Observed Country': '—', 'Status': 'UNCONFIGURED'}
    proxy = env.get(f'{region}_PROXY_SERVER', '')
    if not proxy:
        return result
    result['Configured'] = 'yes'
    username, password = env.get('WEBSHARE_USERNAME', ''), env.get('WEBSHARE_PASSWORD', '')
    if not username or not password:
        result.update(Auth='missing credentials', Status='CONNECTION_FAILED')
        return result
    primary = env.get('ROUTING_VERIFY_URL') or 'https://ipapi.co/json/'
    fallback = env.get('ROUTING_VERIFY_FALLBACK_URL') or FALLBACK_VERIFY_URL
    if (not valid_proxy(proxy) or not valid_verification_url(primary)
            or ':' in username or any(c in username + password for c in '\r\n\x00')):
        result['Status'] = 'CONNECTION_FAILED'
        return result
    result, retry = verify_at(region, proxy, username, password, primary, result)
    if retry and fallback != primary and valid_verification_url(fallback):
        result, _ = verify_at(region, proxy, username, password, fallback, result)
    return result


def main():
    env = environment()
    selected = os.environ.get('REGION', '').upper()
    if selected and (len(selected) != 2 or not selected.isascii() or not selected.isalpha()):
        raise ValueError('REGION must be a two-letter country code')
    if selected and selected not in COUNTRIES:
        raise ValueError('REGION must select one of the five active MVP regions')
    regions = [selected] if selected else ['US', 'GB', 'DE', 'ES', 'JP']
    print('Region | Observed IP | Observed Country | Status', flush=True)
    results = []
    for region in regions:
        result = probe(region, env)
        print(' | '.join(result[key] for key in ('Region', 'Observed IP', 'Observed Country', 'Status')), flush=True)
        results.append(result)
    return 0 if any(r['Status'] == 'VERIFIED' for r in results) and all(
        r['Status'] in ('VERIFIED', 'UNCONFIGURED') for r in results) else 1


if __name__ == '__main__':
    try:
        sys.exit(main())
    except (ValueError, OSError):
        print('Unable to read configuration; check .env syntax.', file=sys.stderr)
        sys.exit(1)
