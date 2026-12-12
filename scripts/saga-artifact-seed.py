#!/usr/bin/env python3
"""Normalize a recovery journal for its original, unmodified renderer binary."""
import argparse
import json
from pathlib import Path
import re


def prepare(root, target, producer, limit=64 * 1024 * 1024):
    path = root / "manifest.json"
    manifest = json.loads(path.read_bytes())
    report = manifest["report"]
    if manifest.get("version") != 1 or report.get("saga_commit") != target or report.get("source_commit") != target:
        raise ValueError("recovery seed commit/format mismatch")
    metadata = root / "producer.json"
    if metadata.exists():
        producer = json.loads(metadata.read_text())["commit"]
    if not re.fullmatch("[0-9a-f]{40}", producer):
        raise ValueError("recovery producer must name an exact commit")
    context = (report.get("progress") or {}).get("context")
    frontiers = manifest.get("frontiers") or {}
    # Only scheduling metadata for this context is needed. All immutable wire
    # records/blobs remain unchanged; auxiliary profiling remains in trace files.
    manifest["frontiers"] = {context: frontiers[context]} if context in frontiers else {}
    (root / "seed-report.json").write_text(json.dumps(report, separators=(",", ":")))
    report.pop("diagnostics", None)
    report.pop("units", None)
    data = json.dumps(manifest, separators=(",", ":")).encode()
    if len(data) > limit:
        raise ValueError("recovery metadata does not fit the original renderer's reader bound")
    tmp = path.with_suffix(".tmp")
    tmp.write_bytes(data)
    tmp.replace(path)
    metadata.write_text(json.dumps({"version": 1, "commit": producer}))
    return {"producer_commit": producer, "context": context, "records": len(manifest["records"]), "manifest_bytes": len(data)}


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("root", type=Path)
    parser.add_argument("target")
    parser.add_argument("producer")
    args = parser.parse_args()
    print(json.dumps(prepare(args.root, args.target, args.producer)))
