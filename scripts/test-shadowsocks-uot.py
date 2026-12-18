"""Loopback-only Shadowsocks interoperability tests. Set DUI_TEST_CORE to the candidate binary."""
import base64
import contextlib
import json
import os
import secrets
import socket
import socketserver
import struct
import subprocess
import tempfile
import threading
import time
from pathlib import Path

CORE = Path(os.environ["DUI_TEST_CORE"]).resolve()
HOST = "127.0.0.1"


def port():
    with socket.socket() as sock:
        sock.bind((HOST, 0))
        return sock.getsockname()[1]


def address(number):
    return socket.inet_aton(HOST) + struct.pack("!H", number)


@contextlib.contextmanager
def instance(inbound, outbound, routes=None, binary=CORE):
    config = {"inbounds": [dict(inbound, listen=HOST)], "outbounds": [outbound],
              "log": {"loglevel": "warning" if not os.getenv('DUI_DEBUG') else "debug"}}
    if routes:
        config["outbounds"].append({"tag": "block", "protocol": "blackhole"})
        config["routing"] = {"rules": routes}
    with tempfile.TemporaryDirectory() as temp:
        path = Path(temp) / "config.json"
        path.write_text(json.dumps(config))
        log = None if os.getenv("DUI_DEBUG") else subprocess.DEVNULL
        proc = subprocess.Popen([binary, "run", "-c", path], cwd=temp, stdout=log, stderr=log)
        try:
            for _ in range(100):
                if proc.poll() is not None:
                    raise AssertionError("test Xray exited before listening")
                try:
                    with socket.create_connection((HOST, inbound["port"]), timeout=.1):
                        break
                except OSError:
                    time.sleep(.03)
            else:
                raise AssertionError("test listener did not start")
            yield proc
        finally:
            proc.terminate()
            try:
                proc.wait(timeout=3)
            except subprocess.TimeoutExpired:
                proc.kill()
                proc.wait()


class Echo(socketserver.BaseRequestHandler):
    def handle(self):
        packet, sock = self.request
        sock.sendto(packet, self.client_address)


@contextlib.contextmanager
def association(socks):
    with socket.create_connection((HOST, socks), timeout=3) as control:
        control.sendall(bytes([5,1,0]))
        assert control.recv(2) == bytes([5,0])
        control.sendall(bytes([5,3,0,1]) + address(0))
        reply = control.recv(64)
        assert reply[:2] == bytes([5,0])
        relay = (HOST, int.from_bytes(reply[8:10], "big"))
        with socket.socket(socket.AF_INET, socket.SOCK_DGRAM) as udp:
            udp.settimeout(2)
            def send(target, size=64, expected=True):
                payload = secrets.token_bytes(size)
                udp.sendto(bytes([0,0,0,1]) + address(target) + payload, relay)
                try:
                    response = udp.recv(65535)
                except socket.timeout:
                    if expected:
                        raise
                    return
                assert expected and response[4:10] == address(target) and response[10:] == payload
            yield send


def settings(method, version, single):
    size = 32 if '256' in method else 16
    server, user = [base64.b64encode(secrets.token_bytes(size)).decode() for _ in range(2)]
    modern = method.startswith('2022-')
    spec = dict(method=method, network='tcp' if version else 'tcp,udp')
    if modern or single:
        spec['password'] = server
    if not single:
        client = dict(password=user,email='fixture')
        if not modern:
            client['method'] = method
        spec['clients'] = [client]
    password = server if single else (server+':'+user if modern else user)
    return spec, dict(method=method,password=password)


def exercise(method, version, target, other, single=False, mux=False, legacy=False, flat=False):
    ss, socks = port(), port()
    inbound, server = settings(method,version,single)
    server.update(address=HOST, port=ss, uot=bool(version or legacy))
    if version:
        server['UoTVersion'] = version
    outbound = dict(protocol='shadowsocks',settings=server if flat else {'servers':[server]})
    if mux:
        outbound['mux'] = dict(enabled=True, concurrency=8, xudpConcurrency=16, xudpProxyUDP443='reject')
    direct = dict(tag='direct',protocol='freedom', settings={'finalRules':[{'action':'allow','ip':['127.0.0.0/8']}]})
    rules = [{'type':'field','network':'udp','port':str(target),'outboundTag':'direct'},
             {'type':'field','network':'udp','port':str(other),'outboundTag':'block'}]
    if not single:
        rules[0]['user'] = ['fixture']
    rules.append({'type':'field','outboundTag':'block','network':'tcp,udp'})
    print(method,'version',version,'single',single,'mux',mux,'legacy',legacy,'flat',flat,flush=True)
    with instance(dict(port=ss,protocol='shadowsocks',settings=inbound),direct,rules), \
         instance(dict(port=socks,protocol='socks',settings={'auth':'noauth','udp':True,'ip':HOST}),outbound), \
         association(socks) as send:
        for size in [21,1200,1400,3200]:
            send(target,size)
        with open('/proc/net/tcp') as f:
            connections=sum(line.split()[2].endswith(':%04X'%ss) and line.split()[3]=='01' for line in list(f)[1:])
        assert bool(connections)==bool(version or mux), (version,mux,connections)
        if version==2 and not single and not mux and not flat:
            send(other,expected=False)
            send(target)
        print('passed',flush=True)


def main():
    with socketserver.UDPServer((HOST,0),Echo) as a, socketserver.UDPServer((HOST,0),Echo) as b:
        for echo in (a,b):
            threading.Thread(target=echo.serve_forever,daemon=True).start()
        ports = (a.server_address[1],b.server_address[1])
        for method in ('2022-blake3-aes-256-gcm','aes-128-gcm'):
            for version in (1,2):
                exercise(method,version,*ports)
        method='2022-blake3-aes-256-gcm'
        exercise(method,2,*ports,single=True)
        exercise(method,1,*ports,flat=True)
        exercise(method,2,*ports,mux=True)
        exercise(method,0,*ports,legacy=True)
        exercise(method,0,*ports)
        exercise(method,0,*ports,mux=True)


if __name__=='__main__':
    main()
