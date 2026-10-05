#!/usr/bin/env python3
"""Live HTTP checks. Start a separate short-timeout server for --timeout-check."""
import argparse
import json
import time
import urllib.error
import urllib.request
from webshare_env import authenticated_opener

parser = argparse.ArgumentParser()
parser.add_argument('base', nargs='?', default='http://127.0.0.1:8080')
parser.add_argument('--timeout-check', action='store_true')
args = parser.parse_args()
opener = authenticated_opener(args.base)


def request(path, data=None, token=None, method=None):
    if data is not None:
        time.sleep(2.1)
    headers = {'Content-Type': 'application/json'}
    if token:
        headers['Authorization'] = 'Bearer ' + token
    req = urllib.request.Request(args.base + path, data=json.dumps(data).encode() if data else None,
                                 headers=headers, method=method)
    with opener.open(req, timeout=225) as response:
        body = response.read()
        return response.status, json.loads(body) if body and path.startswith('/api/') else body


for path in ['/api/health', '/api/regions', '/']:
    status, body = request(path)
    assert status == 200, path
    if path == '/api/regions':
        assert {'US', 'GB', 'DE', 'ES', 'JP'} == {r['code'] for r in body['regions'] if r['enabled']}
    print('PASS', path)
for url in ['http://127.0.0.1', 'http://localhost', 'http://169.254.169.254',
            'http://10.0.0.1', 'http://192.168.1.1', 'http://172.16.0.1',
            'http://[::1]', 'http://[fd00::1]', 'file:///etc/passwd', 'not-a-url']:
    try:
        request('/api/sessions', {'url': url, 'region': 'US'})
        raise AssertionError('unsafe URL accepted')
    except urllib.error.HTTPError as error:
        assert error.code == 400
    print('PASS rejected', url)
for region in ['US', 'JP']:
    status, session = request('/api/sessions', {'url': 'https://example.com', 'region': region})
    assert status == 201 and session['region'] == region
    try:
        assert session['status'] == 'ready' and session['routing']['status'] == 'local'
    finally:
        status, _ = request('/api/sessions/' + session['id'], token=session['access_token'], method='DELETE')
        assert status == 204
    print('PASS real session create/delete', region)
if args.timeout_check:
    _, session = request('/api/sessions', {'url': 'https://example.com', 'region': 'US'})
    try:
        for _ in range(25):
            time.sleep(1)
            try:
                request('/api/sessions/' + session['id'], token=session['access_token'])
            except urllib.error.HTTPError as error:
                assert error.code == 404
                print('PASS abandoned session cleanup')
                break
        else:
            raise AssertionError('session did not close; configure DISCONNECT_TIMEOUT=6s')
    finally:
        try:
            request('/api/sessions/' + session['id'], token=session['access_token'], method='DELETE')
        except urllib.error.HTTPError as error:
            if error.code != 404:
                raise
