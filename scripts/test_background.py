import json
from pathlib import Path
import tempfile
import unittest
from unittest.mock import patch

from background import running, write_state


class BackgroundIdentityTests(unittest.TestCase):
    def test_reused_pid_is_not_treated_as_our_process(self):
        with tempfile.TemporaryDirectory() as name:
            path = Path(name) / 'background.json'
            write_state(path, {'pid': 1234, 'start': 'original'})
            with patch('background.process_identity', return_value={'pid': 1234, 'start': 'reused'}):
                self.assertIsNone(running(path))
            with patch('background.process_identity', return_value={'pid': 1234, 'start': 'original'}):
                self.assertEqual(running(path)['pid'], 1234)
            self.assertEqual(path.stat().st_mode & 0o777, 0o600)

    def test_state_symlink_is_rejected(self):
        with tempfile.TemporaryDirectory() as name:
            target = Path(name) / 'target'
            target.write_text('{}')
            path = Path(name) / 'background.json'
            path.symlink_to(target)
            with self.assertRaises(ValueError):
                running(path)

    def test_untrusted_or_malformed_pid_is_not_used(self):
        with tempfile.TemporaryDirectory() as name:
            path = Path(name) / 'background.json'
            for value in ({'pid': 1}, {'pid': '1234'}, {'pid': True}, [], 'malformed'):
                path.write_text(json.dumps(value))
                self.assertIsNone(running(path))


if __name__ == '__main__':
    unittest.main()
