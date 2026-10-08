"""Read-only local preflight and private filesystem helpers. No process killing."""
from contextlib import contextmanager
import errno
import fcntl
import ipaddress
import json
import os
from pathlib import Path
import platform
import shutil
import socket
import sqlite3
import stat
import subprocess
import urllib.request

from webshare_env import ROOT, runtime_environment


def private_directory(path, create=False):
    path = Path(path).absolute()
    # Reject symlinks in parents too: private data must stay at the named path.
    for item in (path, *path.parents):
        if item.is_symlink():
            raise ValueError('Private storage paths must not contain symbolic links.')
    if create:
        path.mkdir(parents=True, exist_ok=True, mode=0o700)
    info = path.stat()
    if not stat.S_ISDIR(info.st_mode) or info.st_uid != os.getuid():
        raise ValueError('Private storage must be a directory owned by your user.')
    if info.st_mode & 0o077:
        raise ValueError('Private directory permissions must be 0700; review ownership, then chmod 700 the directory.')
    if not os.access(path, os.R_OK | os.W_OK | os.X_OK):
        raise ValueError('Private directory is not readable and writable by your user.')
    return path


def private_file(path):
    info = Path(path).lstat()
    if not stat.S_ISREG(info.st_mode) or info.st_uid != os.getuid() or info.st_mode & 0o077:
        raise ValueError('Private files must be regular, owned by your user, and mode 0600.')


def data_directory(values):
    return (ROOT / (values.get('ACCOUNT_DATA_DIR') or 'data')).absolute()


def configured_environment():
    if not (ROOT / '.env').exists():
        raise ValueError('Missing .env. Run ./scripts/setup-local.sh first.')
    private_file(ROOT / '.env')
    return runtime_environment(require_routing=True)


def dependencies():
    if platform.system() != 'Linux':
        raise ValueError('Browser isolation requires Linux. On macOS/Windows use a Linux VM or Linux host; see RUNNING_RULES.md.')
    if os.getuid() == 0:
        raise ValueError('Run as a normal user; Chromium isolation is not supported as root.')
    for executable, guidance in (
        ('go', 'Install Go 1.26+ for your architecture, or use the official user-owned Go distribution and update PATH.'),
        ('bwrap', 'Ask the host administrator to install bubblewrap (Debian/Ubuntu: bubblewrap; Fedora: bubblewrap).'),
    ):
        if not shutil.which(executable):
            raise ValueError(executable + ' missing. ' + guidance + ' No sudo access is assumed.')


def lock_holder(path):
    """Return a locally verified executable identity, never its argv/environment."""
    try:
        info = Path(path).stat()
        key = f'{os.major(info.st_dev):02x}:{os.minor(info.st_dev):02x}:{info.st_ino}'
        for line in Path('/proc/locks').read_text().splitlines():
            fields = line.split()
            if '->' in fields or key not in fields:
                continue
            pid = int(fields[fields.index(key) - 1])
            process = Path('/proc') / str(pid)
            if process.stat().st_uid != os.getuid():
                continue
            executable = str((process / 'exe').resolve()).removesuffix(' (deleted)')
            cwd = (process / 'cwd').resolve()
            ours = cwd == ROOT and (executable == str(ROOT / 'bin/server') or
                                    ('/go-build' in executable and executable.endswith('/exe/server')) or
                                    ('/.cache/go-build/' in executable and executable.endswith('/server')))
            return f'PID {pid} (' + ('Global Browser in this checkout' if ours else 'unverified lock holder; inspect locally') + ')'
    except (OSError, ValueError, IndexError):
        pass
    return 'holder identity unavailable; inspect with lslocks or lsof locally'


@contextmanager
def storage_locks(directory, create=False, names=('server.lock', 'accounts.lock')):
    """Hold locks without unlinking their inodes, also coordinating with Go."""
    directory = private_directory(directory, create=create)
    descriptors = []
    try:
        for name in names:
            path = directory / name
            if not path.exists() and not path.is_symlink() and not create:
                continue
            fd = os.open(path, os.O_RDWR | os.O_NOFOLLOW | (os.O_CREAT if create else 0), 0o600)
            descriptors.append(fd)
            info = os.fstat(fd)
            if not stat.S_ISREG(info.st_mode) or info.st_uid != os.getuid() or info.st_mode & 0o077:
                raise ValueError('Storage locks must be private regular files owned by your user.')
            try:
                fcntl.flock(fd, fcntl.LOCK_EX | fcntl.LOCK_NB)
            except BlockingIOError:
                raise ValueError(f'Database lock conflict: {name}; {lock_holder(path)}. Use the existing server or stop it gracefully. Never delete lock files.') from None
        yield
    finally:
        for fd in reversed(descriptors):
            os.close(fd)


