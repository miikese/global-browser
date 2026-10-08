#!/usr/bin/env python3
"""Opt-in real Chromium session checks against a running Webshare server."""
import json
import sys
import time
import urllib.error
import urllib.request
from webshare_env import authenticated_opener


def main():
    base = sys.argv[1] if len(sys.argv) > 1 else 'http://127.0.0.1:8080'
    opener = authenticated_opener(base)

    def request(path, data=None, token=None, method=None):
        if data is not None:
            time.sleep(2.1)  # Respect the default session-creation rate limit.
        headers = {'Content-Type': 'application/json'}
        if token:
            headers['Authorization'] = 'Bearer ' + token
        req = urllib.request.Request(base + path, data=json.dumps(data).encode() if data else None,
                                     headers=headers, method=method)
        with opener.open(req, timeout=225) as response:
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
        if region['code'] not in ('US', 'GB', 'DE', 'ES', 'JP'):
            continue
        code = region['code']
        configured = region['enabled']
        session = None
        try:
            session = request('/api/sessions', {'url': 'https://example.com', 'region': code})
            routing = session['routing']
            if (not configured or session['mode'] != 'webshare' or routing['status'] != 'verified'
                    or routing.get('observed_region') != code or not routing.get('observed_ip')
                    or not routing.get('proxy_configured') or routing.get('verified_by') != 'chromium'):
                raise ValueError('Session returned inconsistent routing metadata.')
            print(f'{code}: ROUTING PASS — Chromium started; rendered display check still required; '
                  f'IP {routing["observed_ip"]}, country {routing["observed_region"]}', flush=True)
        except urllib.error.HTTPError as error:
            if not configured and error.code == 503:
                body = json.load(error)
                detail = body.get('error', {})
                if detail.get('code') != 'PROXY_CONFIGURATION_ERROR' or 'not configured' not in detail.get('message', ''):
                    raise ValueError('Missing route did not fail closed.')
                print(f'{code}: UNCONFIGURED — HTTP 503, no local fallback', flush=True)
                failures += 1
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
    if not any(r['enabled'] for r in regions['regions'] if r['code'] in ('US', 'GB', 'DE', 'ES', 'JP')):
        raise ValueError('No configured country was tested.')
    return 1 if failures else 0


if __name__ == '__main__':
    try:
        sys.exit(main())
    except (ValueError, OSError, KeyError):
        print('Live check failed; verify server mode and local setup. No credentials were printed.', file=sys.stderr)
        sys.exit(1)
