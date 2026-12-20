"""Linux regression for real Xray TCP workers and dialers, including API hot-add."""
from contextlib import ExitStack
import json
import os
from pathlib import Path
import socket
import subprocess
import tempfile
import time

HOST = "127.0.0.1"
CORE = str(Path(os.environ["DUI_TEST_CORE"]).resolve())
CLOSE_WAIT = "08"


def sockets():
    # Both endpoints are IPv4 loopback. Match both ports, always from the core side.
    table = {}
    with open("/proc/net/tcp") as tcp:
        next(tcp)
        for row in tcp:
            local, remote, state = row.split()[1:4]
            if local.startswith("0100007F:") and remote.startswith("0100007F:"):
                table[int(local[-4:], 16), int(remote[-4:], 16)] = state
    return table


def transfer(sender, receiver, payload):
    sender.sendall(payload)
    assert receiver.recv(len(payload), socket.MSG_WAITALL) == payload


def exercise(seconds):
    with tempfile.TemporaryDirectory(prefix="dui-fin-") as tmp, ExitStack() as stack:
        target = stack.enter_context(socket.socket())
        target.bind((HOST, 0))
        target.listen()
        target.settimeout(4)
        dest = target.getsockname()[1]
        with ExitStack() as reservations:
            ports = []
            for _ in range(3):
                sock = reservations.enter_context(socket.socket())
                sock.bind((HOST, 0))
                ports.append(sock.getsockname()[1])
            port, hot, api = ports

        def inbound(tag, number):
            return dict(tag=tag, listen=HOST, port=number, protocol="tunnel",
                        settings=dict(network="tcp", address=HOST, port=dest))

        # The usual idle and one-way timers must not hide a missed registration.
        config = {
            "log": {"loglevel": "warning"},
            "api": {"tag": "api", "listen": f"{HOST}:{api}", "services": ["HandlerService"]},
            "policy": {"system": {"duiCloseWaitTimeout": seconds},
                       "levels": {"0": {"connIdle": 90, "uplinkOnly": 60, "downlinkOnly": 60}}},
            "inbounds": [inbound("startup", port)],
            "outbounds": [{"protocol": "freedom", "settings": {
                "finalRules": [{"action": "allow", "ip": ["127.0.0.0/8"]}]}}],
        }
        path = Path(tmp) / "config.json"
        path.write_text(json.dumps(config))
        proc = subprocess.Popen([CORE, "run", "-config", str(path)], cwd=tmp,
                                stdout=subprocess.DEVNULL)

        def connect(number):
            deadline = time.monotonic() + 5
            while True:
                assert proc.poll() is None, "core exited"
                try:
                    client = socket.create_connection((HOST, number), timeout=4)
                    break
                except ConnectionRefusedError:
                    if time.monotonic() >= deadline:
                        raise
                    time.sleep(.05)
            stack.enter_context(client)
            client.sendall(b"A")
            server = stack.enter_context(target.accept()[0])
            server.settimeout(4)
            assert server.recv(1) == b"A"
            transfer(server, client, b"B")
            return client, server

        try:
            normal, peer = connect(port)
            addition = Path(tmp) / "hot.json"
            addition.write_text(json.dumps({"inbounds": [inbound("hot", hot)]}))
            subprocess.run([CORE, "api", "adi", f"--server={HOST}:{api}", str(addition)],
                           cwd=tmp, check=True, timeout=10, stdout=subprocess.DEVNULL)
            cases = {}
            for tag, number in (("startup", port), ("hot", hot)):
                client, server = connect(number)
                cases[tag + "-in"] = (client, server, (number, client.getsockname()[1]))
                client, server = connect(number)
                cases[tag + "-out"] = (server, client, (server.getpeername()[1], dest))

            started = time.monotonic()
            for source, _, _ in cases.values():
                source.shutdown(socket.SHUT_WR)
            # A FIN closes only one direction. Reverse traffic must still work.
            for source, other, _ in cases.values():
                transfer(other, source, b"response")
            initial = sockets()
            for label, (_, _, key) in cases.items():
                assert initial.get(key) == CLOSE_WAIT, (label, "missing initial CLOSE-WAIT")

            elapsed = {}
            deadline = started + (seconds + 4 if seconds else 4)
            while time.monotonic() < deadline:
                table = sockets()
                for label, (_, _, key) in cases.items():
                    if label not in elapsed and table.get(key) != CLOSE_WAIT:
                        elapsed[label] = round(time.monotonic() - started, 3)
                        assert seconds and elapsed[label] >= seconds - .05, (label, "early close", elapsed)
                if len(elapsed) == len(cases):
                    break
                time.sleep(.05)

            transfer(normal, peer, b"still established")
            transfer(peer, normal, b"both directions")
            if seconds:
                assert len(elapsed) == len(cases), ("stuck CLOSE-WAIT", sorted(cases.keys() - elapsed.keys()), elapsed)
                for source, _, _ in cases.values():
                    assert source.recv(1) == b"", "peer did not see FIN"
            else:
                for source, other, _ in cases.values():
                    transfer(other, source, b"guard disabled")
            print(f"timeout={seconds}s, cleanup={elapsed}, half-close and healthy traffic passed")
        finally:
            proc.terminate()
            try:
                proc.wait(timeout=5)
            except subprocess.TimeoutExpired:
                proc.kill()
                proc.wait()


if __name__ == "__main__":
    exercise(2)
    exercise(0)
