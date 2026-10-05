import contextlib
import io
import json
import secrets
import unittest
from unittest.mock import patch

import create_owner


class OwnerSetupTests(unittest.TestCase):
    def test_noninteractive_input_fails_before_credentials_or_process(self):
        with patch('create_owner.sys.stdin.isatty', return_value=False), \
             patch('create_owner.subprocess.run') as run, \
             patch('create_owner.getpass.getpass') as prompt:
            with self.assertRaises(ValueError):
                create_owner.main()
            run.assert_not_called()
            prompt.assert_not_called()

    def test_password_is_only_sent_on_stdin(self):
        password = secrets.token_urlsafe(5)[:6]
        output = io.StringIO()
        output.isatty = lambda: True

        def run(command, **kwargs):
            self.assertEqual(command, ['go', 'run', './cmd/owner'])
            self.assertNotIn(password, ' '.join(command))
            self.assertNotIn(password, kwargs['env'].values())
            payload = json.loads(kwargs['input'])
            self.assertEqual(payload['email'], 'emmanlemichel2019@gmail.com')
            self.assertTrue(payload['password'] == password, 'password stdin mismatch')
            return type('Result', (), {'returncode': 0})()

        with patch('create_owner.sys.stdin.isatty', return_value=True), \
             patch('create_owner.sys.stdout.isatty', return_value=True), \
             patch('create_owner.sys.argv', ['create_owner.py']), \
             patch('builtins.input', return_value=''), \
             patch('create_owner.getpass.getpass', side_effect=[password, password]), \
             patch('create_owner.environment', return_value={}), \
             patch('create_owner.subprocess.run', side_effect=run), \
             contextlib.redirect_stdout(output), contextlib.redirect_stderr(output):
            self.assertEqual(create_owner.main(), 0)
        self.assertNotIn(password, output.getvalue())

    def test_invalid_or_mismatched_password_does_not_run_helper(self):
        password = secrets.token_urlsafe(24)
        short_password = secrets.token_urlsafe(5)[:5]
        for inputs in [(password, secrets.token_urlsafe(24)), ('', ''),
                       (short_password, short_password), ('é' * 37, 'é' * 37)]:
            with patch('create_owner.sys.stdin.isatty', return_value=True), \
                 patch('create_owner.sys.stdout.isatty', return_value=True), \
                 patch('create_owner.sys.argv', ['create_owner.py']), \
                 patch('builtins.input', return_value=''), \
                 patch('create_owner.getpass.getpass', side_effect=inputs), \
                 patch('create_owner.subprocess.run') as run:
                with self.assertRaises(ValueError):
                    create_owner.main()
                run.assert_not_called()


if __name__ == '__main__':
    unittest.main()
