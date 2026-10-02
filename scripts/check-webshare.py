#!/usr/bin/env python3
"""Opt-in real Chromium session checks against a running Webshare server."""
import json
import sys
import urllib.error
import urllib.request
from webshare_env import environment


def main():
    base = sys.argv[1] if len(sys.argv) > 1 else 'http://127.0.0.1:8080'
    env = environment()

    def request(path, data=None, token=None, method=None):
        headers = {'Content-Type': 'application/json'}
        if token:
            headers['Authorization'] = 'Bearer ' + token
        req = urllib.request.Request(base + path, data=json.dumps(data).encode() if data else None,
                                     headers=headers, method=method)
        with urllib.request.urlopen(req, timeout=225) as response:
            body = response.read()
            return json.loads(body) if body else None

    health = request('/api/health')
    if health.get('mode') != 'webshare':
        raise ValueError('Start the server in Webshare mode before running this check.')
    print('PASS /api/health: HTTP 200, webshare', flush=True)
    regions = request('/api/regions')
    if regions.get('mode') != 'webshare':
        raise ValueError('Regions endpoint did not report Webshare mode.')
    print('PASS /api/regions: HTTP 200, webshare', flush=True)
    failures = 0
    for region in regions['regions']:
        code = region['code']
        if not region['enabled']:
            continue
        configured = bool(env.get(f'{code}_PROXY_SERVER'))
        session = None
        try:
            session = request('/api/sessions', {'url': 'https://example.com', 'region': code})
            routing = session['routing']
            if (not configured or session['mode'] != 'webshare' or routing['status'] != 'verified'
                    or routing.get('observed_region') != code or not routing.get('observed_ip')):
                raise ValueError('Session returned inconsistent routing metadata.')
            print(f'{code}: VERIFIED — Chromium loaded example.com; '
                  f'IP {routing["observed_ip"]}, country {routing["observed_region"]}', flush=True)
        except urllib.error.HTTPError as error:
            if not configured and error.code == 503:
                body = json.load(error)
                detail = body.get('error', {})
                if detail.get('code') != 'routing_failed' or 'not configured' not in detail.get('message', ''):
                    raise ValueError('Missing route did not fail closed.')
                print(f'{code}: UNCONFIGURED — HTTP 503, no local fallback', flush=True)
            else:
                failures += 1
                print(f'{code}: FAILED — HTTP {error.code}; run test-proxy.sh for diagnosis', flush=True)
        except (ValueError, KeyError, OSError):
            failures += 1
            print(f'{code}: FAILED — could not confirm real Chromium routing', flush=True)
        finally:
            if session:
                request('/api/sessions/' + session['id'], token=session['access_token'], method='DELETE')
                print(f'{code}: PASS End Session cleanup', flush=True)
    for url in ['http://localhost', 'http://127.0.0.1', 'http://[::1]',
                'http://169.254.169.254', 'http://10.0.0.1', 'http://172.16.0.1',
                'http://192.168.1.1', 'http://[fd00::1]', 'file:///etc/passwd', 'invalid']:
        try:
            session = request('/api/sessions', {'url': url, 'region': 'US'})
            request('/api/sessions/' + session['id'], token=session['access_token'], method='DELETE')
            raise ValueError('Unsafe destination was accepted.')
        except urllib.error.HTTPError as error:
            if error.code != 400:
                raise ValueError('Unsafe destination did not return HTTP 400.')
    print('PASS SSRF destinations rejected with HTTP 400', flush=True)
    if not any(env.get(f'{r["code"]}_PROXY_SERVER') for r in regions['regions'] if r['enabled']):
        raise ValueError('No configured country was tested.')
    return 1 if failures else 0


if __name__ == '__main__':
    try:
        sys.exit(main())
    except (ValueError, OSError, KeyError):
        print('Live check failed; verify server mode and local setup. No credentials were printed.', file=sys.stderr)
        sys.exit(1)
