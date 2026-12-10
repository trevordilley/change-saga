#!/usr/bin/env python3
"""Bounded transport checks. --gateway uses labelled fixtures in real MinIO only."""
import argparse
import contextlib
import io
import json
import pathlib
import tempfile
import urllib.error
import urllib.parse
from unittest import mock

import storage


def transport_checks():
    with tempfile.TemporaryDirectory(prefix="change-saga-minio-refusal-") as directory:
        root = pathlib.Path(directory)
        for manifest in (None, {"complete": False}, {"complete": True, "closure": {"complete": False}}):
            if manifest is not None:
                (root / "manifest.json").write_text(json.dumps(manifest))
            try:
                storage.local_files(root)
            except (FileNotFoundError, ValueError):
                continue
            raise AssertionError("missing/incomplete manifest accepted")

        # Synthetic transport table only, never passed off as a native export and
        # never uploaded to /current. Native Go verification stays in upload-site.sh.
        # The host filesystem may fold case/Unicode; paired-case/raw Unicode
        # keys are tested against actual MinIO below, without local aliases.
        files = {".nojekyll": b"", "index.html": b"old fixture", "nested/index.html": b"nested fixture",
                 "literal%2e%2e.txt": b"literal percent", "question?.txt": b"question",
                 "hash#.txt": b"hash", 'quote"$;{}.txt': b"config punctuation"}
        for name, body in files.items():
            path = root / name
            path.parent.mkdir(parents=True, exist_ok=True)
            path.write_bytes(body)
        manifest = {"complete": True, "closure": {"complete": True}, "base_path": "/current/",
                    "artifacts": [{"file": name, "digest": "sha256:" + storage.digest(body)}
                                  for name, body in files.items()]}
        original_manifest = json.dumps(manifest).encode()
        (root / "manifest.json").write_bytes(original_manifest)
        release, table = storage.local_files(root)
        assert {name for name, _, _ in table} == set(files) | {"manifest.json"}
        assert table[-1][0] == "manifest.json"
        assert next(row for row in table if row[0] == ".nojekyll") == (
            ".nojekyll", "sha256:e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855",
            "text/plain; charset=utf-8")

        # Fault each transfer including the manifest. No failed upload activates;
        # no transport operation changes the original source tree.
        for failure in range(len(table)):
            calls = []
            def fail_upload(bucket, key, body, media):
                calls.append((key, body))
                if len(calls) == failure + 1:
                    raise RuntimeError("injected remote upload/GET conflict")
            with mock.patch.object(storage, "put_verified", side_effect=fail_upload), \
                    mock.patch.object(storage, "activate_map") as activate:
                try:
                    storage.upload_site(root)
                except RuntimeError:
                    pass
                else:
                    raise AssertionError("injected failure was ignored")
                activate.assert_not_called()
        calls = []
        with mock.patch.object(storage, "put_verified", side_effect=lambda *args: calls.append(args)), \
                mock.patch.object(storage, "activate_map") as activate, contextlib.redirect_stdout(io.StringIO()):
            storage.upload_site(root)
            assert calls[-1][1] == "releases/" + release + "/manifest.json"
            assert calls[-1][2] == original_manifest
            assert activate.call_count == 1
        for name, body in files.items():
            assert (root / name).read_bytes() == body
        assert (root / "manifest.json").read_bytes() == original_manifest

        marker_upload = next(call for call in calls if call[1].endswith("/.nojekyll"))
        assert marker_upload[2:] == (b"", "text/plain; charset=utf-8")

        # Exact marker only: reject a mismatched hash, a nonempty marker even
        # with a matching hash, unknown extensions and unrelated dotfiles.
        for name, body, checksum, reason in (
                (".nojekyll", b"", "sha256:" + "0" * 64, "Artifact bytes differ"),
                (".nojekyll", b"not empty", "sha256:" + storage.digest(b"not empty"), "must be empty"),
                ("unknown.unrecognized", b"", "sha256:" + storage.digest(b""), "No explicit MIME"),
                (".unknown", b"", "sha256:" + storage.digest(b""), "No explicit MIME")):
            bad_manifest = json.loads(original_manifest)
            bad_manifest["artifacts"] = [a for a in bad_manifest["artifacts"] if a["file"] != ".nojekyll"]
            bad_manifest["artifacts"].append({"file": name, "digest": checksum})
            (root / ".nojekyll").unlink()
            (root / name).write_bytes(body)
            (root / "manifest.json").write_text(json.dumps(bad_manifest))
            with mock.patch.object(storage, "put_verified") as put, mock.patch.object(storage, "activate_map") as activate:
                try:
                    storage.upload_site(root)
                except ValueError as error:
                    assert reason in str(error), str(error)
                else:
                    raise AssertionError("invalid marker/unknown MIME accepted: " + name)
                put.assert_not_called()
                activate.assert_not_called()
            (root / name).unlink()
            (root / ".nojekyll").write_bytes(b"")
            (root / "manifest.json").write_bytes(original_manifest)
        assert storage.local_files(root) == (release, table)

        # Validate rollback on nginx test, reload, and post-reload probe failure.
        gateway = root / ".local/gateway"
        gateway.mkdir(parents=True)
        target = gateway / "current.map.conf"
        for failing_call in (1, 2, 3):
            target.write_bytes(b"previous config\n")
            count = 0
            def step(*args):
                nonlocal count
                count += 1
                if count == failing_call:
                    raise RuntimeError("injected activation failure")
            with mock.patch.object(storage, "ROOT", root), mock.patch.object(storage, "nginx", side_effect=step):
                try:
                    storage.activate_map("current", "next config\n", step)
                except RuntimeError:
                    pass
                else:
                    raise AssertionError("activation failure was ignored")
            assert target.read_bytes() == b"previous config\n"
            assert count == failing_call + 2  # restored configuration tested and reloaded
    print("PASS: exact empty .nojekyll bytes/digest/MIME; corrupt/nonempty marker and unknown MIME refused; transport refusal; original manifest last; all upload failures leave routing unchanged; test/reload/probe rollback; source bytes unchanged")


