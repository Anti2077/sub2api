#!/usr/bin/env python3
"""Import strict VLESS/REALITY TCP URIs into a loopback-only sing-box adapter.

Input and generated files contain credentials. Never accept URIs on the command
line or print them in errors. This program does not start services or edit DBs.
"""

import argparse
import base64
import binascii
import ipaddress
import json
import os
from pathlib import Path
import re
import stat
import sys
from urllib.parse import parse_qs, urlsplit
import uuid

CLIENT_VERSION = "1.14.2"


def require(condition, message):
    if not condition:
        raise ValueError(message)


def outbound(uri, tag):
    require(isinstance(uri, str) and not any(c.isspace() for c in uri), "invalid URI")
    try:
        u = urlsplit(uri)
        host, port = u.hostname, u.port
        require(u.scheme == "vless" and u.password is None, "expected VLESS UUID URI")
        # Literal endpoint IPs avoid leaking bootstrap DNS outside the tunnel.
        host = str(ipaddress.ip_address(host))
        user = str(uuid.UUID(u.username))
        require(port is not None and 1 <= port <= 65535, "invalid endpoint port")
        require(u.path in ("", "/"), "URI paths are unsupported")
        q = parse_qs(u.query, keep_blank_values=True, strict_parsing=True)
    except (ValueError, TypeError, AttributeError):
        raise ValueError("invalid VLESS endpoint or URI") from None
    allowed = {"type", "network", "security", "encryption", "sni", "pbk", "sid", "fp", "flow"}
    require(not (q.keys() - allowed), "unsupported URI parameter")
    require(all(len(v) == 1 for v in q.values()), "duplicate URI parameter")
    q = {k: v[0] for k, v in q.items()}
    require(q.get("security") == "reality", "REALITY is required")
    require(q.get("encryption", "none") == "none", "unsupported VLESS encryption")
    require("type" in q or "network" in q, "explicit TCP transport is required")
    require(all(q[k] == "tcp" for k in ("type", "network") if k in q), "only TCP transport is supported")
    require(q.get("flow", "") in ("", "xtls-rprx-vision"), "unsupported flow")
    require(q.get("fp") == "chrome", "explicit chrome fingerprint is required")
    sni = q.get("sni", "")
    require(len(sni) <= 253 and re.fullmatch(r"[A-Za-z0-9](?:[A-Za-z0-9.-]*[A-Za-z0-9])?", sni), "invalid SNI")
    require(all(label and len(label) <= 63 and not label.startswith("-") and not label.endswith("-") for label in sni.split(".")), "invalid SNI")
    try:
        ipaddress.ip_address(sni)
    except ValueError:
        pass
    else:
        raise ValueError("SNI must be a hostname")
    key = q.get("pbk", "")
    require(re.fullmatch(r"[A-Za-z0-9_-]{43}", key), "invalid REALITY public key")
    try:
        decoded = base64.b64decode(key + "=", altchars=b"-_", validate=True)
        require(len(decoded) == 32 and base64.urlsafe_b64encode(decoded).decode().rstrip("=") == key, "invalid REALITY public key")
    except binascii.Error:
        raise ValueError("invalid REALITY public key") from None
    sid = q.get("sid", "")
    require(re.fullmatch(r"(?:[0-9a-fA-F]{2}){1,8}", sid), "short ID must be 1-8 bytes of hex")
    return {
        "type": "vless", "tag": tag, "server": host, "server_port": port,
        "uuid": user, "flow": q.get("flow", ""), "network": "tcp",
        "connect_timeout": "10s",
        "tls": {"enabled": True, "server_name": sni, "handshake_timeout": "10s",
                "utls": {"enabled": True, "fingerprint": "chrome"},
                "reality": {"enabled": True, "public_key": key, "short_id": sid}},
    }


def render(data):
    require(isinstance(data, dict) and set(data) == {"nodes"}, "expected nodes document")
    nodes = data["nodes"]
    require(isinstance(nodes, list) and 1 <= len(nodes) <= 16, "expected 1-16 nodes")
    inbounds, outbounds, rules, mapping = [], [], [], []
    names, ports = set(), set()
    for index, node in enumerate(nodes, 1):
        try:
            require(isinstance(node, dict) and set(node) == {"name", "uri", "listen_port", "username", "password"}, "invalid node fields")
            name, port = node["name"], node["listen_port"]
            require(isinstance(name, str) and re.fullmatch(r"[a-z0-9][a-z0-9-]{0,31}", name), "invalid node name")
            require(name not in names, "duplicate node name")
            require(type(port) is int and 1024 <= port <= 65535 and port not in ports, "invalid or duplicate listen port")
            username, password = node["username"], node["password"]
            require(isinstance(username, str) and re.fullmatch(r"[A-Za-z0-9_-]{1,64}", username), "invalid local username")
            require(isinstance(password, str) and re.fullmatch(r"[A-Za-z0-9_-]{24,128}", password), "local password needs 24-128 URL-safe characters")
            names.add(name)
            ports.add(port)
            incoming, outgoing = "in-" + name, "out-" + name
            outbounds.append(outbound(node["uri"], outgoing))
            inbounds.append({"type": "socks", "tag": incoming, "listen": "127.0.0.1",
                             "listen_port": port, "users": [{"username": username, "password": password}]})
            rules.append({"inbound": [incoming], "network": "tcp", "action": "route", "outbound": outgoing})
            mapping.append({"name": name, "protocol": "socks5", "host": "127.0.0.1", "port": port,
                            "username": username, "password": password, "fallback_mode": "none"})
        except ValueError as error:
            raise ValueError(f"node {index}: {error}") from None
    # No direct, selector, URL-test or other fallback outbound. Unmatched/UDP
    # traffic is rejected, including future accidentally added inbounds.
    config = {"log": {"level": "error"}, "inbounds": inbounds, "outbounds": outbounds,
              "route": {"rules": rules + [{"action": "reject"}]}}
    return config, {"client_version": CLIENT_VERSION, "proxies": mapping}


def read_private(path):
    fd = os.open(path, os.O_RDONLY | os.O_NOFOLLOW | os.O_NONBLOCK)
    with os.fdopen(fd) as stream:
        info = os.fstat(stream.fileno())
        require(stat.S_ISREG(info.st_mode) and info.st_uid == os.geteuid() and not info.st_mode & 0o077,
                "input must be an owner-only regular file owned by the current user")
        require(info.st_size <= 1024 * 1024, "input too large")
        return json.load(stream)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--input", type=Path, required=True)
    parser.add_argument("--output-dir", type=Path, required=True, help="new private directory; must not already exist")
    args = parser.parse_args()
    try:
        config, mapping = render(read_private(args.input))
        args.output_dir.mkdir(mode=0o700)
        for name, document in (("config.json", config), ("sub2api-proxies.json", mapping)):
            fd = os.open(args.output_dir / name, os.O_WRONLY | os.O_CREAT | os.O_EXCL | os.O_NOFOLLOW, 0o600)
            with os.fdopen(fd, "w") as stream:
                json.dump(document, stream, indent=2)
                stream.write("\n")
    except (OSError, ValueError):
        # JSON/URL/OS exceptions may embed input credentials or private paths.
        print("Import failed: validate the private input and use a new output directory.", file=sys.stderr)
        return 1
    print("Generated private client configuration and proxy mapping; no services changed.")
    return 0


if __name__ == "__main__":
    sys.exit(main())
