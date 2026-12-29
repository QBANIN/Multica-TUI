#!/usr/bin/env python3
import os, pty, signal, subprocess, sys, time, fcntl, termios, struct, json, threading, select
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

key = sys.argv[1] if len(sys.argv) > 1 else "2"
width = int(sys.argv[2]) if len(sys.argv) > 2 else 120
count = int(sys.argv[3]) if len(sys.argv) > 3 else 2000
delay = float(sys.argv[4]) if len(sys.argv) > 4 else 0.0
fetch_delay = float(sys.argv[5]) if len(sys.argv) > 5 else 0.0
outname = sys.argv[6] if len(sys.argv) > 6 else "/tmp/dump.txt"

issues = [{"id": str(i), "identifier": f"PRIV-{i}", "title": f"Issue {i}", "status": "todo", "priority": "high", "updated_at": "2026-12-23T10:00:00Z"} for i in range(1, 101)]
class H(BaseHTTPRequestHandler):
    def log_message(self, *a): pass
    def _j(self, obj):
        b = json.dumps(obj).encode(); self.send_response(200)
        self.send_header("Content-Type", "application/json"); self.send_header("Content-Length", str(len(b))); self.end_headers(); self.wfile.write(b)
    def do_GET(self):
        p = self.path.split("?")[0]
        if fetch_delay: time.sleep(fetch_delay)
        if p == "/api/issues": self._j({"issues": issues})
        elif p == "/api/agents": self._j({"agents": [{"id": "a1", "name": "Alpha", "status": "idle", "runtime_availability": "online"}]})
        elif p == "/api/agent-task-snapshot": self._j({"tasks": [{"id": "r1", "agent_id": "a1", "issue_id": "1", "issue_identifier": "PRIV-1", "status": "running"}]})
        elif p == "/api/squads": self._j({"squads": []})
        elif p == "/api/chat/sessions": self._j({"sessions": []})
        elif p == "/api/projects": self._j({"projects": []})
        else: self._j({})
srv = ThreadingHTTPServer(("127.0.0.1", 18099), H)
threading.Thread(target=srv.serve_forever, daemon=True).start()
subprocess.run(["go", "build", "-o", "/tmp/multicatui-test", "./cmd/multicatui"], check=True)
pid, fd = pty.fork()
if pid == 0:
    os.environ.update(TERM="xterm-256color", MULTICA_SERVER_URL="http://127.0.0.1:18099", MULTICA_TOKEN="tok", NO_COLOR="")
    os.execve("/usr/bin/strace", ["strace","-f","-tt","-e","trace=futex,nanosleep,read,write","-o","/tmp/strace.txt","/tmp/multicatui-test"], os.environ)
fcntl.ioctl(fd, termios.TIOCSWINSZ, struct.pack("HHHH", int(sys.argv[7]) if len(sys.argv)>7 else 24, width, 0, 0))
def drain(t=0.3):
    end = time.time() + t; out = b""
    while time.time() < end:
        try:
            r, _, _ = select.select([fd], [], [], 0.05)
            if r: out += os.read(fd, 65536)
        except OSError: break
    return out
drain(1.0)
if key != "HOME":
    os.write(fd, key.encode()); drain(1.0)
t0 = time.time()
for i in range(count):
    os.write(fd, b"\x1b[B")
    if delay: time.sleep(delay)
time.sleep(0.5)
def utime():
    return int(open(f"/proc/{pid}/stat").read().split()[13])
u0=utime(); time.sleep(2.0); u1=utime()
print(f"CPU_TICKS_IN_2S_AFTER_INPUT:{u1-u0} (100=1s CPU)", file=sys.stderr)
alive = True
try: os.kill(pid, 0)
except ProcessLookupError: alive = False
print(f"ALIVE:{alive} key={key} w={width} n={count} delay={delay} fetch_delay={fetch_delay} sent_in={time.time()-t0:.1f}s", file=sys.stderr)
pass # q check disabled
w,_=__import__("os").waitpid(pid, __import__("os").WNOHANG); print("EXITED_AFTER_Q:", bool(w), file=sys.stderr)
os.kill(pid, signal.SIGQUIT)
dump = drain(2.0)
try: os.waitpid(pid, 0)
except ChildProcessError: pass
open(outname, "wb").write(dump)
print("DUMP:", len(dump), file=sys.stderr)
