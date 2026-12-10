#!/usr/bin/env python3
"""Bounded refusal checks; no render, full export, authored Saga or AWS access."""
import json
import pathlib
import tempfile
import storage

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
print("PASS: upload transport refuses missing/incomplete publication manifests")
