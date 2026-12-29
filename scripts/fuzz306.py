#!/usr/bin/env python3
import os, pty, signal, subprocess, sys, time, fcntl, termios, struct, json, threading, select, random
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
        elif p == "/api/agents": self._j({"agents": [{"id": f"a{i}", "name": f"Agent {i}", "status": "idle", "runtime_availability": "online"} for i in range(200)]})
        elif p == "/api/agent-task-snapshot": self._j({"tasks": [{"id": f"r{i}", "agent_id": f"a{i%200}", "issue_id": "1", "issue_identifier": "PRIV-1", "status": "running", "started_at": "2026-12-23T10:00:00Z"} for i in range(5000)]})
        elif p == "/api/squads": self._j({"squads": [{"id": "s1", "name": "Squad", "leader_id": "a1", "member_count": 1}]})
        elif p == "/api/chat/sessions": self._j({"sessions": [{"id": "ch1", "title": "Chat"}]})
        elif p == "/api/projects": self._j({"projects": []})
        elif "/api/issues/" in p and "/comments" in p: self._j({"comments": [{"id": str(i), "author_type": "agent", "author_id": "a1", "content": f"comment {i}", "created_at": "2026-12-23T10:00:00Z"} for i in range(100)]})
        elif "/api/issues/" in p and "/activity" in p: self._j({"activity": [{"id": str(i), "actor_type": "agent", "actor_id": "a1", "action": "updated", "created_at": "2026-12-23T10:00:00Z"} for i in range(100)]})
        elif "/api/issues/" in p: self._j(issues[0])
        else: self._j({})
srv = ThreadingHTTPServer(("127.0.0.1", 18099), H)
threading.Thread(target=srv.serve_forever, daemon=True).start()
subprocess.run(["go", "build", "-o", "/tmp/multicatui-test", "./cmd/multicatui"], check=True)
pid, fd = pty.fork()
if pid == 0:
    os.environ.update(TERM="xterm-256color", MULTICA_SERVER_URL="http://127.0.0.1:18099", MULTICA_TOKEN="tok", NO_COLOR="")
    os.execve("/usr/bin/strace", ["strace","-f","-c","-o","/tmp/strace_c.txt","/tmp/multicatui-test"], os.environ)
fcntl.ioctl(fd, termios.TIOCSWINSZ, struct.pack("HHHH", 24, 120, 0, 0))
def drain(t=0.3):
    end = time.time() + t; out = b""
    while time.time() < end:
        try:
            r, _, _ = select.select([fd], [], [], 0.05)
            if r: out += os.read(fd, 65536)
        except OSError: break
    return out
drain(1.0)
os.write(fd, b"8")
drain(1.0)
os.write(fd, b"\r")
drain(1.0)
keys = [b"\x1b[B"]
random.seed(1)
t_end = time.time() + 6
while time.time() < t_end:
    os.write(fd, random.choice(keys))
    time.sleep(0.033)
def utime():
    return int(open(f"/proc/{pid}/stat").read().split()[13])
u0 = utime(); time.sleep(2.0); u1 = utime()
print(f"CPU_TICKS_2S_AFTER_FUZZ:{u1-u0}", file=sys.stderr)
os.write(fd, b"q")
dump = drain(3.0)
os.waitpid(pid, 0)
open("/tmp/dump_fuzz.txt", "wb").write(dump)
print("DUMP:", len(dump), file=sys.stderr)
