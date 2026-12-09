"""Local REALITY interoperability tests; no production nodes or credentials.

SING_BOX_BINARY must name the verified sing-box 1.14.2 binary. Processes, random
keys, test certificates and sockets exist only for the duration of this suite.
"""
import concurrent.futures
import contextlib
import copy
import http.client
import http.server
import json
import os
from pathlib import Path
import socket
import socketserver
import ssl
import struct
import subprocess
import tempfile
import threading
import time
import unittest
import uuid
from urllib.parse import urlencode

import render


def port():
    with socket.socket() as sock:
        sock.bind(("127.0.0.1", 0))
        return sock.getsockname()[1]


class Origin(http.server.BaseHTTPRequestHandler):
    protocol_version = "HTTP/1.1"
    calls = 0
    lock = threading.Lock()
    stream_gate = threading.Event()

    def do_GET(self):
        with self.lock:
            type(self).calls += 1
        stream = self.path == "/stream"
        body = b"data: first\n\ndata: second\n\ndata: [DONE]\n\n" if stream else b'{"reply":"test-ok"}'
        self.send_response(200)
        self.send_header("Content-Type", "text/event-stream" if stream else "application/json")
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        for index, chunk in enumerate(body.splitlines(keepends=True) if stream else [body]):
            self.wfile.write(chunk)
            self.wfile.flush()
            if stream and index == 1:
                self.stream_gate.wait(5)

    def log_message(self, *args):
        pass


