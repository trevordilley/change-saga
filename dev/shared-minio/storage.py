#!/usr/bin/env python3
"""Local-only S3 setup/site transport. No AWS config, SDK or third-party modules."""
import argparse
import datetime
import hashlib
import hmac
import json
import pathlib
import re
import subprocess
import time
import urllib.error
import urllib.parse
import urllib.request

ROOT = pathlib.Path(__file__).resolve().parent
ENDPOINT = "http://127.0.0.1:18090"
ACCESS = "changesaga-local-only"
SECRET = "changesaga-local-only-secret"
OBJECTS = "change-saga-local-objects"
SITE = "change-saga-local-site"
HTTP = urllib.request.build_opener(urllib.request.ProxyHandler({}))


def digest(body):
    return hashlib.sha256(body).hexdigest()


def request(method, bucket, key="", body=b"", media=None, query="", signed=True, extra=None):
    assert bucket in (OBJECTS, SITE)
    path = "/" + bucket + "/" + urllib.parse.quote(key, safe="/-_.~")
    if not key:
        path = path.rstrip("/")
    headers = dict(extra or {})
    if media:
        headers["content-type"] = media
    if signed:
        stamp = datetime.datetime.now(datetime.timezone.utc).strftime("%Y%m%dT%H%M%SZ")
        day = stamp[:8]
        headers.update({"host": "127.0.0.1:18090", "x-amz-date": stamp,
                        "x-amz-content-sha256": digest(body)})
        names = ";".join(sorted(headers))
        canonical_headers = "".join(k + ":" + headers[k].strip() + "\n" for k in sorted(headers))
        canonical = "\n".join((method, path, query, canonical_headers, names, digest(body)))
        scope = day + "/us-east-1/s3/aws4_request"
        to_sign = "AWS4-HMAC-SHA256\n" + stamp + "\n" + scope + "\n" + digest(canonical.encode())
        signing = ("AWS4" + SECRET).encode()
        for part in (day, "us-east-1", "s3", "aws4_request"):
            signing = hmac.new(signing, part.encode(), hashlib.sha256).digest()
        signature = hmac.new(signing, to_sign.encode(), hashlib.sha256).hexdigest()
        headers["authorization"] = ("AWS4-HMAC-SHA256 Credential=" + ACCESS + "/" + scope
                                     + ", SignedHeaders=" + names + ", Signature=" + signature)
    req = urllib.request.Request(ENDPOINT + path + ("?" + query if query else ""),
                                 data=body if method == "PUT" else None, headers=headers, method=method)
    with HTTP.open(req, timeout=15) as response:
        return response.read(), response.headers


def init():
    for attempt in range(60):
        try:
            with HTTP.open(ENDPOINT + "/minio/health/live", timeout=2) as response:
                if response.status == 200:
                    break
        except (urllib.error.URLError, TimeoutError):
            time.sleep(1)
    else:
        raise RuntimeError("Owned MinIO did not become healthy in 60 seconds")
    for bucket in (OBJECTS, SITE):
        try:
            request("PUT", bucket)
        except urllib.error.HTTPError as error:
            if error.code != 409 or b"BucketAlreadyOwnedByYou" not in error.read():
                raise
        policy = {"Version": "2012-10-17", "Statement": [{"Effect": "Allow", "Principal": {"AWS": ["*"]},
                  "Action": ["s3:GetObject"], "Resource": ["arn:aws:s3:::" + bucket + "/*"]}]}
        request("PUT", bucket, body=json.dumps(policy).encode(), media="application/json", query="policy=")
        # Anonymous callers may GET known keys, never list buckets or write.
        for method, key, query in (("GET", "", "list-type=2"), ("PUT", "anonymous-write-probe", "")):
            try:
                request(method, bucket, key, query=query, signed=False)
            except urllib.error.HTTPError as error:
                if error.code == 403:
                    continue
                raise
            raise RuntimeError("Anonymous operation unexpectedly authorized: " + method)
    print("MinIO healthy; two owned demo buckets initialized; anonymous list/write denied")


def put_verified(bucket, key, body, media):
    try:
        request("PUT", bucket, key, body, media, extra={"if-none-match": "*"})
    except urllib.error.HTTPError as error:
        if error.code != 412:
            raise
    actual, headers = request("GET", bucket, key)
    if actual != body or headers.get("Content-Type") != media:
        raise RuntimeError("Immutable bytes/MIME conflict: " + key)


