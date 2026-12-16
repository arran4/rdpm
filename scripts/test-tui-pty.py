#!/usr/bin/env python3
"""Exercise real terminal ownership and a foreground launcher without containers."""
import errno
import fcntl
import os
import pathlib
import pty
import select
import signal
import struct
import subprocess
import sys
import tempfile
import termios
import time

binary = os.path.abspath(sys.argv[1])
with tempfile.TemporaryDirectory() as tmp:
    root = pathlib.Path(tmp) / "projects"
    (root / "sample").mkdir(parents=True)
    tools = pathlib.Path(tmp) / "bin"
    tools.mkdir()
    launcher = tools / "run-dev-podman.sh"
    launcher.write_text("""#!/bin/sh
set -eu
test -t 0
test "$(stty -g)" = "$RDPM_INITIAL_TTY"
printf '\\nRDPM_HANDOFF\\n'
IFS= read -r line
test "$line" = hello
printf 'RDPM_RETURN_OK\\n'
""")
    launcher.chmod(0o755)
    pid, fd = pty.fork()
    if pid == 0:
        fcntl.ioctl(0, termios.TIOCSWINSZ, struct.pack("HHHH", 32, 120, 0, 0))
        os.environ["TERM"] = "xterm-256color"
        os.environ["PATH"] = str(tools) + os.pathsep + os.environ["PATH"]
        os.environ["RDPM_INITIAL_TTY"] = subprocess.check_output(["stty", "-g"], text=True).strip()
        os.execv(binary, [binary, "--root", str(root), "sample"])
    output = bytearray()
    reaped = False

    def wait_for(marker, timeout=15):
        deadline = time.monotonic() + timeout
        while marker not in output:
            remaining = deadline - time.monotonic()
            if remaining <= 0:
                raise AssertionError(f"missing {marker!r}: {bytes(output[-4000:])!r}")
            if select.select([fd], [], [], remaining)[0]:
                try:
                    data = os.read(fd, 65536)
                except OSError as exc:
                    if exc.errno != errno.EIO:
                        raise
                    data = b""
                if not data:
                    raise AssertionError(f"terminal closed before {marker!r}: {bytes(output[-4000:])!r}")
                output.extend(data)

    try:
        wait_for(b"sample")
        os.write(fd, b"\r")
        wait_for(b"Choose agent to launch")
        os.write(fd, b"\r")
        wait_for(b"RDPM_HANDOFF")
        os.write(fd, b"hello\n")
        wait_for(b"RDPM_RETURN_OK")
        wait_for(b"Session finished")
        os.write(fd, b"\x03")
        deadline = time.monotonic() + 10
        while time.monotonic() < deadline:
            result, status = os.waitpid(pid, os.WNOHANG)
            if result:
                reaped = True
                assert os.waitstatus_to_exitcode(status) == 0, status
                break
            if select.select([fd], [], [], 0.1)[0]:
                try:
                    os.read(fd, 65536)
                except OSError as exc:
                    if exc.errno != errno.EIO:
                        raise
        assert reaped, "RDPM did not exit after Ctrl-C"
    finally:
        if not reaped:
            try:
                os.kill(pid, signal.SIGKILL)
            except ProcessLookupError:
                pass
            os.waitpid(pid, 0)
        os.close(fd)
print("Real PTY launch, terminal restoration, child input and return passed")
