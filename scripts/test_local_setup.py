import os
from pathlib import Path
import shutil
import socket
import sqlite3
import subprocess
import tarfile
import tempfile
import unittest
from unittest.mock import patch

from account_backup import backup, restore
from local_common import (ROOT, check_port, database_status, listen_address, private_directory,
                          storage_locks)
from setup_local import ensure_env
from webshare_env import read_env, runtime_environment


class LocalRecoveryTests(unittest.TestCase):
    def setUp(self):
        self.temp = tempfile.TemporaryDirectory()
        self.root = Path(self.temp.name)
        self.directory = private_directory(self.root / 'data', create=True)
        self.database = self.directory / 'global-browser.sqlite'
        db = sqlite3.connect(self.database)
        db.executescript((ROOT / 'internal/accounts/migrations/001_business.sql').read_text())
        db.execute("INSERT INTO users(id,email,password_hash,role,status,auth_version,protected_owner,created_at,updated_at) VALUES('owner','fixture@example.test',?,'SUPER_ADMIN','ENABLED',1,1,'2026-01-01','2026-01-01')", (b'fixture-hash',))
        db.execute("INSERT INTO system_settings(id,value,updated_at) VALUES(1,'preserved','2026-01-01')")
        db.execute("INSERT INTO plans VALUES('plan','Fixture plan','Preserve pricing',30,'MONTHLY',1,50000,1000,4,15,1,'2026-01-01','2026-01-01')")
        db.execute("INSERT INTO subscriptions VALUES('subscription','owner','plan','ACTIVE','2026-01-01','2027-01-01','USD',1000,NULL,'fixture-reference','{}','2026-01-01','2026-01-01')")
        db.execute("INSERT INTO notifications VALUES('notification','owner','fixture','IN_APP','Fixture notice','Preserved notification','2026-01-01',NULL,'fixture-key')")
        db.execute("INSERT INTO admin_audit_logs VALUES('audit','owner','FIXTURE','plan','{}','{}','2026-01-01')")
        db.commit()
        db.close()
        self.database.chmod(0o600)

    def tearDown(self):
        self.temp.cleanup()

    def dump(self, path):
        with sqlite3.connect(path) as db:
            return list(db.iterdump())

    def test_online_wal_backup_restores_every_table_and_owner(self):
        with sqlite3.connect(self.database) as db:
            db.execute('PRAGMA journal_mode=WAL')
            db.execute("UPDATE system_settings SET value='committed WAL state'")
            db.commit()
            original = self.dump(self.database)
            output = backup(self.directory, self.root / 'snapshot.gbbackup')
        destination = self.root / 'restored'
        restore(output, destination)
        self.assertEqual(self.dump(destination / 'global-browser.sqlite'), original)
        self.assertEqual(self.dump(self.database), original)
        self.assertEqual(database_status(destination / 'global-browser.sqlite')['owners'], 1)
        self.assertEqual(output.stat().st_mode & 0o777, 0o700)
        self.assertEqual((output / 'global-browser.sqlite').stat().st_mode & 0o777, 0o600)
        with self.assertRaisesRegex(ValueError, 'empty'):
            restore(output, destination)
        with self.assertRaisesRegex(ValueError, 'already exists'):
            backup(self.directory, output)

    def test_restore_and_startup_lock_checks_preserve_files(self):
        output = backup(self.directory, self.root / 'snapshot.gbbackup')
        target = private_directory(self.root / 'target', create=True)
        with storage_locks(target, create=True):
            with self.assertRaisesRegex(ValueError, 'Database lock conflict'):
                restore(output, target)
            with self.assertRaisesRegex(ValueError, 'server.lock'):
                with storage_locks(target):
                    pass
        self.assertTrue((target / 'server.lock').exists())
        self.assertFalse((target / 'global-browser.sqlite').exists())
        with storage_locks(target):
            pass

    def test_account_writer_blocks_backup_without_partial_snapshot(self):
        with storage_locks(self.directory, create=True, names=('accounts.lock',)):
            with self.assertRaisesRegex(ValueError, 'accounts.lock'):
                backup(self.directory, self.root / 'blocked.gbbackup')
        self.assertFalse((self.root / 'blocked.gbbackup').exists())

    def test_port_conflict_is_distinct_from_database_lock(self):
        with socket.socket() as listener:
            listener.bind(('127.0.0.1', 0))
            listener.listen()
            values = {'LISTEN_ADDR': f'127.0.0.1:{listener.getsockname()[1]}'}
            with self.assertRaisesRegex(ValueError, 'Port conflict'):
                check_port(values)
        check_port(values)

    def test_invalid_address_diagnostics_do_not_echo_private_values(self):
        for setting in ('fixture-private-value', 'fixture-private-value:8080', '127.0.0.1:fixture-private-value'):
            with self.assertRaises(ValueError) as error:
                listen_address({'LISTEN_ADDR': setting})
            self.assertNotIn('fixture-private-value', str(error.exception))

    def test_symlinks_corruption_and_public_files_are_rejected(self):
        original = self.dump(self.database)
        alias = self.root / 'alias'
        alias.symlink_to(self.directory)
        with self.assertRaises(ValueError):
            backup(alias, self.root / 'snapshot.gbbackup')
        self.database.chmod(0o644)
        with self.assertRaises(ValueError):
            backup(self.directory, self.root / 'snapshot.gbbackup')
        self.database.chmod(0o600)
        self.assertEqual(self.dump(self.database), original)
        corrupt = private_directory(self.root / 'corrupt.gbbackup', create=True)
        (corrupt / 'global-browser.sqlite').write_bytes(b'not SQLite')
        (corrupt / 'global-browser.sqlite').chmod(0o600)
        with self.assertRaises(sqlite3.Error):
            restore(corrupt, self.root / 'destination')
        self.assertFalse((self.root / 'destination').exists())

    def test_env_creation_repeated_setup_and_import_never_overwrite(self):
        configuration_root = self.root / 'project'
        configuration_root.mkdir(mode=0o700)
        shutil.copy(ROOT / '.env.example', configuration_root / '.env.example')
        with patch('setup_local.ROOT', configuration_root):
            self.assertTrue(ensure_env())
            env = configuration_root / '.env'
            self.assertEqual(env.stat().st_mode & 0o777, 0o600)
            self.assertFalse(read_env(env)['ROUTING_MODE'])
            env.write_text("ROUTING_MODE=webshare\nWEBSHARE_PASSWORD='fixture-private-value'\n")
            original = env.read_bytes()
            self.assertFalse(ensure_env())
            self.assertEqual(env.read_bytes(), original)
        with patch('account_backup.ROOT', configuration_root):
            output = backup(self.directory, self.root / 'config.gbbackup', include_env=True)
            with self.assertRaisesRegex(ValueError, 'Existing .env preserved'):
                restore(output, self.root / 'import-target', import_env=True)
            env.unlink()  # Only the disposable test configuration.
            restore(output, self.root / 'import-target', import_env=True)
            self.assertEqual(env.read_bytes(), original)
            self.assertEqual(env.stat().st_mode & 0o777, 0o600)

    def test_stale_standard_browser_path_uses_shared_detection(self):
        fixture = {'ROUTING_MODE': 'local', 'BROWSER_PATH': '/usr/bin/google-chrome'}
        with patch('webshare_env.environment', return_value=fixture.copy()), patch.object(Path, 'is_file', return_value=False):
            self.assertEqual(runtime_environment()['BROWSER_PATH'], '')
            self.assertEqual(runtime_environment(service=True)['BROWSER_PATH'], '')


