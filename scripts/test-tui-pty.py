#!/usr/bin/env python3
"""Exercise real terminal ownership and a foreground launcher without containers."""
import errno
import fcntl
import json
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
resume_id = "--resume-id" in sys.argv[2:]
shell = next((arg.split("=", 1)[1] for arg in sys.argv[2:] if arg.startswith("--shell=")), "")
grid_options = "--grid-options" in sys.argv[2:]
agy_host = "--agy-usage-host" in sys.argv[2:]
agy_usage = "--agy-usage" in sys.argv[2:] or agy_host
previous_config = "--previous-config" in sys.argv[2:]
if previous_config:
    shell = "zsh"
assert shell in ("", "sh", "bash", "zsh")
assert not (resume_id and shell)
deleted_upstream = "--deleted-upstream" in sys.argv[2:]
select_branch = "--select-branch" in sys.argv[2:]
assert not (select_branch and deleted_upstream)
strict_cli = "--fail-fast-git" in sys.argv[2:]
strict_tui = "--toggle-fail-fast" in sys.argv[2:]
strict = strict_cli or strict_tui
assert not strict or deleted_upstream
mock_id = "00000000-0000-4000-8000-000000000001"
with tempfile.TemporaryDirectory() as tmp:
    root = pathlib.Path(tmp) / "projects"
    sample = root / "sample"
    sample.mkdir(parents=True)
    if agy_usage:
        sample.rmdir()
    if deleted_upstream or select_branch:
        remote = pathlib.Path(tmp) / "origin"
        def git(directory, *args):
            subprocess.run(["git", "-C", str(directory), *args], check=True,
                           stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
        git(tmp, "init", "--bare", "-b", "main", str(remote))
        git(sample, "init", "-b", "main")
        git(sample, "config", "user.name", "Test")
        git(sample, "config", "user.email", "test@example.invalid")
        git(sample, "config", "fetch.prune", "false")
        git(sample, "commit", "--allow-empty", "-m", "initial")
        git(sample, "remote", "add", "origin", str(remote))
        git(sample, "push", "-u", "origin", "main")
        git(sample, "switch", "-c", "feature")
        git(sample, "push", "-u", "origin", "feature")
        if deleted_upstream:
            git(remote, "update-ref", "-d", "refs/heads/feature")
        else:
            git(sample, "branch", "topic", "main")
    tools = pathlib.Path(tmp) / "bin"
    tools.mkdir()
    launcher = tools / "run-dev-podman.sh"
    launcher.write_text("""#!/bin/sh
set -eu
test -t 0
test "$(stty -g)" = "$RDPM_INITIAL_TTY"
if [ "${RDPM_TEST_SELECT_BRANCH:-}" = 1 ]; then
    test "$(git branch --show-current)" = topic
fi
if [ "${RDPM_TEST_GRID_OPTIONS:-}" = 1 ]; then
    test "${0##*/}" = run-dev-docker.sh
    test "$1" = --persist-container
    test "$2" = --gpu
    shift 2
else
    test "${0##*/}" = run-dev-podman.sh
fi
if [ "${RDPM_TEST_AGY_USAGE:-}" = 1 ]; then
    test "$#" = 5
    test "$1" = --ephemeral-container
    test "$2" = --no-workspace-mount
    test "$3" = --
    test "$4" = agy
    test "$5" = usage
    test "$SANDBOX_NAME" = rdpm-agy-usage
elif [ "${RDPM_TEST_RESUME_ID:-}" = 1 ]; then
    test "$#" = 5
    test "$1" = --
    test "$2" = codex
    test "$3" = --dangerously-bypass-approvals-and-sandbox
    test "$4" = resume
    test "$5" = 00000000-0000-4000-8000-000000000001
elif [ -n "${RDPM_TEST_SHELL:-}" ]; then
    test "$#" = 2
    test "$1" = --
    test "$2" = "$RDPM_TEST_SHELL"
else
    test "$#" = 0
fi
printf '\\nRDPM_HANDOFF\\n'
IFS= read -r line
test "$line" = hello
printf 'RDPM_RETURN_OK\\n'
if [ "${RDPM_TEST_RESUME_ID:-}" = 1 ]; then
    printf 'To resume: codex resume 00000000-0000-4000-8000-000000000001\\n'
fi
""")
    launcher.chmod(0o755)
    (tools / "run-dev-docker.sh").symlink_to(launcher.name)
    agy = tools / "agy"
    agy.write_text("""#!/bin/sh
set -eu
test -t 0
test "$(stty -g)" = "$RDPM_INITIAL_TTY"
test "$#" = 1
test "$1" = usage
test -z "${SANDBOX_NAME:-}"
printf '\\nRDPM_HANDOFF\\n'
IFS= read -r line
test "$line" = hello
printf 'RDPM_RETURN_OK\\n'
""")
    agy.chmod(0o755)
    qdbus = tools / "qdbus6"
    qdbus.write_text("#!/bin/sh\nprintf '%s\\n' '%w : %n'\n")
    qdbus.chmod(0o755)
    if previous_config:
        state = pathlib.Path(tmp) / "state" / "rdpm"
        state.mkdir(parents=True)
        (state / "recent-launches.json").write_text(json.dumps([{
            "Options": {"Engine": "podman", "Agent": "Shell zsh", "YOLO": True},
        }]))
    pid, fd = pty.fork()
    if pid == 0:
        fcntl.ioctl(0, termios.TIOCSWINSZ, struct.pack("HHHH", 32, 120, 0, 0))
        os.environ["TERM"] = "xterm-256color"
        os.environ["XDG_STATE_HOME"] = str(pathlib.Path(tmp) / "state")
        os.environ["KONSOLE_VERSION"] = "260800"
        os.environ["KONSOLE_DBUS_SERVICE"] = ":1.123"
        os.environ["KONSOLE_DBUS_SESSION"] = "/Sessions/1"
        os.environ.pop("TMUX", None)
        os.environ.pop("STY", None)
        os.environ["RDPM_TEST_RESUME_ID"] = "1" if resume_id else "0"
        os.environ["RDPM_TEST_SHELL"] = shell
        os.environ["RDPM_TEST_AGY_USAGE"] = "1" if agy_usage else "0"
        os.environ.pop("SANDBOX_NAME", None)
        os.environ["RDPM_TEST_GRID_OPTIONS"] = "1" if grid_options else "0"
        os.environ["RDPM_TEST_SELECT_BRANCH"] = "1" if select_branch else "0"
        os.environ["PATH"] = str(tools) + os.pathsep + os.environ["PATH"]
        os.environ["RDPM_INITIAL_TTY"] = subprocess.check_output(["stty", "-g"], text=True).strip()
        args = [binary, "--root", str(root)]
        if strict_cli:
            args.append("--fail-fast-git")
        os.execv(binary, args + ["sample"])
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
        wait_for("\x1b]30;RDPM — Projects\x07".encode())
        if not agy_usage:
            wait_for(b"sample")
        if strict_tui:
            # Tab to options, wrap from first to last, toggle strict mode.
            os.write(fd, b"\t")
            time.sleep(0.2)
            os.write(fd, b"\x1b[A")
            time.sleep(0.1)
            os.write(fd, b" ")
            time.sleep(0.1)
            os.write(fd, b"\t")
        os.write(fd, b"\r")
        wait_for(b"Choose agent to launch")
        # Options now receive initial focus. Tune them before choosing
        # a branch or agent mode, just as the real launch path does.
        if grid_options:
            for key in [b"\x1b[B", b"\x1b[B", b" ", b"\x1b[B", b" ", b"\x1b[B", b" "]:
                os.write(fd, key)
                time.sleep(0.05)
        if select_branch:
            os.write(fd, b"\t")
            wait_for(b"Type to filter")
            os.write(fd, b"topic")
            time.sleep(0.1)
        if (resume_id or shell or agy_usage) and not previous_config:
            os.write(fd, b"\t")
            wait_for(b"Program")
        if previous_config:
            wait_for(b"Use previous config")
            os.write(fd, b"\r")
        elif agy_usage:
            # Shell -> Antigravity -> Codex -> OpenCode -> AGY usage.
            for _ in range(4):
                os.write(fd, b"\x1b[B")
                time.sleep(0.05)
            # Host is first; retain the Podman acceptance by moving right once.
            if not agy_host:
                os.write(fd, b"\x1b[C")
                time.sleep(0.05)
            os.write(fd, b"\r")
        elif resume_id:
            # Shell -> Antigravity -> Codex; then New -> Resume -> Latest -> By ID.
            for key in [b"\x1b[B"] * 2 + [b"\x1b[C"] * 3:
                os.write(fd, key)
                time.sleep(0.05)
            os.write(fd, b"\t")
            wait_for(b"Type/paste")
            os.write(fd, b"--last\r")
            # Tcell may position each word independently, omitting unchanged
            # spaces. Match the distinctive warning word in fresh output;
            # the simulated-screen test checks the complete warning.
            wait_for(b"valid")
            assert b"RDPM_HANDOFF" not in output, "invalid ID launched a session"
            os.write(fd, b"\x7f" * 6 + mock_id.encode() + b"\r")
        else:
            if shell:
                for _ in range(("","sh","bash","zsh").index(shell)):
                    os.write(fd, b"\x1b[C")
                    time.sleep(0.05)
            os.write(fd, b"\r")
        if strict:
            wait_for(b"pull failed:")
            wait_for(b"Press Enter to return to RDPM")
            assert b"RDPM_HANDOFF" not in output, "strict mode launched despite deleted upstream"
            output.clear()
            os.write(fd, b"\n")
            wait_for("\x1b]30;RDPM — Projects\x07".encode())
            os.write(fd, b"\x03")
            wait_for(b"\x1b]30;%w : %n\x07\x1b[23;0t")
            deadline = time.monotonic() + 10
            while time.monotonic() < deadline:
                result, status = os.waitpid(pid, os.WNOHANG)
                if result:
                    reaped = True
                    assert os.waitstatus_to_exitcode(status) == 0, status
                    break
                time.sleep(0.1)
            assert reaped, "strict mode did not return to selector and exit"
            print("Real PTY strict mode stopped launch on deleted upstream")
            sys.exit(0)
        wait_for(b"RDPM_HANDOFF")
        if deleted_upstream:
            assert b"Warning: pull failed:" in output
        agent = ("AGY usage host" if agy_host else "AGY usage podman") if agy_usage else ("Codex" if resume_id else ("Shell " + shell if shell else "Shell"))
        for osc in (0, 30):
            project = "AGY usage" if agy_usage else ("sample [feature]" if deleted_upstream else ("sample [topic]" if select_branch else "sample"))
            title = f"\x1b]{osc};{project} — {agent}\x07".encode()
            assert title in output[:output.index(b"RDPM_HANDOFF")], title
        os.write(fd, b"hello\n")
        wait_for(b"RDPM_RETURN_OK")
        wait_for(b"Press Enter to return to RDPM")
        assert f"\x1b]30;{project} — Finished\x07".encode() in output
        if resume_id:
            assert b"To resume: codex resume " + mock_id.encode() in output
        # A copyable final message must remain on the normal screen until
        # the user explicitly requests the selector again.
        after_child = output.rindex(b"RDPM_RETURN_OK")
        if select.select([fd], [], [], 0.3)[0]:
            output.extend(os.read(fd, 65536))
        assert b"Session finished" not in output[after_child:]
        assert b"\x1b[?1049h" not in output[after_child:]
        os.write(fd, b"\n")
        wait_for(b"Session finished")
        assert "\x1b]30;RDPM — Projects\x07".encode() in output[after_child:]
        os.write(fd, b"\x03")
        wait_for(b"\x1b]30;%w : %n\x07\x1b[23;0t")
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
