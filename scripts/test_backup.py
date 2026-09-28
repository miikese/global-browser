"""Exercise backups against disposable Git repositories; no GitHub account needed."""

from pathlib import Path
import shutil
import subprocess
import sys
import tempfile
import unittest


SCRIPT = Path(__file__).with_name("backup.py")


class BackupTests(unittest.TestCase):
    def setUp(self):
        self.temp = tempfile.TemporaryDirectory(prefix="global-browser-backup-test-")
        self.addCleanup(self.temp.cleanup)
        self.base = Path(self.temp.name)
        self.repo = self.base / "project"
        self.repo.mkdir()
        self.remote = self.base / "remote.git"
        self.git("init", "-b", "main")
        self.git("config", "user.name", "Backup Test")
        self.git("config", "user.email", "backup-test@example.invalid")
        self.git("config", "commit.gpgsign", "false")
        self.git("config", "core.hooksPath", "/dev/null")
        (self.repo / "scripts").mkdir()
        shutil.copy2(SCRIPT, self.repo / "scripts" / "backup.py")
        (self.repo / ".gitignore").write_text(".env\n*.key\n")
        (self.repo / "work.txt").write_text("original\n")
        self.git("add", ".")
        self.git("commit", "-m", "Initial")
        self.git("init", "--bare", str(self.remote))
        self.git("remote", "add", "origin", str(self.remote))
        self.git("config", "backup.expectedRemote", str(self.remote))

    def git(self, *args):
        return subprocess.check_output(["git", *args], cwd=self.repo, stderr=subprocess.DEVNULL).decode().strip()

    def run_backup(self, succeeds=True):
        result = subprocess.run([sys.executable, "scripts/backup.py"], cwd=self.repo, capture_output=True, text=True)
        if succeeds:
            self.assertEqual(result.returncode, 0, result.stderr)
        else:
            self.assertNotEqual(result.returncode, 0)
        return result

    def remote_head(self):
        return self.git("ls-remote", "origin", "refs/heads/main").split()[0]

    def test_push_changes_deletions_and_ignore_secrets_without_empty_commits(self):
        self.run_backup()
        original = self.remote_head()
        self.run_backup()
        self.assertEqual(original, self.remote_head())
        (self.repo / "work.txt").unlink()
        (self.repo / "new.txt").write_text("saved work\n")
        (self.repo / ".env").write_text("PASSWORD=private\n")
        self.run_backup()
        self.assertNotEqual(original, self.remote_head())
        self.assertEqual(self.git("rev-parse", "HEAD"), self.remote_head())
        files = self.git("ls-tree", "--name-only", "HEAD").splitlines()
        self.assertIn("new.txt", files)
        self.assertNotIn("work.txt", files)
        self.assertNotIn(".env", files)
        self.assertTrue((self.repo / ".git" / "backup-last-success").exists())

    def test_failed_push_keeps_commit_and_retries(self):
        self.run_backup()
        offline = self.base / "offline.git"
        self.remote.rename(offline)
        (self.repo / "work.txt").write_text("saved while offline\n")
        self.run_backup(succeeds=False)
        saved = self.git("rev-parse", "HEAD")
        self.assertEqual(self.git("status", "--porcelain"), "")
        offline.rename(self.remote)
        self.run_backup()
        self.assertEqual(saved, self.remote_head())

    def test_staged_changes_are_preserved(self):
        original = self.git("rev-parse", "HEAD")
        (self.repo / "work.txt").write_text("manual commit in preparation\n")
        self.git("add", "work.txt")
        staged = self.git("diff", "--cached")
        self.assertIn("staged", self.run_backup(succeeds=False).stderr)
        self.assertEqual(staged, self.git("diff", "--cached"))
        self.assertEqual(original, self.git("rev-parse", "HEAD"))

    def test_changed_remote_is_rejected(self):
        self.git("remote", "set-url", "origin", str(self.base / "wrong.git"))
        self.assertIn("remote changed", self.run_backup(succeeds=False).stderr)

    def test_recognizable_credentials_are_not_committed_or_logged(self):
        secret = "ghp_" + "a" * 36
        (self.repo / "accidental.txt").write_text(secret)
        original = self.git("rev-parse", "HEAD")
        result = self.run_backup(succeeds=False)
        self.assertIn("Possible credential", result.stderr)
        self.assertNotIn(secret, result.stderr + result.stdout)
        self.assertEqual(original, self.git("rev-parse", "HEAD"))

    def test_diverged_remote_is_not_overwritten(self):
        self.run_backup()
        other = self.base / "other"
        self.git("clone", "--branch", "main", str(self.remote), str(other))
        subprocess.run(["git", "-C", str(other), "config", "user.name", "Other"], check=True)
        subprocess.run(["git", "-C", str(other), "config", "user.email", "other@example.invalid"], check=True)
        (other / "other.txt").write_text("work from another computer\n")
        subprocess.run(["git", "-C", str(other), "add", "."], check=True)
        subprocess.run(["git", "-C", str(other), "-c", "commit.gpgsign=false", "-c", "core.hooksPath=/dev/null", "commit", "-m", "Other work"], check=True, capture_output=True)
        subprocess.run(["git", "-C", str(other), "push"], check=True, capture_output=True)
        remote = self.remote_head()
        (self.repo / "work.txt").write_text("local changes\n")
        self.run_backup(succeeds=False)
        self.assertEqual(remote, self.remote_head())
        self.assertNotEqual(remote, self.git("rev-parse", "HEAD"))


if __name__ == "__main__":
    unittest.main()