class FreshCloneTests(unittest.TestCase):
    def test_clone_setup_owner_repeat_restart_and_documented_commands(self):
        if not shutil.which('go') or not shutil.which('bwrap'):
            self.skipTest('Full Linux setup integration requires Go and bubblewrap')
        overlays = ['.env.example', '.gitignore', 'README.md', 'RUNNING_RULES.md',
                    'cmd/server/main.go', 'cmd/server/local.go',
                    'scripts/local_common.py', 'scripts/setup_local.py', 'scripts/setup-local.sh',
                    'scripts/doctor.py', 'scripts/doctor.sh', 'scripts/account_backup.py', 'scripts/account-backup.sh',
                    'scripts/run_local.py', 'scripts/run_installed.py', 'scripts/webshare_env.py',
                    'scripts/background.py', 'scripts/configure_webshare.py', 'scripts/install-local-service.sh']
        with tempfile.TemporaryDirectory() as name:
            root = Path(name) / 'global-browser'
            root.mkdir(mode=0o700)
            archive = Path(name) / 'source.tar'
            subprocess.run(['git', 'archive', '--output', str(archive), 'HEAD'], cwd=ROOT, check=True)
            with tarfile.open(archive) as source:
                source.extractall(root, filter='data')
            for name in overlays:
                shutil.copy2(ROOT / name, root / name)
            env = dict(os.environ)
            for key in ('ROUTING_MODE', 'ACCOUNT_DATA_DIR', 'LISTEN_ADDR', 'BROWSER_PATH'):
                env.pop(key, None)

            def run(args, **kwargs):
                return subprocess.run(args, cwd=root, env=env, capture_output=True, text=True, timeout=180, **kwargs)

            missing = run(['./scripts/run-local.sh'])
            self.assertNotEqual(missing.returncode, 0)
            self.assertIn('Missing .env', missing.stderr)
            self.assertFalse((root / 'data').exists())
            setup = run(['./scripts/setup-local.sh', '--non-interactive', '--local', '--skip-owner'])
            self.assertEqual(setup.returncode, 0, setup.stdout + setup.stderr)
            configuration = (root / '.env').read_bytes()
            owner = run(['go', 'run', './cmd/owner'], input='{"email":"fixture-owner@example.test","password":"fixture-owner-password"}')
            self.assertEqual(owner.returncode, 0, owner.stderr)
            database = root / 'data/global-browser.sqlite'
            with sqlite3.connect(database) as db:
                original = list(db.iterdump())
            again = run(['./scripts/setup-local.sh', '--non-interactive'])
            self.assertEqual(again.returncode, 0, again.stdout + again.stderr)
            self.assertEqual((root / '.env').read_bytes(), configuration)
            with sqlite3.connect(database) as db:
                self.assertEqual(list(db.iterdump()), original)
            self.assertIn('existing SUPER_ADMIN preserved', again.stdout)
            for name in ('setup-local.sh', 'run-local.sh', 'doctor.sh', 'configure-webshare.sh', 'test-proxy.sh', 'account-backup.sh', 'install-local-service.sh', 'background.sh'):
                self.assertTrue(os.access(root / 'scripts' / name, os.X_OK), name)
            self.assertIn('(RUNNING_RULES.md)', (root / 'README.md').read_text())
            for letter in 'ABCDEFGHIJKL':
                self.assertIn('## ' + letter + '.', (root / 'RUNNING_RULES.md').read_text())


if __name__ == '__main__':
    unittest.main()
