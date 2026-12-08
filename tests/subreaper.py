#!/usr/bin/env python3
"""Run a command as a child subreaper that never waits for the orphaned
processes.  A process started in the background by the command remains
as a zombie when it terminates, as in a container without an init
process.

usage: subreaper.py READY_FILE COMMAND [ARG...]

READY_FILE is created when the command finishes.  This process keeps
running until it is killed.  The exit status is 77 if it is not
supported on this system.
"""
import ctypes
import subprocess
import sys
import time

PR_SET_CHILD_SUBREAPER = 36

try:
    libc = ctypes.CDLL(None, use_errno=True)
    if libc.prctl(PR_SET_CHILD_SUBREAPER, 1, 0, 0, 0) != 0:
        sys.exit(77)
except (OSError, AttributeError):
    sys.exit(77)

status = subprocess.call(sys.argv[2:])
with open(sys.argv[1], "w") as f:
    f.write(str(status))
while True:
    time.sleep(3600)
