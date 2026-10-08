#!/usr/bin/env python3
"""Unprivileged background supervision without changing the host security policy."""
import fcntl
import json
import os
from pathlib import Path
import signal
import subprocess
import sys
import tempfile
import time
import sqlite3

from webshare_env import ROOT, runtime_environment
from local_common import configured_environment, server_health, startup_preflight


def process_identity(pid):
    try:
        process = Path('/proc') / str(pid)
        if process.stat().st_uid != os.getuid():
            return None
        fields = (process / 'stat').read_text().rsplit(')', 1)[1].split()
        if fields[0] == 'Z':
            return None
        executable = str((process / 'exe').resolve()).removesuffix(' (deleted)')
        if executable != str(ROOT / 'bin/server'):
            return None
        return {'pid': pid, 'start': fields[19]}
    except (OSError, ValueError, IndexError):
        return None


def running(path):
    if path.is_symlink():
        raise ValueError('The background state must not be a symbolic link.')
    if not path.exists():
        return None
    try:
        saved = json.loads(path.read_text())
        pid = saved.get('pid')
        if type(pid) is not int or pid <= 1:
            return None
        current = process_identity(pid)
        return current if current and current.get('start') == saved.get('start') else None
    except (OSError, ValueError, TypeError, AttributeError):
        return None


def write_state(path, identity):
    fd, temporary = tempfile.mkstemp(prefix='.background-', dir=path.parent)
    try:
        with os.fdopen(fd, 'w') as output:
            json.dump(identity, output)
            output.flush()
            os.fsync(output.fileno())
        os.replace(temporary, path)
    finally:
        if Path(temporary).exists():
            Path(temporary).unlink()


def stop(path):
    identity = running(path)
    if not identity:
        path.unlink(missing_ok=True)
        print('Global Browser is stopped.')
        return
    # Bind the signal to this process incarnation, closing the final PID-reuse
    # race between reading /proc and sending a signal.
    descriptor = os.pidfd_open(identity['pid'])
    try:
        if process_identity(identity['pid']) != identity:
            raise ValueError('Process identity changed; no shutdown signal was sent.')
        signal.pidfd_send_signal(descriptor, signal.SIGTERM)
    finally:
        os.close(descriptor)
    deadline = time.monotonic() + 75
    while running(path) and time.monotonic() < deadline:
        time.sleep(.1)
    if running(path):
        raise ValueError('Shutdown is still in progress. Inspect the private runtime log; no forceful termination was used.')
    path.unlink(missing_ok=True)
    print('Global Browser stopped; sessions and temporary profiles were cleaned up.')


def start(path, values):
    if running(path):
        print('Global Browser is already running.')
        return
    startup_preflight(values)
    # A detached process inherits the caller's already permitted AppArmor
    # execution context; no profile transition, sudo or sandbox fallback occurs.
    subprocess.run(['go', 'build', '-trimpath', '-o', 'bin/server', './cmd/server'], cwd=ROOT, env=values, check=True)
    log = path.with_suffix('.log')
    flags = os.O_WRONLY | os.O_APPEND | os.O_CREAT | os.O_NOFOLLOW
    fd = os.open(log, flags, 0o600)
    os.fchmod(fd, 0o600)
    with os.fdopen(fd, 'ab') as output:
        child = subprocess.Popen([str(ROOT / 'bin/server')], cwd=ROOT, env=values,
                                 stdin=subprocess.DEVNULL, stdout=output, stderr=output,
                                 start_new_session=True, close_fds=True)
    identity = process_identity(child.pid)
    if identity is None:
        child.wait(timeout=5)
        raise ValueError('Server startup failed. Inspect the private background log.')
    try:
        write_state(path, identity)
        deadline = time.monotonic() + 20
        while child.poll() is None and not server_health(values) and time.monotonic() < deadline:
            time.sleep(.2)
        if child.poll() is not None or not server_health(values):
            path.unlink(missing_ok=True)
            raise ValueError('Server startup failed. Inspect the private background log.')
    except BaseException:
        if child.poll() is None:
            child.terminate()
            child.wait(timeout=75)
        raise
    print('Global Browser is running in the background as your normal user.')
    print('Private runtime log:', log)


def main():
    if len(sys.argv) != 2 or sys.argv[1] not in ('start', 'stop', 'restart', 'status'):
        raise ValueError('Usage: ./scripts/background.sh start|stop|restart|status')
    values = runtime_environment(service=True, require_routing=sys.argv[1] in ('start', 'restart'))
    if sys.argv[1] in ('start', 'restart'):
        values = configured_environment()
        values['GLOBAL_BROWSER_SERVICE'] = '1'
    base = values.get('XDG_RUNTIME_DIR') or str(Path.home() / '.cache')
    directory = Path(base) / 'global-browser'
    if directory.is_symlink():
        raise ValueError('The background runtime directory must not be a symbolic link.')
    directory.mkdir(parents=True, mode=0o700, exist_ok=True)
    if directory.stat().st_uid != os.getuid():
        raise ValueError('The background runtime directory must belong to your user.')
    directory.chmod(0o700)
    lock = directory / 'background.lock'
    fd = os.open(lock, os.O_RDWR | os.O_CREAT | os.O_NOFOLLOW, 0o600)
    with os.fdopen(fd, 'r+') as locked:
        fcntl.flock(locked, fcntl.LOCK_EX)
        path = directory / 'background.json'
        action = sys.argv[1]
        if action == 'status':
            print('Global Browser is running.' if running(path) else 'Global Browser is stopped.')
        elif action == 'stop':
            stop(path)
        else:
            if action == 'restart':
                stop(path)
            start(path, values)


if __name__ == '__main__':
    try:
        main()
    except ValueError as error:
        print(str(error), file=sys.stderr)
        sys.exit(1)
    except (OSError, sqlite3.Error, subprocess.SubprocessError):
        print('Background action failed. Check runtime ownership, configuration and the private log. No host security settings were changed.', file=sys.stderr)
        sys.exit(1)
