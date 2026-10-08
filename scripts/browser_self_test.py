#!/usr/bin/env python3
"""Use the same private configuration as both runtime modes, without printing it."""
import os
import sys
from webshare_env import ROOT, runtime_environment

try:
    values = runtime_environment()
    os.chdir(ROOT)
    os.execvpe('go', ['go', 'run', './cmd/server', '--browser-self-test'], values)
except (ValueError, OSError):
    print('Unable to load local configuration or start the browser self-test.', file=sys.stderr)
    sys.exit(1)
