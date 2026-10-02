import os
from pathlib import Path
import tempfile
import unittest
from unittest.mock import patch

from webshare_env import read_env, update_env, valid_proxy
from test_proxy import probe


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