def database_status(path):
    private_file(path)
    with sqlite3.connect(Path(path).absolute().as_uri() + '?mode=ro', uri=True, timeout=2) as db:
        if db.execute('PRAGMA quick_check').fetchall() != [('ok',)]:
            raise ValueError('Database integrity check failed. Preserve it and restore a verified backup to a new private directory.')
        if db.execute('PRAGMA foreign_key_check').fetchone():
            raise ValueError('Database foreign-key check failed. Preserve it and review a backup.')
        owners = db.execute("SELECT count(*) FROM users WHERE protected_owner=1 AND role='SUPER_ADMIN'").fetchone()[0]
        users = db.execute('SELECT count(*) FROM users').fetchone()[0]
    return {'owners': owners, 'users': users}


def listen_address(values):
    try:
        raw = values.get('LISTEN_ADDR') or '127.0.0.1:' + (values.get('PORT') or '8080')
        host, port = raw.rsplit(':', 1)
        host = host.strip('[]')
        ip = ipaddress.ip_address(host)
        port = int(port)
        if not 1 <= port <= 65535:
            raise ValueError
    except ValueError:
        raise ValueError('LISTEN_ADDR must contain an IP address and a valid port; configuration values are hidden.') from None
    return str(ip), port


def server_health(values):
    host, port = listen_address(values)
    host = '::1' if ':' in host else '127.0.0.1'
    url = f'http://[{host}]:{port}' if ':' in host else f'http://{host}:{port}'
    class NoRedirect(urllib.request.HTTPRedirectHandler):
        def redirect_request(self, *args, **kwargs):
            return None
    opener = urllib.request.build_opener(urllib.request.ProxyHandler({}), NoRedirect())
    try:
        with opener.open(url + '/api/health', timeout=2) as response:
            body = json.loads(response.read(4096))
            return response.status == 200 and isinstance(body, dict) and body.get('status') == 'ok'
    except (OSError, ValueError):
        return False


def check_port(values):
    host, port = listen_address(values)
    with socket.socket(socket.AF_INET6 if ':' in host else socket.AF_INET, socket.SOCK_STREAM) as probe:
        # Go's listener also uses SO_REUSEADDR. Without it, a graceful restart
        # can be falsely blocked by sockets left in TIME_WAIT.
        probe.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1)
        # Match Go's dual-stack wildcard binding on Linux.
        if host == '::':
            probe.setsockopt(socket.IPPROTO_IPV6, socket.IPV6_V6ONLY, 0)
        try:
            probe.bind((host, port))
        except OSError as error:
            if error.errno == errno.EADDRINUSE:
                healthy = server_health(values)
                raise ValueError(f'Port conflict: port {port} is occupied. ' +
                                 ('A healthy application endpoint responds; use the existing server. ' if healthy else '') +
                                 'Inspect ss -ltnp and ./scripts/doctor.sh; stop only a verified Global Browser instance gracefully.') from None
            raise ValueError('Cannot bind configured listen address; check host address and permissions.') from None


def run_check(values, action, binary=None):
    command = [str(binary), action] if binary else ['go', 'run', './cmd/server', action]
    result = subprocess.run(command, cwd=ROOT, env=values, timeout=180, check=False)
    if result.returncode:
        raise ValueError('Preflight failed. Fix the reported check, then retry; see RUNNING_RULES.md.')


def startup_preflight(values, binary=None):
    dependencies()
    # Both checks run independently, so port and storage conflicts are distinct.
    errors = []
    try:
        check_port(values)
    except ValueError as error:
        errors.append(str(error))
    try:
        directory = data_directory(values)
        with storage_locks(directory):
            database_status(directory / 'global-browser.sqlite')
    except FileNotFoundError:
        errors.append('Account database missing. Run ./scripts/setup-local.sh or restore a private backup.')
    except ValueError as error:
        errors.append(str(error))
    if errors:
        raise ValueError('\n'.join(errors))
    run_check(values, '--check-config', binary)