def gateway_request(path, expected=None, media=None, method="GET", status=200):
    request = storage.urllib.request.Request("http://127.0.0.1:18080" + path, method=method)
    try:
        response = storage.HTTP.open(request, timeout=5)
    except urllib.error.HTTPError as error:
        assert error.code == status, (path, method, error.code, status, error.read())
        return error.headers
    with response:
        assert response.geturl() == request.full_url, (path, "unexpected browser-visible redirect", response.geturl())
        assert response.status == status, (path, method, response.status, status)
        body = response.read()
        if expected is not None:
            assert body == (b"" if method == "HEAD" else expected), (path, method, body, expected)
            assert response.headers.get("Content-Length") == str(len(expected))
        if media:
            assert response.headers.get("Content-Type") == media, (path, response.headers)
        return response.headers


def gateway_checks():
    storage.mechanics()
    fixtures = storage.MECHANICS_FIXTURES
    queries = ("", "?visitor=one&visitor=two", "?versionId=visitor-state",
               "?versionId=one&versionId=two&response-content-type=application/json&uploads&partNumber=99")
    for namespace in ("mechanics", "hosted/mechanics"):
        aliases = {"": "index.html", "/": "index.html", "/nested": "nested/index.html",
                   "/nested/": "nested/index.html"}
        aliases.update({"/" + urllib.parse.quote(name, safe="/"): name for name in fixtures})
        for suffix, name in aliases.items():
            # /hosted/mechanics is a generic direct key plus bounded index fallback.
            for query in queries:
                for method in ("GET", "HEAD"):
                    body, media = fixtures[name]
                    headers = gateway_request("/" + namespace + suffix + query, body, media, method)
                    assert not headers.get("Content-Security-Policy")
                    assert not headers.get("Content-Disposition")
        for name in ("missing", "NESTED", "CASE.txt", "nested/missing", "literal..txt", "literal.txt", "diagram%25.txt", "caf%C3%89%20%E9%9B%AA.txt"):
            for query in queries:
                for method in ("GET", "HEAD"):
                    gateway_request("/" + namespace + "/" + name + query, method=method, status=404)
        for method in ("POST", "PUT", "PATCH", "DELETE", "OPTIONS"):
            gateway_request("/" + namespace + "/probe.js?versionId=visitor-state", method=method, status=403)

    # Real nginx rejection and post-reload verification failure must each
    # restore the previous mechanics map, with no active source edits.
    target = storage.ROOT / ".local/gateway/mechanics.map.conf"
    previous = target.read_bytes()
    print("Checking expected nginx config rejection and post-reload probe rollback", flush=True)
    for conf in ("invalid_nginx_directive;\n",
                 storage.file_map("mechanics", storage.SITE, "mechanics/not-present/", fixtures)):
        def fail_probe():
            raise RuntimeError("injected post-reload byte-verification failure")
        try:
            storage.activate_map("mechanics", conf, fail_probe)
        except (RuntimeError, storage.subprocess.CalledProcessError):
            pass
        else:
            raise AssertionError("invalid activation unexpectedly succeeded")
        assert target.read_bytes() == previous
        storage.verify_gateway("mechanics", fixtures)

    # /shared is strictly opaque: bytes, MIME, and S3 response headers unchanged.
    for name in fixtures:
        raw_key = "mechanics-opaque/" + name
        body, media = fixtures[name]
        storage.put_verified(storage.OBJECTS, raw_key, body, media)
        _, direct_headers = storage.request("GET", storage.OBJECTS, raw_key, signed=False)
        path = "/shared/" + urllib.parse.quote(raw_key, safe="/")
        for query in queries:
            for method in ("GET", "HEAD"):
                headers = gateway_request(path + query, body, media, method)
                for header in ("Content-Security-Policy", "X-Frame-Options", "Content-Disposition"):
                    assert headers.get(header) == direct_headers.get(header), (path, header)
    for method in ("GET", "HEAD"):
        gateway_request("/shared/mechanics-opaque/missing?versionId=visitor", method=method, status=404)
        gateway_request("/shared/mechanics-opaque/?versionId=visitor", method=method, status=404)
    for method in ("POST", "PUT", "DELETE"):
        gateway_request("/shared/mechanics-opaque/Case.txt", method=method, status=403)
    # Encoded namespace aliases cannot fall through to a proxy with an empty
    # replacement URI (which could otherwise retain visitor query arguments).
    for path in ("/%73hared/mechanics-opaque/Case.txt", "/%68osted/mechanics/index.html"):
        for method in ("GET", "HEAD"):
            gateway_request(path + "?versionId=visitor-state", method=method, status=404)
    gateway_request("/current/", status=503)
    print("PASS: real MinIO + nginx only; labelled mechanics GET/HEAD exact bytes/MIME; slash/nonslash/index; repeated visitor/S3 queries ignored; Unicode/space/literal % ? # %2e%2e/config punctuation; case distinctions/wrong-case; 404s; methods denied; shared headers unchanged; /current remains unpublished 503")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--gateway", action="store_true")
    args = parser.parse_args()
    transport_checks()
    if args.gateway:
        gateway_checks()
