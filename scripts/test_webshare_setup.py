import io
import os
from pathlib import Path
import shlex
import subprocess
import tempfile
import unittest
from unittest.mock import patch

from webshare_env import read_env, update_env, valid_proxy
from test_proxy import main, probe


class ProxyVerificationTests(unittest.TestCase):
    def setUp(self):
        self.env = {'US_PROXY_SERVER': 'http://proxy.example.com:8080',
                    'WEBSHARE_USERNAME': 'fixture-user', 'WEBSHARE_PASSWORD': 'fixture-password',
                    'ROUTING_VERIFY_URL': 'https://primary.example.com/json/'}
        self.fallback_body = ('{"ip":"198.23.243.226","success":true,'
                              '"country":"United States","country_code":"US"}')

    def run_probe(self, responses, env=None):
        env = self.env if env is None else env
        calls = []

        def fake_run(arguments, **kwargs):
            self.assertEqual(arguments, ['curl', '--disable', '--config', '-'])
            self.assertNotIn(env['WEBSHARE_PASSWORD'], ' '.join(arguments))
            options = {}
            for line in kwargs['input'].splitlines():
                if ' = ' in line:
                    name, value = line.split(' = ', 1)
                    options[name] = shlex.split(value)[0]
            self.assertEqual(options['proxy'], env['US_PROXY_SERVER'])
            self.assertEqual(options['proxy-user'], env['WEBSHARE_USERNAME'] + ':' + env['WEBSHARE_PASSWORD'])
            self.assertIn('proxytunnel', kwargs['input'].splitlines())
            calls.append(options['url'])
            reply = responses[len(calls) - 1]
            if isinstance(reply, Exception):
                raise reply
            codes, body, exit_code = reply
            Path(options['output']).write_text(body)
            return subprocess.CompletedProcess(arguments, exit_code, stdout=codes, stderr='')

        with patch('test_proxy.subprocess.run', side_effect=fake_run):
            result = probe('US', env)
        return result, calls

    def test_primary_success_does_not_use_fallback(self):
        result, calls = self.run_probe([('200 200', self.fallback_body, 0)])
        self.assertEqual(result['Status'], 'VERIFIED')
        self.assertEqual(result['Observed IP'], '198.23.243.226')
        self.assertEqual(result['Observed Country'], 'US')
        self.assertEqual(calls, [self.env['ROUTING_VERIFY_URL']])

    def test_temporary_failures_use_same_proxy_and_ipwhois_fallback(self):
        responses = [
            ('200 429', '', 0), ('200 500', '', 0), ('200 503', '', 0), ('200 599', '', 0),
            ('200 000', '', 28), ('200 200', '', 63),
            subprocess.TimeoutExpired(['curl'], 35),
            ('200 200', 'broken', 0), ('200 200', '[]', 0),
            ('200 200', '{"success":false}', 0),
            ('200 200', '{"ip":"garbage","country_code":"US"}', 0),
            ('200 200', '{"ip":"198.23.243.226","country":"United States"}', 0),
            ('200 200', self.fallback_body + ' {}', 0),
            ('200 200', self.fallback_body.replace('true', 'false'), 0),
            ('200 200', self.fallback_body.replace('true', '"true"'), 0),
            ('200 200', self.fallback_body.replace('true', 'null'), 0),
        ]
        for response in responses:
            with self.subTest(response=response):
                result, calls = self.run_probe([response, ('200 200', self.fallback_body, 0)])
                self.assertEqual(result['Status'], 'VERIFIED')
                self.assertEqual(calls, [self.env['ROUTING_VERIFY_URL'], 'https://ipwho.is/'])

    def test_permanent_failures_and_mismatches_do_not_use_fallback(self):
        responses = [
            (('407 000', '', 56), 'AUTH_FAILED'),
            (('200 407', '', 0), 'CONNECTION_FAILED'),
            (('200 403', '', 0), 'CONNECTION_FAILED'),
            (('200 302', '', 0), 'CONNECTION_FAILED'),
            (('000 000', '', 7), 'CONNECTION_FAILED'),
            (('200 200', '{"ip":"127.0.0.1","country_code":"US"}', 0), 'CONNECTION_FAILED'),
            (('200 200', self.fallback_body.replace('"US"', '"GB"'), 0), 'MISMATCH'),
        ]
        for response, status in responses:
            with self.subTest(response=response):
                result, calls = self.run_probe([response])
                self.assertEqual(result['Status'], status)
                self.assertEqual(calls, [self.env['ROUTING_VERIFY_URL']])

    def test_failed_fallback_never_verifies(self):
        for reply, status in [
            (('200 429', '', 0), 'CONNECTION_FAILED'),
            (('200 200', '{"success":false}', 0), 'CONNECTION_FAILED'),
            (('200 200', self.fallback_body.replace('true', 'false'), 0), 'CONNECTION_FAILED'),
            (('200 200', self.fallback_body.replace('"US"', '"GB"'), 0), 'MISMATCH'),
            (('407 000', '', 56), 'AUTH_FAILED'),
        ]:
            with self.subTest(reply=reply):
                result, calls = self.run_probe([('200 429', '', 0), reply])
                self.assertEqual(result['Status'], status)
                self.assertEqual(len(calls), 2)

    def test_configured_fallback_is_honored(self):
        env = {**self.env, 'ROUTING_VERIFY_FALLBACK_URL': 'https://ipwho.is/?fields=ip,country_code,success'}
        result, calls = self.run_probe([('200 429', '', 0), ('200 200', self.fallback_body, 0)], env)
        self.assertEqual(result['Status'], 'VERIFIED')
        self.assertEqual(calls, [env['ROUTING_VERIFY_URL'], env['ROUTING_VERIFY_FALLBACK_URL']])

    def test_invalid_fallback_is_never_requested(self):
        env = {**self.env, 'ROUTING_VERIFY_FALLBACK_URL': 'http://ipwho.is/'}
        result, calls = self.run_probe([('200 429', '', 0)], env)
        self.assertEqual(result['Status'], 'CONNECTION_FAILED')
        self.assertEqual(calls, [env['ROUTING_VERIFY_URL']])

    def test_main_reports_only_the_five_regions_without_secrets(self):
        output = io.StringIO()

        def fake_probe(region, env):
            return {'Region': region, 'Observed IP': '8.8.8.8',
                    'Observed Country': region, 'Status': 'VERIFIED'}

        with patch.dict(os.environ, {'REGION': ''}), patch('test_proxy.environment', return_value=self.env), \
                patch('test_proxy.probe', side_effect=fake_probe) as mocked, patch('sys.stdout', output):
            self.assertEqual(main(), 0)
        self.assertEqual([call.args[0] for call in mocked.call_args_list], ['US', 'GB', 'DE', 'ES', 'JP'])
        self.assertTrue(output.getvalue().startswith('Region | Observed IP | Observed Country | Status\n'))
        for value in (self.env['WEBSHARE_PASSWORD'], self.env['WEBSHARE_USERNAME'], self.env['US_PROXY_SERVER']):
            self.assertNotIn(value, output.getvalue())


