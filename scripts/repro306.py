#!/usr/bin/env python3
import os, pty, signal, subprocess, sys, time, fcntl, termios, struct, json
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

issues = [{"id": str(i), "identifier": f"PRIV-{i}", "title": f"Issue {i}", "status": "todo", "priority": "high", "updated_at": "2026-12-23T10:00:00Z"} for i in range(1, 51)]
class H(BaseHTTPRequestHandler):
    def log_message(self, *a): pass
    def _j(self, obj):
        b = json.dumps(obj).encode(); self.send_response(200)
        self.send_header("Content-Type", "application/json"); self.send_header("Content-Length", str(len(b))); self.end_headers(); self.wfile.write(b)
    def do_GET(self):
        p = self.path.split("?")[0]
        if p == "/api/issues": self._j({"issues": issues})
        elif p == "/api/agents": self._j({"agents": [{"id": "a1", "name": "Alpha", "status": "idle", "runtime_availability": "online"}]})
        elif p == "/api/agent-task-snapshot": self._j({"tasks": []})
        elif p == "/api/squads": self._j({"squads": []})
        elif p == "/api/chat/sessions": self._j({"sessions": []})
        elif p == "/api/projects": self._j({"projects": []})
        else: self._j({})
srv = ThreadingHTTPServer(("127.0.0.1", 18099), H)
import threading; threading.Thread(target=srv.serve_forever, daemon=True).start()

subprocess.run(["go", "build", "-o", "/tmp/multicatui-test", "./cmd/multicatui"], check=True)
env = dict(os.environ, TERM="xterm-256color", MULTICA_SERVER_URL="http://127.0.0.1:18099", MULTICA_TOKEN="tok", NO_COLOR="")
pid, fd = pty.fork()
if pid == 0:
    os.environ.update(env)
    os.execv("/tmp/multicatui-test", ["/tmp/multicatui-test"])
# 120x24
fcntl.ioctl(fd, termios.TIOCSWINSZ, struct.pack("HHHH", 24, 120, 0, 0))
def drain(t=0.3):
    end = time.time() + t
    out = b""
    while time.time() < end:
        try:
            r, _, _ = __import__("select").select([fd], [], [], 0.05)
            if r: out += os.read(fd, 65536)
        except OSError: break
    return out
drain(1.0)
os.write(fd, b"2")  # Issues
drain(1.0)
for i in range(300):
    os.write(fd, b"\x1b[B")  # down
    if i % 20 == 0: time.sleep(0.005)
time.sleep(2.0)
alive = True
try: os.kill(pid, 0)
except ProcessLookupError: alive = False
print("ALIVE_AFTER_DOWNS:", alive, file=sys.stderr)
os.kill(pid, signal.SIGQUIT)
dump = drain(2.0)
_, status = os.waitpid(pid, 0)
print("EXIT:", status, file=sys.stderr)
open(sys.argv[1] if len(sys.argv) > 1 else "/tmp/dump.txt", "wb").write(dump)
print("DUMP_BYTES:", len(dump), file=sys.stderr)
