"""Exercise the release core's file writers with a continuous loopback TCP stream."""
import json
import os
from pathlib import Path
import socket
import socketserver
import subprocess
import tempfile
import threading
import time

class Echo(socketserver.BaseRequestHandler):
    def handle(self):
        while data := self.request.recv(1024):
            self.request.sendall(data)

def exchange(sock):
    sock.sendall(b"ping")
    with sock.makefile("rb") as reader:
        assert reader.read(4) == b"ping"

def archives(path):
    return list(path.parent.glob(path.name + ".dui-*"))

with tempfile.TemporaryDirectory(prefix="dui-log-rotation-") as tmp, socketserver.ThreadingTCPServer(("127.0.0.1",0), Echo) as echo:
    echo.daemon_threads = True
    threading.Thread(target=echo.serve_forever,daemon=True).start()
    root = Path(tmp)
    logs = [root/"access.log",root/"error.log"]
    seed = (64 << 20) - 16384
    for path in logs:
        with path.open("wb") as f:
            f.seek(seed-1)
            f.write(b"\n")
    ino = [p.stat().st_ino for p in logs]
    with socket.socket() as free:
        free.bind(("127.0.0.1",0))
        port = free.getsockname()[1]
    cfg = {"log":{"access":str(logs[0]),"error":str(logs[1]),"loglevel":"debug"},
           "inbounds":[{"listen":"127.0.0.1","port":port,"tag":"audit-in","protocol":"tunnel",
                        "settings":{"address":"127.0.0.1","port":echo.server_address[1],"network":"tcp"}}],
           "outbounds":[{"protocol":"freedom","tag":"fixture-direct"}]}
    path = root/"config.json"
    path.write_text(json.dumps(cfg))
    proc = subprocess.Popen([os.environ["DUI_TEST_CORE"],"run","-config",str(path)],cwd=root,
                            stdout=subprocess.DEVNULL,stderr=subprocess.DEVNULL)
    try:
        for attempt in range(100):
            try:
                active = socket.create_connection(("127.0.0.1",port),timeout=2)
                break
            except ConnectionRefusedError:
                assert proc.poll() is None, "test core exited"
                time.sleep(.05)
        else:
            raise RuntimeError("test core did not start")
        with active:
            exchange(active)
            assert all(not archives(p) for p in logs)
            ports = []
            for _ in range(500):
                with socket.create_connection(("127.0.0.1",port),timeout=2) as other:
                    ports.append(other.getsockname()[1])
                    exchange(other)
                time.sleep(.012)
                if all(archives(p) for p in logs):
                    break
            exchange(active)
            assert proc.poll() is None
            for index,p in enumerate(logs):
                matches = archives(p)
                assert len(matches)==1 and matches[0].stat().st_ino==ino[index], p.name
                assert p.stat().st_ino!=ino[index] and p.stat().st_size>0
            with archives(logs[0])[0].open("rb") as f:
                f.seek(seed)
                before = f.read()
            for _ in range(50):
                after = logs[0].read_bytes()
                if all(("127.0.0.1:"+str(port)+" ").encode() in before+after for port in ports):
                    break
                time.sleep(.05)
            else:
                raise AssertionError("missing loopback access records across rotation")
            print("both logs rotated; all",len(ports),"short connections accounted for; original TCP stream survived")
    finally:
        proc.terminate()
        try:
            proc.wait(timeout=5)
        except subprocess.TimeoutExpired:
            proc.kill()
            proc.wait()
        echo.shutdown()
