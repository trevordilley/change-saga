#!/usr/bin/env python3
"""Inspect a downloaded Saga artifact using only Python's standard library."""
import argparse
import hashlib
import html
import json
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path
from urllib.parse import unquote, urlsplit

ROOT = Path(__file__).resolve().parent


def records():
    path = ROOT / "manifest.json"
    if path.stat().st_size > 256 * 1024 * 1024:
        raise ValueError("manifest exceeds size bound")
    manifest = json.loads(path.read_text(encoding="utf-8"))
    if manifest.get("version") != 1:
        raise ValueError("unsupported artifact format")
    result = {}
    for record in manifest["records"]:
        digest = record["sha256"]
        if len(digest) != 64 or any(c not in "0123456789abcdef" for c in digest):
            raise ValueError("invalid object digest")
        key = record["key"]
        if key in result or not key or any(p in ("", ".", "..") for p in key.split("/")) or "\\" in key:
            raise ValueError("invalid or duplicate object key")
        if not 0 <= record["size"] <= 64 * 1024 * 1024:
            raise ValueError("invalid object size")
        media = record["media_type"]
        if not media or any(ord(c) < 32 for c in media):
            raise ValueError("invalid media type")
        result[key] = record
    return manifest, result


def body(record):
    path = ROOT / "blobs" / record["sha256"]
    if path.is_symlink() or path.parent.is_symlink() or not path.is_file() or path.stat().st_size != record["size"]:
        raise ValueError("object is missing or not a regular file")
    data = path.read_bytes()
    if hashlib.sha256(data).hexdigest() != record["sha256"]:
        raise ValueError("object checksum differs")
    return data


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--port", type=int, default=7344)
    parser.add_argument("--verify", action="store_true")
    args = parser.parse_args()
    manifest, objects = records()
    if args.verify:
        for record in objects.values():
            body(record)
        print(f"Verified {len(objects)} publication records")
        return
    if not 0 <= args.port <= 65535:
        parser.error("invalid port")

    class Handler(BaseHTTPRequestHandler):
        def do_HEAD(self):
            self.do_GET()

        def do_GET(self):
            path = unquote(urlsplit(self.path).path)
            if path == "/":
                report = manifest.get("report") or {}
                preview = (report.get("progress") or {}).get("hosted_base_path", "")
                link = f'<p><a href="{html.escape(preview, quote=True)}">Open prepared Saga</a></p>' if preview.startswith("/hosted/") else ""
                data = ("<!doctype html><meta charset=utf-8><title>Saga artifact</title>"
                        "<h1>Saga artifact</h1>" + link + "<pre>" +
                        html.escape(json.dumps(report, indent=2)) + "</pre>").encode()
                media = "text/html; charset=utf-8"
            else:
                record = objects.get(path.lstrip("/"))
                if record is None:
                    record = objects.get(path.lstrip("/").rstrip("/") + "/index.html")
                if record is None:
                    self.send_error(404, "Artifact has no published object at this path")
                    return
                try:
                    data = body(record)
                except (OSError, ValueError):
                    self.send_error(500, "Artifact object failed verification")
                    return
                media = record["media_type"]
            self.send_response(200)
            self.send_header("Content-Type", media)
            if path != "/":
                self.send_header("Vary", "Origin")
                if self.headers.get("Origin") == "null":
                    self.send_header("Access-Control-Allow-Origin", "null")
            self.send_header("Content-Length", str(len(data)))
            self.send_header("X-Content-Type-Options", "nosniff")
            self.end_headers()
            if self.command != "HEAD":
                self.wfile.write(data)

    server = ThreadingHTTPServer(("127.0.0.1", args.port), Handler)
    print(f"Artifact inspection: http://127.0.0.1:{server.server_port}/", flush=True)
    try:
        server.serve_forever()
    except KeyboardInterrupt:
        pass
    finally:
        server.server_close()


if __name__ == "__main__":
    main()