@unittest.skipUnless(os.environ.get("SING_BOX_BINARY"), "set SING_BOX_BINARY for real tunnel tests")
class TunnelTests(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.binary = os.environ["SING_BOX_BINARY"]
        version = subprocess.check_output([cls.binary, "version"], text=True, timeout=10)
        if version.splitlines()[0] != "sing-box version " + render.CLIENT_VERSION:
            raise RuntimeError("unexpected sing-box version")
        cls.temp = tempfile.TemporaryDirectory()
        cls.addClassCleanup(cls.temp.cleanup)
        cls.root = Path(cls.temp.name)
        cls.cert, cls.key = cls.root / "cert.pem", cls.root / "key.pem"
        subprocess.run(["openssl", "req", "-x509", "-newkey", "rsa:2048", "-nodes", "-days", "1",
                        "-subj", "/CN=origin.test", "-addext", "subjectAltName=DNS:origin.test,DNS:decoy.test",
                        "-keyout", str(cls.key), "-out", str(cls.cert)], check=True, capture_output=True, timeout=20)
        cls.origin = http.server.ThreadingHTTPServer(("127.0.0.1", 0), Origin)
        tls = ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER)
        tls.minimum_version = ssl.TLSVersion.TLSv1_3
        tls.load_cert_chain(cls.cert, cls.key)
        cls.origin.socket = tls.wrap_socket(cls.origin.socket, server_side=True)
        cls.thread = threading.Thread(target=cls.origin.serve_forever, daemon=True)
        cls.thread.start()
        cls.addClassCleanup(cls.origin.server_close)
        cls.addClassCleanup(cls.origin.shutdown)
        cls.stack = contextlib.ExitStack()
        cls.addClassCleanup(cls.stack.close)
        cls.nodes = []
        cls.servers = []
        for index in range(2):
            # Keep generated private keys in memory and temporary config only.
            pair = subprocess.check_output([cls.binary, "generate", "reality-keypair"], text=True, timeout=10)
            keys = dict(line.split(": ", 1) for line in pair.strip().splitlines())
            user, server_port = str(uuid.uuid4()), port()
            node = {"name": f"us-{index+1}", "listen_port": port(), "username": f"local-{index+1}",
                    "password": uuid.uuid4().hex,
                    "uri": f"vless://{user}@127.0.0.1:{server_port}?" + urlencode({
                        "type": "tcp", "security": "reality", "sni": "decoy.test", "fp": "chrome",
                        "pbk": keys["PublicKey"], "sid": "0123456789abcdef", "flow": "xtls-rprx-vision"})}
            cls.nodes.append(node)
            server = {
                "log": {"level": "info"},
                "dns": {"servers": [{"type": "hosts", "tag": "test-hosts", "path": [],
                                       "predefined": {"origin.test": "127.0.0.1"}}]},
                "inbounds": [{"type": "vless", "tag": "server", "listen": "127.0.0.1", "listen_port": server_port,
                              "users": [{"uuid": user, "flow": "xtls-rprx-vision"}],
                              "tls": {"enabled": True, "server_name": "decoy.test", "reality": {
                                  "enabled": True, "private_key": keys["PrivateKey"], "short_id": ["0123456789abcdef"],
                                  "handshake": {"server": "127.0.0.1", "server_port": cls.origin.server_port}}}}],
                "outbounds": [{"type": "direct", "tag": "test-target-only"}],
                "route": {"default_domain_resolver": "test-hosts"},
            }
            cls.servers.append((server, cls.stack.enter_context(cls.process(server))))

    @classmethod
    @contextlib.contextmanager
    def process(cls, config):
        path = cls.root / (uuid.uuid4().hex + ".json")
        path.write_text(json.dumps(config))
        path.chmod(0o600)
        checked = subprocess.run([cls.binary, "check", "-c", str(path)], capture_output=True, timeout=10)
        if checked.returncode:
            raise RuntimeError("sing-box rejected test configuration: " + checked.stderr.decode())
        # Production logging remains error-only; readiness logs are test-only.
        config = copy.deepcopy(config)
        config["log"] = {"level": "info"}
        path.write_text(json.dumps(config))
        started = threading.Event()
        proc = subprocess.Popen([cls.binary, "run", "-c", str(path)], stdout=subprocess.PIPE, stderr=subprocess.STDOUT, text=True)
        def drain():
            for line in proc.stdout:
                if "sing-box started" in line:
                    started.set()
        reader = threading.Thread(target=drain, daemon=True)
        reader.start()
        try:
            if not started.wait(5):
                raise RuntimeError("test client/server failed to start")
            yield proc
        finally:
            proc.terminate()
            try:
                proc.wait(timeout=5)
            except subprocess.TimeoutExpired:
                proc.kill()
                proc.wait(timeout=5)
            reader.join(timeout=2)
            proc.stdout.close()
            path.unlink()

    def socks(self, node, host="origin.test", password=None, timeout=3):
        sock = socket.create_connection(("127.0.0.1", node["listen_port"]), timeout=timeout)
        self.addCleanup(sock.close)
        sock.sendall(b"\x05\x01\x02")
        self.assertEqual(sock.recv(2), b"\x05\x02")
        user, auth = node["username"].encode(), (password or node["password"]).encode()
        sock.sendall(bytes([1, len(user)]) + user + bytes([len(auth)]) + auth)
        if sock.recv(2) != b"\x01\x00":
            raise OSError("local SOCKS authentication rejected")
        domain = host.encode()
        sock.sendall(b"\x05\x01\x00\x03" + bytes([len(domain)]) + domain + struct.pack("!H", self.origin.server_port))
        response = sock.recv(10)
        if len(response) < 2 or response[1] != 0:
            raise OSError("tunnel rejected target")
        return sock

    def request(self, node, path="/json", host="origin.test", timeout=3):
        sock = self.socks(node, host=host, timeout=timeout)
        tls = ssl.create_default_context(cafile=str(self.cert))
        with tls.wrap_socket(sock, server_hostname="origin.test") as secure:
            secure.sendall(f"GET {path} HTTP/1.1\r\nHost: origin.test\r\nConnection: close\r\n\r\n".encode())
            result = http.client.HTTPResponse(secure)
            result.begin()
            self.assertEqual(result.status, 200)
            body = result.read()
            result.close()
            return body

    def config(self, nodes=None):
        return render.render({"nodes": nodes or self.nodes})[0]

    def test_https_stream_nonstream_concurrent_and_remote_dns(self):
        with self.process(self.config()):
            self.assertIn(b'"test-ok"', self.request(self.nodes[0]))
            sock = self.socks(self.nodes[1])
            tls = ssl.create_default_context(cafile=str(self.cert))
            Origin.stream_gate.clear()
            try:
                with tls.wrap_socket(sock, server_hostname="origin.test") as secure:
                    secure.sendall(b"GET /stream HTTP/1.1\r\nHost: origin.test\r\nConnection: close\r\n\r\n")
                    response = http.client.HTTPResponse(secure)
                    response.begin()
                    # The server cannot complete until we read the first event.
                    self.assertEqual(response.readline(), b"data: first\n")
                    self.assertEqual(response.readline(), b"\n")
                    Origin.stream_gate.set()
                    self.assertIn(b"data: [DONE]", response.read())
                    response.close()
            finally:
                Origin.stream_gate.set()
            with concurrent.futures.ThreadPoolExecutor(max_workers=8) as pool:
                futures = [pool.submit(self.request, self.nodes[i % 2]) for i in range(16)]
                for future in futures:
                    self.assertIn(b"test-ok", future.result(timeout=10))
            # origin.test is only known to the REMOTE test server's hosts map;
            # the adapter has no DNS server or local hosts entry for it.
            before = Origin.calls
            with self.assertRaises((OSError, ssl.SSLError)):
                self.request(self.nodes[0], host="no-such-target.invalid")
            self.assertEqual(Origin.calls, before)

    def test_local_authentication_rejected_before_origin(self):
        with self.process(self.config()):
            before = Origin.calls
            with self.assertRaises(OSError):
                self.socks(self.nodes[0], password="incorrect-password")
            self.assertEqual(Origin.calls, before)

    def test_reality_key_uuid_and_dead_endpoint_fail_closed(self):
        changes = {
            "wrong-reality-key": lambda out: out["tls"]["reality"].update(public_key="jNXHt1yRo0vDuchQlIP6Z0ZvjT3KtzVI-T4E7RoLJS0"),
            "wrong-vless-user": lambda out: out.update(uuid=str(uuid.uuid4())),
            "dead-endpoint": lambda out: out.update(server_port=port()),
        }
        for name, mutate in changes.items():
            with self.subTest(case=name):
                config = self.config()
                mutate(config["outbounds"][0])
                with self.process(config):
                    before = Origin.calls
                    with self.assertRaises((OSError, ssl.SSLError)):
                        self.request(self.nodes[0])
                    self.assertEqual(Origin.calls, before)
                    self.assertIn(b"test-ok", self.request(self.nodes[1]))
        # A new healthy client reconnects after failure; no broken route persists.
        with self.process(self.config()):
            self.assertIn(b"test-ok", self.request(self.nodes[0]))

    def test_server_restart_recovers_without_client_restart(self):
        config, old_server = self.servers[0]
        with self.process(self.config()):
            self.assertIn(b"test-ok", self.request(self.nodes[0]))
            old_server.terminate()
            old_server.wait(timeout=5)
            with self.assertRaises((OSError, ssl.SSLError)):
                self.request(self.nodes[0])
            self.assertIn(b"test-ok", self.request(self.nodes[1]))
            # Keep the restarted server until suite cleanup for other tests.
            self.stack.enter_context(self.process(config))
            self.assertIn(b"test-ok", self.request(self.nodes[0]))

    def test_tls_handshake_timeout_is_bounded(self):
        release = threading.Event()
        class Blackhole(socketserver.BaseRequestHandler):
            def handle(self):
                release.wait(15)
        server = socketserver.ThreadingTCPServer(("127.0.0.1", 0), Blackhole)
        server.daemon_threads = True
        thread = threading.Thread(target=server.serve_forever, daemon=True)
        thread.start()
        try:
            config = self.config()
            config["outbounds"][0]["server_port"] = server.server_address[1]
            with self.process(config):
                before = Origin.calls
                start = time.monotonic()
                with self.assertRaises((OSError, ssl.SSLError)):
                    self.request(self.nodes[0], timeout=14)
                elapsed = time.monotonic() - start
                self.assertGreater(elapsed, 8)
                self.assertLess(elapsed, 13)
                self.assertEqual(Origin.calls, before)
                self.assertIn(b"test-ok", self.request(self.nodes[1]))
        finally:
            release.set()
            server.shutdown()
            server.server_close()
            thread.join(timeout=2)


if __name__ == "__main__":
    unittest.main()
