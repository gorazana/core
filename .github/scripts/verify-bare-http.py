#!/usr/bin/env python3
"""Launch the generated application on loopback and verify its unextended HTTP surface."""
import argparse
import json
import os
from pathlib import Path
import socket
import subprocess
import sys
import time
import urllib.error
import urllib.request


class NoRedirect(urllib.request.HTTPRedirectHandler):
    def redirect_request(self, req, fp, code, msg, headers, newurl):
        return None


def verify(app, binary, log):
    lock = json.loads((app / "modules.lock.json").read_text(encoding="utf-8"))
    if lock.get("modules") != {}:
        raise RuntimeError("bare homepage proof requires an empty modules.lock.json modules object")
    with socket.socket() as reservation:
        reservation.bind(("127.0.0.1", 0))
        port = reservation.getsockname()[1]
    opener = urllib.request.build_opener(urllib.request.ProxyHandler({}), NoRedirect)

    def request(path, method="GET"):
        req = urllib.request.Request(f"http://127.0.0.1:{port}{path}", method=method)
        try:
            response = opener.open(req, timeout=3)
        except urllib.error.HTTPError as error:
            response = error
        with response:
            return response.status, response.headers, response.read()

    with log.open("wb") as output:
        server = subprocess.Popen(
            [str(binary)], cwd=app, stdout=output, stderr=subprocess.STDOUT,
            env={**os.environ, "APP_HOST": "127.0.0.1", "APP_PORT": str(port)},
        )
        try:
            deadline = time.monotonic() + 90
            while True:
                if server.poll() is not None:
                    raise RuntimeError(f"bare server exited before GET / (status {server.returncode})")
                try:
                    status, headers, body = request("/")
                    break
                except (urllib.error.URLError, TimeoutError, ConnectionError):
                    if time.monotonic() >= deadline:
                        raise RuntimeError("bare application did not respond within 90 seconds")
                    time.sleep(0.25)
            if status != 200 or headers.get("Location") or headers.get_content_type() != "text/html" or b"<main>" not in body:
                raise RuntimeError(f"bare GET / returned {status}, {headers.get_content_type()}, {len(body)} bytes; expected the unredirected HTML homepage")
            status, headers, body = request("/", "HEAD")
            if status != 200 or headers.get("Location") or body:
                raise RuntimeError(f"bare HEAD / returned {status}, {len(body)} bytes; expected an unredirected, empty 200 response")
            if request("/definitely-not-an-application-route")[0] != 404:
                raise RuntimeError("unknown route did not return 404")
            status, headers, body = request("/public/site.webmanifest")
            if status != 200 or headers.get_content_type() != "application/manifest+json" or body != (app / "public/site.webmanifest").read_bytes():
                raise RuntimeError("published site manifest did not match its HTTP response")
            manifest = json.loads(body)
            if manifest.get("start_url") != "/" or not manifest.get("icons"):
                raise RuntimeError("published site manifest lacks a homepage or icons")
            for icon in manifest["icons"]:
                if request(icon["src"])[0] != 200:
                    raise RuntimeError(f"published icon did not return 200: {icon['src']}")
            print("Verified bare GET / 200 with <main>, HEAD / 200 with an empty body, no redirects, an empty module lock, unknown route 404, and published manifest/icons.")
        except Exception:
            with log.open("rb") as reader:
                reader.seek(max(0, reader.seek(0, os.SEEK_END) - 4096))
                tail = reader.read().decode(errors="replace")
            for line in (app / ".env").read_text(encoding="utf-8").splitlines():
                if line.startswith("APP_KEY="):
                    key = line.split("=", 1)[1].strip().strip("\"'")
                    if key:
                        tail = tail.replace(key, "<redacted-app-key>")
            print(f"Bare server log tail:\n{tail}", file=sys.stderr)
            raise
        finally:
            if server.poll() is None:
                server.terminate()
                try:
                    server.wait(timeout=5)
                except subprocess.TimeoutExpired:
                    server.kill()
                    server.wait(timeout=5)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("app", type=Path)
    parser.add_argument("binary", type=Path)
    parser.add_argument("log", type=Path)
    args = parser.parse_args()
    verify(args.app.resolve(strict=True), args.binary.resolve(strict=True), args.log)
