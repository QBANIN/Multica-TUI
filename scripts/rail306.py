#!/usr/bin/env python3
import os, pty, signal, subprocess, sys, time, fcntl, termios, struct, json, threading, select
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

issues = [{"id": str(i), "identifier": f"PRIV-{i}", "title": f"Issue {i}", "status": "todo", "priority": "high", "updated_at": "2026-12-23T10:00:00Z"} for i in range(1, 101)]
class H(BaseHTTPRequestHandler):
    def log_message(self, *a): pass
    def _j(self, obj):
        b = json.dumps(obj).encode(); self.send_response(200)
        self.send_header("Content-Type", "application/json"); self.send_header("Content-Length", str(len(b))); self.end_headers(); self.wfile.write(b)
    def do_GET(self):
        p = self.path.split("?")[0]
        if p == "/api/issues": self._j({"issues": issues})
        elif p == "/api/agents": self._j({"agents": [{"id": "a1", "name": "Alpha", "status": "idle", "runtime_availability": "online"}]})
        elif p == "/api/agent-task-snapshot": self._j({"tasks": [{"id": "r1", "agent_id": "a1", "issue_id": "1", "issue_identifier": "PRIV-1", "status": "running", "started_at": "2026-12-23T10:00:00Z"}]})
        elif p == "/api/squads": self._j({"squads": []})
        elif p == "/api/chat/sessions": self._j({"sessions": []})
        elif p == "/api/inbox": self._j({"items": []})
        elif p == "/api/projects": self._j({"projects": []})
        else: self._j({})
srv = ThreadingHTTPServer(("127.0.0.1", 18099), H)
threading.Thread(target=srv.serve_forever, daemon=True).start()
subprocess.run(["go", "build", "-o", "/tmp/multicatui-test", "./cmd/multicatui"], check=True)
pid, fd = pty.fork()
if pid == 0:
    os.environ.update(TERM="xterm-256color", MULTICA_SERVER_URL="http://127.0.0.1:18099", MULTICA_TOKEN="tok")
    os.execv("/tmp/multicatui-test", ["/tmp/multicatui-test"])
fcntl.ioctl(fd, termios.TIOCSWINSZ, struct.pack("HHHH", 24, 120, 0, 0))
def drain(t=0.3):
    end = time.time() + t; out = b""
    while time.time() < end:
        try:
            r, _, _ = select.select([fd], [], [], 0.05)
            if r: out += os.read(fd, 65536)
        except OSError: break
    return out
drain(1.5)
t_end = time.time() + 5
while time.time() < t_end:
    os.write(fd, b"\x1b[B")
    time.sleep(0.033)
def utime():
    return int(open(f"/proc/{pid}/stat").read().split()[13])
u0 = utime(); time.sleep(2.0); u1 = utime()
print(f"CPU_TICKS_2S_AFTER_RAIL_HOLD:{u1-u0}", file=sys.stderr)
os.kill(pid, signal.SIGQUIT)
dump = drain(2.0)
os.waitpid(pid, 0)
open("/tmp/dump_rail.txt", "wb").write(dump)
import shutil; shutil.copy("/tmp/dbg.log","/tmp/dbg_rail.log") if os.path.exists("/tmp/dbg.log") else None
print("DUMP:", len(dump), file=sys.stderr)
