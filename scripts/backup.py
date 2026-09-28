#!/usr/bin/env python3
"""Commit this project's saved changes and push to its configured backup remote."""

import datetime
import fcntl
import os
from pathlib import Path
import re
import subprocess
import sys


ROOT = Path(__file__).resolve().parents[1]
ENV = {**os.environ, "GIT_TERMINAL_PROMPT": "0", "GH_PROMPT_DISABLED": "1"}
SECRETS = (
    rb"-----BEGIN (?:[A-Z]+ )*PRIVATE KEY-----",
    rb"gh[pousr]_[A-Za-z0-9]{30,}",
    rb"github_pat_[A-Za-z0-9_]{40,}",
    rb"AKIA[0-9A-Z]{16}",
)


def git(*args, check=True):
    return subprocess.run(
        ["git", *args], cwd=ROOT, env=ENV, check=check,
        stdout=subprocess.PIPE, stderr=subprocess.PIPE, timeout=90,
    )


def value(*args):
    return git(*args).stdout.decode().strip()


def backup():
    git_dir = Path(value("rev-parse", "--absolute-git-dir"))
    with (git_dir / "backup.lock").open("a") as lock:
        try:
            fcntl.flock(lock, fcntl.LOCK_EX | fcntl.LOCK_NB)
        except BlockingIOError:
            print("Another backup is running; skipped.")
            return

        expected = git("config", "--get", "backup.expectedRemote", check=False)
        if not expected.stdout.strip():
            raise RuntimeError("GitHub backup is not configured; no files were changed.")
        urls = value("remote", "get-url", "--push", "--all", "origin").splitlines()
        if urls != [expected.stdout.decode().strip()]:
            raise RuntimeError("The backup remote changed; review it before resuming backups.")

        branch = git("symbolic-ref", "--quiet", "--short", "HEAD", check=False)
        if branch.returncode:
            raise RuntimeError("Detached HEAD; switch to a branch before backing up.")
        branch = branch.stdout.decode().strip()
        for state in ("MERGE_HEAD", "CHERRY_PICK_HEAD", "REVERT_HEAD", "rebase-merge", "rebase-apply", "sequencer", "index.lock"):
            state_path = Path(value("rev-parse", "--git-path", state))
            if not state_path.is_absolute():
                state_path = ROOT / state_path
            if state_path.exists():
                raise RuntimeError("A Git operation is in progress; backup paused.")
        if git("ls-files", "--unmerged").stdout:
            raise RuntimeError("Resolve merge conflicts before backing up.")
        if git("diff", "--cached", "--quiet", check=False).returncode:
            raise RuntimeError("Changes are staged for a manual commit; commit or unstage them first.")

        ignored = git("ls-files", "--cached", "--ignored", "--exclude-standard").stdout
        if ignored:
            raise RuntimeError("Tracked files match .gitignore; review them before backing up.")
        names = git("ls-files", "--cached", "--others", "--exclude-standard", "-z").stdout.split(b"\0")
        for name in names:
            if not name:
                continue
            path = ROOT / os.fsdecode(name)
            if path.is_symlink() or not path.is_file():
                continue
            if path.stat().st_size > 50 * 1024 * 1024:
                raise RuntimeError(f"File larger than 50 MiB needs review: {os.fsdecode(name)!r}")
            contents = path.read_bytes()
            if any(re.search(pattern, contents) for pattern in SECRETS):
                raise RuntimeError(f"Possible credential needs review: {os.fsdecode(name)!r}")

        git("add", "--all", "--", ".")
        if git("diff", "--cached", "--quiet", check=False).returncode:
            stamp = datetime.datetime.now(datetime.timezone.utc).strftime("%Y-%m-%d %H:%M UTC")
            git("commit", "-m", f"Backup saved work: {stamp}")
            print("Saved a local backup commit.", flush=True)
        # A failed push leaves the local commit intact for the next retry.
        # Never pull, merge, or force-push automatically.
        git("push", "--", "origin", f"HEAD:refs/heads/{branch}")
        local = value("rev-parse", "HEAD")
        remote = value("ls-remote", "--refs", "origin", f"refs/heads/{branch}")
        if not remote or remote.split()[0] != local:
            raise RuntimeError("Could not verify the pushed commit on the remote.")
        stamp = datetime.datetime.now(datetime.timezone.utc).isoformat()
        (git_dir / "backup-last-success").write_text(f"{stamp} {branch} {local}\n")
        print(f"Backup verified: {branch} at {local[:12]}")


if __name__ == "__main__":
    try:
        backup()
    except (RuntimeError, OSError, subprocess.SubprocessError) as error:
        if isinstance(error, subprocess.CalledProcessError):
            # Git's output may include credentials from a misconfigured remote.
            message = f"Git {error.cmd[1]} failed (exit {error.returncode}); check GitHub access and branch history."
        elif isinstance(error, subprocess.TimeoutExpired):
            message = "Git timed out; local commits remain available for the next retry."
        else:
            message = str(error)
        print(f"Backup stopped: {message}", file=sys.stderr)
        sys.exit(1)
