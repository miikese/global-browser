import os
from pathlib import Path
import unittest
from unittest.mock import patch

from webshare_env import runtime_environment


class RuntimeEnvironmentTests(unittest.TestCase):
    def test_startup_requires_explicit_routing_configuration(self):
        with patch('webshare_env.environment', return_value={}):
            with self.assertRaisesRegex(ValueError, 'PROXY_CONFIGURATION_ERROR'):
                runtime_environment(require_routing=True)

    def test_explicit_local_preview_is_allowed(self):
        with patch('webshare_env.environment', return_value={'ROUTING_MODE': 'local'}):
            self.assertEqual(runtime_environment(require_routing=True)['ROUTING_MODE'], 'local')

    def test_exported_settings_override_env_file(self):
        with patch('webshare_env.read_env', return_value={'ROUTING_MODE': 'webshare', 'WEBSHARE_PASSWORD': 'fixture-secret'}), patch.dict(os.environ, {'ROUTING_MODE': 'local'}, clear=True):
            values = runtime_environment(require_routing=True)
        self.assertEqual(values['ROUTING_MODE'], 'local')
        self.assertEqual(values['WEBSHARE_PASSWORD'], 'fixture-secret')

    def test_foreground_and_service_share_browser_and_configuration(self):
        fixture = {'BROWSER_PATH': '/usr/bin/google-chrome', 'ROUTING_MODE': 'webshare',
                   'WEBSHARE_PASSWORD': 'fixture-only', 'ACCOUNT_DATA_DIR': '/private/data'}
        with patch('webshare_env.environment', return_value=fixture.copy()):
            foreground = runtime_environment()
            service = runtime_environment(service=True)
        self.assertEqual(service.pop('GLOBAL_BROWSER_SERVICE'), '1')
        self.assertEqual(foreground, service)
        self.assertEqual(foreground['BROWSER_PATH'], fixture['BROWSER_PATH'])

    def test_detected_chrome_path_is_same_in_both_modes(self):
        with patch('webshare_env.environment', return_value={}), patch.object(Path, 'is_file', return_value=True):
            self.assertEqual(runtime_environment()['BROWSER_PATH'], '/usr/bin/google-chrome')
            self.assertEqual(runtime_environment(service=True)['BROWSER_PATH'], '/usr/bin/google-chrome')

    def test_configured_arm_browser_is_preserved(self):
        with patch('webshare_env.environment', return_value={'BROWSER_PATH': '/usr/lib/chromium/chromium'}), patch.object(Path, 'is_file', return_value=True):
            self.assertEqual(runtime_environment(service=True)['BROWSER_PATH'], '/usr/lib/chromium/chromium')


if __name__ == '__main__':
    unittest.main()
