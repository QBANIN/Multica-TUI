#!/usr/bin/env python3
"""One bounded pty smoke run (never a loop). Always run as: timeout 10s python3 scripts/pty_smoke.py

Fixed version of the ad-hoc harness that hung a Tester run for 18 min:
every wait is deadline-bounded and the child is killed, never blocking
os.waitpid(pid, 0) without a timeout.
"""
import fcntl, os, pty, re, select, signal, struct, sys, termios, time

BIN = sys.argv[1] if len(sys.argv) > 1 else "/tmp/multicatui-smoke"
GLOBAL_END = time.time() + 8.0  # whole script stays inside outer timeout 10s

def drain(fd, end):
    out = b""
    while time.time() < end:
        r, _, _ = select.select([fd], [], [], 0.2)
        if not r:
            continue
        try:
            chunk = os.read(fd, 65536)
        except OSError:
            break
        if not chunk:
            break
        out += chunk
        # Answer terminal queries or the TUI waits forever on them.
        if b"\x1b]11;?" in chunk:
            os.write(fd, b"\x1b]11;rgb:0000/0000/0000\x1b\\")
        if b"\x1b[6n" in chunk:
            os.write(fd, b"\x1b[1;1R")
    return out


def run(cols, rows, env_extra):
    pid, fd = pty.fork()
    if pid == 0:
        env = dict(os.environ)
        env.update({"HOME": "/tmp/smoke-home", "TERM": "xterm-256color"})
        env.update(env_extra)
        os.execve(BIN, [BIN], env)
    try:
        fcntl.ioctl(fd, termios.TIOCSWINSZ, struct.pack("HHHH", rows, cols, 0, 0))
        out = drain(fd, time.time() + 1.2)
        os.write(fd, b"q")
        out += drain(fd, time.time() + 0.5)
        deadline = min(time.time() + 1.0, GLOBAL_END)
        # Bounded reap: WNOHANG, then SIGKILL if still alive.
        while time.time() < deadline:
            done, _ = os.waitpid(pid, os.WNOHANG)
            if done:
                break
            time.sleep(0.1)
        else:
            os.kill(pid, signal.SIGKILL)
            os.waitpid(pid, 0)
    finally:
        try:
            os.close(fd)
        except OSError:
            pass
    return out.decode(errors="replace")


def main():
    cases = [
        ("80x24 color", 80, 24, {}),
        ("39x18 color", 39, 18, {}),
        ("120x35 color", 120, 35, {}),
        ("80x24 NO_COLOR", 80, 24, {"NO_COLOR": "1"}),
        ("80x24 TERM=dumb", 80, 24, {"TERM": "dumb"}),
    ]
    for name, cols, rows, env in cases:
        txt = run(cols, rows, env)
        plain = re.sub(r"\x1b\[[0-9;]*m", "", txt)
        print(f"{name}: bytes={len(txt)} literal38;5={'38;5' in plain}")
    print("pty_smoke: ok")


if __name__ == "__main__":
    main()