def local_files(export):
    """Second transport-level check after the native Go closure verifier."""
    if export.is_symlink():
        raise ValueError("Export root is a symlink")
    manifest_path = export / "manifest.json"
    if manifest_path.is_symlink():
        raise ValueError("Manifest is a symlink")
    raw = manifest_path.read_bytes()
    manifest = json.loads(raw)
    if manifest.get("complete") is not True or manifest.get("closure", {}).get("complete") is not True:
        raise ValueError("Refusing missing/incomplete native publication manifest")
    if manifest.get("base_path") != "/current/":
        raise ValueError("Export must have base_path /current/; bytes will never be rewritten")
    expected = {}
    for artifact in manifest["artifacts"]:
        name, checksum = artifact["file"], artifact["digest"]
        path = pathlib.PurePosixPath(name)
        if (not name or name != str(path) or path.is_absolute() or ".." in path.parts
                or "\\" in name or name == "manifest.json" or name in expected):
            raise ValueError("Unsafe/duplicate artifact: " + name)
        if not re.fullmatch(r"sha256:[0-9a-f]{64}", checksum):
            raise ValueError("Invalid digest: " + name)
        expected[name] = checksum
    if "index.html" not in expected:
        raise ValueError("No exported index.html")
    actual = set()
    for path in export.rglob("*"):
        if path.is_symlink():
            raise ValueError("Export contains a symlink")
        if path.is_file():
            actual.add(path.relative_to(export).as_posix())
        elif not path.is_dir():
            raise ValueError("Export contains a special file")
    if actual != set(expected) | {"manifest.json"}:
        raise ValueError("File set differs from complete manifest")
    # Projection descriptors own MIME; concrete .bin objects use the transport
    # container MIME while their native response MIME remains in descriptors.
    media = {}
    for projection in manifest.get("projections", []):
        logical = urllib.parse.urlsplit(projection["path"]).path
        if not logical.startswith("/current/"):
            raise ValueError("Projection outside base")
        name = urllib.parse.unquote(logical[len("/current/"):])
        value = projection["descriptor"]["content_type"]
        if name in media and media[name] != value:
            raise ValueError("Conflicting projected MIME: " + name)
        media[name] = value
    types = {".html": "text/html; charset=utf-8", ".js": "text/javascript; charset=utf-8",
             ".css": "text/css; charset=utf-8", ".json": "application/json",
             ".bin": "application/octet-stream", ".svg": "image/svg+xml", ".png": "image/png",
             ".jpg": "image/jpeg", ".jpeg": "image/jpeg", ".gif": "image/gif", ".webp": "image/webp",
             ".ico": "image/x-icon", ".woff": "font/woff", ".woff2": "font/woff2",
             ".ttf": "font/ttf", ".otf": "font/otf", ".txt": "text/plain; charset=utf-8"}
    files = []
    for name, checksum in sorted(expected.items()):
        body = (export / name).read_bytes()
        if "sha256:" + digest(body) != checksum:
            raise ValueError("Artifact bytes differ from manifest: " + name)
        if name == ".nojekyll":
            # Native StaticEntries always publishes this exact empty marker.
            if body:
                raise ValueError("Native .nojekyll marker must be empty")
            value = "text/plain; charset=utf-8"
        else:
            value = media.get(name) or types.get(pathlib.PurePosixPath(name).suffix.lower())
        if not value:
            raise ValueError("No explicit MIME for artifact: " + name)
        files.append((name, checksum, value))
    files.append(("manifest.json", "sha256:" + digest(raw), "application/json"))
    return digest(raw), files


def file_map(namespace, bucket, prefix, names, unpublished=False):
    """Map nginx's once-decoded URI to escaped concrete S3 objects.

    Hex-escape punctuation and UTF-8 bytes, avoiding nginx interpolation and
    PCRE metacharacters. Plain nginx map string keys are case-insensitive.
    Concrete file names win over non-slash directory aliases.
    """
    routes = {"/" + namespace + "/" + name: name for name in names}
    for name in sorted(names):
        if name == "index.html" or name.endswith("/index.html"):
            directory = "/" + namespace + "/" + name[:-len("index.html")]
            routes.setdefault(directory, name)
            routes.setdefault(directory.rstrip("/"), name)
    default = "__unpublished__" if unpublished else ""
    lines = ['map $uri $' + namespace + '_object {', '  default "' + default + '";']
    for path, name in sorted(routes.items()):
        pattern = "".join(chr(byte) if chr(byte) in "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789/_-"
                          else "\\\\x%02x" % byte for byte in path.encode("utf-8"))
        concrete = "/" + bucket + "/" + urllib.parse.quote(prefix + name, safe="/-_.~")
        lines.append('  "~^' + pattern + '\\\\z" "' + concrete + '";')
    return "\n".join(lines + ["}", ""])


def nginx(*args):
    subprocess.run(["docker", "compose", "exec", "-T", "gateway", "nginx", *args], cwd=ROOT, check=True)


