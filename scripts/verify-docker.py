#!/usr/bin/env python3
"""Exercise the actual Compose bundle using disposable local Docker projects."""

import argparse
import json
import os
from pathlib import Path
import re
import secrets
import smtplib
import socket
import subprocess
import tempfile
from urllib.request import ProxyHandler, Request, build_opener


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("bundle", type=Path, help="mailhelm-X.Y.Z-compose.tar.gz")
    parser.add_argument("--from-release", action="store_true", help="download and load the published image")
    args = parser.parse_args()
    match = re.fullmatch(r"mailhelm-(\d+\.\d+\.\d+)-compose\.tar\.gz", args.bundle.name)
    if not match:
        parser.error("Expected a versioned MailHelm deployment archive")
    version = match.group(1)
    if not __debug__:
        parser.error("Run without Python optimization so checks remain enabled")

    with tempfile.TemporaryDirectory(prefix="mailhelm-check-") as work:
        subprocess.run(["tar", "-xzf", args.bundle.resolve(), "-C", work], check=True)
        root = Path(work) / "mailhelm"
        assert not (root / ".env").exists()
        assert not list((root / "certificates").iterdir())
        # Keep the caller's Docker context. Never inherit a real Compose project,
        # port binding, database password, MailHelm configuration or test key.
        env = {
            k: v for k, v in os.environ.items()
            if not k.startswith(("COMPOSE_", "MAILHELM_", "POSTGRES_", "PG"))
        }
        project = "mhcheck" + secrets.token_hex(8)
        env.update(COMPOSE_PROJECT_NAME=project, MAILHELM_BACKUP_MODE="compose")
        with socket.socket() as http, socket.socket() as smtp:
            http.bind(("127.0.0.1", 0))
            smtp.bind(("127.0.0.1", 0))
            env["MAILHELM_HTTP_PORT"] = str(http.getsockname()[1])
            env["MAILHELM_SMTP_PORT"] = str(smtp.getsockname()[1])

        def run(*cmd, data=None, capture=False):
            result = subprocess.run(
                cmd, cwd=root, env=env, input=data, check=True,
                stdout=subprocess.PIPE if capture else None,
            )
            if capture:
                return result.stdout.strip()

        def compose(*cmd, **kwargs):
            return run("docker", "compose", "-f", "compose.yaml", *cmd, **kwargs)

        def inside(*cmd):
            return compose("exec", "-T", "mailhelm", *cmd, capture=True)

        def sql(query):
            return compose("exec", "-T", "db", "psql", "-XAtq", "-v", "ON_ERROR_STOP=1",
                           "-U", "mailhelm", "-d", "mailhelm", "-c", query, capture=True)

        url = "http://127.0.0.1:" + env["MAILHELM_HTTP_PORT"]
        client = build_opener(ProxyHandler({}))

        def request(path, body=None):
            req = Request(url + path, data=None if body is None else json.dumps(body).encode(),
                          headers={"Content-Type": "application/json", "X-MailHelm": "console"})
            with client.open(req, timeout=10) as response:
                return response.read()

        def check_health():
            assert json.loads(request("/healthz")) == {"status": "ok", "version": version}
            assert inside("id", "-u") == b"10001"
            assert inside("mailhelm", "version") == f"MailHelm {version}".encode()
            inside("mailhelm", "health")
            assert inside("stat", "-c", "%a", "/var/lib/mailhelm/master.key") == b"600"
            asset = re.search(r'src="(/assets/[^"]+\.js)"', request("/").decode())
            assert asset and len(request(asset[1])) > 10000
            with smtplib.SMTP("127.0.0.1", int(env["MAILHELM_SMTP_PORT"]), timeout=10) as server:
                assert server.ehlo("check.example")[0] == 250
                assert not server.has_extn("auth")

        run("./scripts/init.sh")
        config = (root / ".env").read_bytes()
        assert (root / ".env").stat().st_mode & 0o777 == 0o600
        # Check the resolved project and volumes before allowing any cleanup.
        model = json.loads(compose("config", "--format", "json", capture=True))
        assert model["name"] == project
        assert {v["name"] for v in model["volumes"].values()} == {project + "_keys", project + "_postgres"}
        assert not model["services"]["db"].get("ports")
        assert model["services"]["mailhelm"]["read_only"]
        assert model["services"]["mailhelm"]["image"] == "ghcr.io/wosnxn123/mailhelm:" + version
        assert all(p["host_ip"] == "127.0.0.1" for p in model["services"]["mailhelm"]["ports"])
        try:
            run("./scripts/deploy.sh", *(["--from-release"] if args.from_release else []))
            assert config == (root / ".env").read_bytes()
            check_health()
            assert json.loads(request("/api/session"))["setup"] is True
            master = inside("cat", "/var/lib/mailhelm/master.key")
            credentials = {"email": "release@team.example", "password": secrets.token_hex(24)}
            admin = json.loads(request("/api/setup", {
                **credentials, "name": "Release Check",
                "token": inside("cat", "/var/lib/mailhelm/setup.token").decode(),
            }))
            assert admin["role"] == "admin"
            print("Verified health, non-root permissions, embedded console, SMTP and setup", flush=True)
            compose("down")
            run("./scripts/deploy.sh")
            check_health()
            assert master == inside("cat", "/var/lib/mailhelm/master.key")
            assert json.loads(request("/api/session"))["setup"] is False
            assert json.loads(request("/api/login", credentials))["id"] == admin["id"]
            print("Verified database, keys and sign-in after recreation", flush=True)
            run("./scripts/database.sh", "backup", "verify.dump")
            assert int(sql("SELECT count(*) FROM sessions")) > 0
            compose("down")
            env["COMPOSE_PROJECT_NAME"] = project + "restore"
            compose("up", "-d", "--wait", "db")
            run("./scripts/database.sh", "restore", "verify.dump")
            assert sql("SELECT count(*) FROM sessions") == b"0"
            assert sql("SELECT count(*) FROM users") == b"1"
            compose("run", "--rm", "-T", "--no-deps", "--entrypoint", "/bin/sh", "mailhelm",
                    "-c", "umask 077; set -C; cat > /var/lib/mailhelm/master.key", data=master + b"\n")
            compose("run", "--rm", "-T", "--no-deps", "mailhelm", "migrate")
            compose("up", "-d", "--wait")
            check_health()
            assert json.loads(request("/api/login", credentials))["id"] == admin["id"]
            print("Verified restore into fresh volumes without login sessions", flush=True)
        finally:
            for name in (project, project + "restore"):
                env["COMPOSE_PROJECT_NAME"] = name
                compose("down", "--volumes")


if __name__ == "__main__":
    main()