class SetupTests(unittest.TestCase):
    def test_preserves_settings_and_quotes_password_as_data(self):
        with tempfile.TemporaryDirectory() as directory:
            path = Path(directory) / '.env'
            path.write_text('# Keep this comment\nSESSION_TIMEOUT=15m\nROUTING_MODE=local\nROUTING_MODE=local\n')
            password = "test ' $(touch /tmp/never-run) `literal` $dollar # value"
            update_env({'ROUTING_MODE': 'webshare', 'WEBSHARE_PASSWORD': password}, path)
            values = read_env(path)
            self.assertEqual(values['WEBSHARE_PASSWORD'], password)
            self.assertEqual(values['SESSION_TIMEOUT'], '15m')
            self.assertEqual(values['ROUTING_MODE'], 'webshare')
            self.assertEqual(path.stat().st_mode & 0o777, 0o600)
            self.assertEqual(path.read_text().count('ROUTING_MODE='), 1)
            self.assertIn('# Keep this comment', path.read_text())

    def test_symlink_rejected(self):
        with tempfile.TemporaryDirectory() as directory:
            target = Path(directory) / 'target'
            target.write_text('ROUTING_MODE=local\n')
            path = Path(directory) / '.env'
            path.symlink_to(target)
            with self.assertRaises(ValueError):
                update_env({'ROUTING_MODE': 'webshare'}, path)
            self.assertEqual(target.read_text(), 'ROUTING_MODE=local\n')

    def test_proxy_syntax(self):
        for value in ['http://191.96.254.138:6185', 'https://proxy.example.com:443', 'http://[2001:4860:4860::8888]:8080']:
            self.assertTrue(valid_proxy(value))
        for value in ['http://191.96.254.138:6185/', 'http://191.96.254.138:6185/path',
                      'http://user:pass@191.96.254.138:6185', 'not-a-url', 'http://proxy:0',
                      'http://proxy:65536', 'http://proxy:80?', 'http://proxy:80#', 'http://CURRENT_IP:80']:
            self.assertFalse(valid_proxy(value), value)

    def test_probe_states_and_secret_stays_out_of_arguments(self):
        env = {'JP_PROXY_SERVER': 'http://proxy.example.com:8080',
               'WEBSHARE_USERNAME': 'fixture-user', 'WEBSHARE_PASSWORD': 'fixture-password'}
        self.assertEqual(probe('US', env)['Status'], 'UNCONFIGURED')
        for code, body, status in [
            ('407 000', '', 'AUTH_FAILED'), ('000 000', '', 'CONNECTION_FAILED'),
            ('200 200', '{"ip":"8.8.8.8","country_code":"JP"}', 'VERIFIED'),
            ('200 200', '{"ip":"8.8.8.8","country_code":"US"}', 'MISMATCH'),
            ('200 200', '{"ip":"127.0.0.1","country_code":"JP"}', 'CONNECTION_FAILED'),
            ('200 302', '', 'CONNECTION_FAILED'),
        ]:
            def fake_run(arguments, **kwargs):
                self.assertEqual(arguments, ['curl', '--disable', '--config', '-'])
                self.assertNotIn(env['WEBSHARE_PASSWORD'], ' '.join(arguments))
                config = kwargs['input']
                import shlex
                output = next(line for line in config.splitlines() if line.startswith('output = '))
                Path(shlex.split(output)[2]).write_text(body)
                return type('Result', (), {'stdout': code, 'returncode': 0})()
            with patch('test_proxy.subprocess.run', side_effect=fake_run):
                self.assertEqual(probe('JP', env)['Status'], status)


if __name__ == '__main__':
    unittest.main()