def atomic_write(target, content):
    stage = target.with_suffix(".next")
    stage.write_bytes(content)
    stage.chmod(0o644)
    stage.replace(target)


def activate_map(namespace, conf, verify):
    """One atomic include switch; all validation failures restore and reload old config."""
    target = ROOT / ".local/gateway" / (namespace + ".map.conf")
    old = target.read_bytes()
    atomic_write(target, conf.encode())
    try:
        nginx("-t")
        nginx("-s", "reload")
        verify()
    except Exception:
        atomic_write(target, old)
        nginx("-t")
        nginx("-s", "reload")
        raise


def verify_gateway(namespace, expected):
    for name, (body, media) in expected.items():
        url = "http://127.0.0.1:18080/" + namespace + "/" + urllib.parse.quote(name, safe="/")
        for attempt in range(30):
            try:
                with HTTP.open(url, timeout=5) as response:
                    if response.read() == body and response.headers.get("Content-Type") == media:
                        break
            except urllib.error.HTTPError:
                pass
            time.sleep(0.1)
        else:
            raise RuntimeError("Activated gateway did not serve exact bytes/MIME: " + name)


def upload_site(export):
    release, files = local_files(export)
    prefix = "releases/" + release + "/"
    probes = {}
    for name, checksum, media in files:
        body = (export / name).read_bytes()
        if "sha256:" + digest(body) != checksum:
            raise ValueError("Export changed during upload: " + name)
        put_verified(SITE, prefix + name, body, media)
        if name in ("index.html", "manifest.json"):
            probes[name] = (body, media)
    # Original manifest is last; no routing change until all remote GETs verify.
    conf = file_map("current", SITE, prefix, [name for name, _, _ in files])
    activate_map("current", conf, lambda: verify_gateway("current", probes))
    print(json.dumps({"release": release, "files_verified": len(files),
                      "url": "http://127.0.0.1:18080/current/"}))


MECHANICS_FIXTURES = {"index.html": (b"<!doctype html><title>Gateway mechanics only</title>\n<script src='./probe.js'></script>\n", "text/html; charset=utf-8"),
            "nested/index.html": (b"<!doctype html><title>Nested mechanics only</title>\n", "text/html; charset=utf-8"),
            "probe.js": (b"document.documentElement.dataset.storageProbe = 'ok';\n", "text/javascript; charset=utf-8"),
            "space name.txt": (b"exact space filename\n", "text/plain; charset=utf-8")}
for name in ("café 雪.txt", "literal%.txt", "literal%2e%2e.txt", "%2e%2e/literal.txt", "diagram%25.txt", "question?.txt", "hash#.txt",
             "Case.txt", "case.txt", 'quote"$;{}.txt'):
    MECHANICS_FIXTURES[name] = (("exact raw key: " + name + "\n").encode(), "text/plain; charset=utf-8")


def mechanics():
    # Labelled transport fixture only; never native output or /current/.
    fixtures = MECHANICS_FIXTURES
    for name, (body, media) in fixtures.items():
        put_verified(SITE, "mechanics/" + name, body, media)
        put_verified(OBJECTS, "hosted/mechanics/" + name, body, media)
    activate_map("mechanics", file_map("mechanics", SITE, "mechanics/", fixtures),
                 lambda: verify_gateway("mechanics", fixtures))
    for namespace in ("mechanics/", "hosted/mechanics/"):
        for name, stored in (("", "index.html"), ("nested/", "nested/index.html"),
                             ("probe.js", "probe.js"), ("space%20name.txt", "space name.txt")):
            with HTTP.open("http://127.0.0.1:18080/" + namespace + name, timeout=5) as response:
                body, media = fixtures[stored]
                if response.read() != body or response.headers.get("Content-Type") != media:
                    raise RuntimeError("Gateway changed fixture bytes/MIME: " + name)
                if response.headers.get("Content-Security-Policy") or response.headers.get("Content-Disposition"):
                    raise RuntimeError("S3 response header would block HTML execution")
    print("PASS: labelled mechanics fixtures in /mechanics/ and /hosted/mechanics/ exact GET bytes/MIME, directory indexes, escaped filename; no real export claimed")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("command", choices=("init", "upload-site", "mechanics"))
    parser.add_argument("export", nargs="?", type=pathlib.Path)
    args = parser.parse_args()
    if args.command == "init":
        init()
    elif args.command == "mechanics":
        mechanics()
    elif args.export:
        upload_site(args.export.absolute())
    else:
        parser.error("upload-site requires a completed export directory; use upload-site.sh for native verification")


if __name__ == "__main__":
    main()
