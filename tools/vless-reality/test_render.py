import copy
import json
import os
from pathlib import Path
import subprocess
import sys
import tempfile
import unittest
from urllib.parse import urlencode

import render


def sample(**query):
    params = dict(type="tcp", security="reality", encryption="none", sni="example.com",
                  pbk="jNXHt1yRo0vDuchQlIP6Z0ZvjT3KtzVI-T4E7RoLJS0", sid="0123456789abcdef",
                  fp="chrome", flow="xtls-rprx-vision")
    params.update(query)
    return "vless://bf000d23-0752-40b4-affe-68f7707a9661@192.0.2.1:443?" + urlencode(params)


def document():
    return {"nodes": [{"name": "us-1", "listen_port": 18101, "uri": sample(),
                       "username": "local-user", "password": "test-only-password-0123456789"}]}


class ImportTests(unittest.TestCase):
    def test_four_independent_routes_and_no_direct_fallback(self):
        data = document()
        for i in range(2, 5):
            node = copy.deepcopy(data["nodes"][0])
            node.update(name=f"us-{i}", listen_port=18100+i)
            data["nodes"].append(node)
        config, mapping = render.render(data)
        self.assertEqual(len(config["inbounds"]), 4)
        self.assertEqual(len(config["outbounds"]), 4)
        for i, (inbound, outbound, rule) in enumerate(zip(config["inbounds"], config["outbounds"], config["route"]["rules"]), 1):
            self.assertEqual(inbound["listen"], "127.0.0.1")
            self.assertEqual(rule["inbound"], [inbound["tag"]])
            self.assertEqual(rule["outbound"], outbound["tag"])
            self.assertEqual(rule["network"], "tcp")
            self.assertEqual(outbound["type"], "vless")
            self.assertTrue(outbound["tls"]["reality"]["enabled"])
            self.assertNotIn("insecure", outbound["tls"])
            self.assertEqual(mapping["proxies"][i-1]["fallback_mode"], "none")
        self.assertEqual(config["route"]["rules"][-1], {"action": "reject"})

    def test_ipv6_and_explicit_no_flow(self):
        uri = sample(flow="").replace("192.0.2.1", "[2001:db8::1]")
        self.assertEqual(render.outbound(uri, "test")["server"], "2001:db8::1")
        self.assertEqual(render.outbound(uri, "test")["flow"], "")

    def test_reject_unsupported_and_unsafe_parameters(self):
        cases = [sample(security="none"), sample(type="ws"), sample(network="grpc"),
                 sample(encryption="aes"), sample(flow="unknown"), sample(fp="random"),
                 sample(sni=""), sample(sni="127.0.0.1"), sample(sni="a..b"),
                 sample(pbk="bad"), sample(sid="1"), sample(sid="zz"), sample(sid=""),
                 sample(allowInsecure="1"), sample() + "&security=none",
                 sample().replace("192.0.2.1", "endpoint.example.com"),
                 sample().replace(":443?", ":0?"), sample().replace("vless:", "https:"),
                 sample().replace("@", ":password@"), sample().replace("?type=tcp&", "?"),
                 sample().replace("bf000d23-0752-40b4-affe-68f7707a9661", "bad-uuid")]
        for uri in cases:
            with self.subTest(uri_index=cases.index(uri)), self.assertRaises(ValueError):
                render.outbound(uri, "test")

    def test_reject_duplicate_and_weak_local_credentials(self):
        for field, value in [("listen_port", True), ("listen_port", 80),
                             ("username", ""), ("password", "short"), ("name", "../bad")]:
            data = document()
            data["nodes"][0][field] = value
            with self.subTest(field=field), self.assertRaises(ValueError):
                render.render(data)
        data = document()
        data["nodes"] *= 2
        with self.assertRaises(ValueError):
            render.render(data)

    def test_cli_private_files_and_no_overwrite_or_secret_error(self):
        with tempfile.TemporaryDirectory() as temp:
            root = Path(temp)
            source = root / "nodes.json"
            source.write_text(json.dumps(document()))
            source.chmod(0o600)
            output = root / "out"
            command = [sys.executable, str(Path(render.__file__)), "--input", str(source), "--output-dir", str(output)]
            run = subprocess.run(command, capture_output=True, text=True, timeout=10)
            self.assertEqual(run.returncode, 0, run.stderr)
            self.assertEqual(output.stat().st_mode & 0o777, 0o700)
            for file in output.iterdir():
                self.assertEqual(file.stat().st_mode & 0o777, 0o600)
            self.assertNotIn(document()["nodes"][0]["password"], run.stdout + run.stderr)
            before = (output / "config.json").read_bytes()
            self.assertNotEqual(subprocess.run(command, capture_output=True, timeout=10).returncode, 0)
            self.assertEqual((output / "config.json").read_bytes(), before)
            source.chmod(0o644)
            command[-1] = str(root / "public-input")
            self.assertNotEqual(subprocess.run(command, capture_output=True, timeout=10).returncode, 0)
            source.chmod(0o600)
            source.write_text('{"private-marker-secret": BROKEN')
            result = subprocess.run(command, capture_output=True, text=True, timeout=10)
            self.assertNotEqual(result.returncode, 0)
            self.assertNotIn("private-marker-secret", result.stdout + result.stderr)

    def test_input_symlink_rejected(self):
        with tempfile.TemporaryDirectory() as temp:
            source = Path(temp) / "nodes.json"
            source.write_text(json.dumps(document()))
            source.chmod(0o600)
            link = Path(temp) / "link"
            link.symlink_to(source)
            with self.assertRaises(OSError):
                render.read_private(link)


if __name__ == "__main__":
    unittest.main()
