#!/usr/bin/env python3
"""Unpack a downloaded CI artifact; legacy expanded artifacts need no change."""
import hashlib
import json
from pathlib import Path, PurePosixPath
import shutil
import sys
import tarfile
import tempfile

NAME = "saga-bundle.tar.gz"


def unpack(root):
    root = Path(root)
    archive = root / NAME
    if not archive.exists():
        return {"packed": False}
    if (root / "manifest.json").exists():
        raise ValueError("refusing to merge a bundle with an existing manifest")
    checksum = (root / "saga-bundle.sha256").read_text().split()
    if len(checksum) != 2 or checksum[1] != NAME:
        raise ValueError("invalid bundle checksum record")
    digest = hashlib.sha256()
    with archive.open("rb") as source:
        for block in iter(lambda: source.read(1 << 20), b""):
            digest.update(block)
    if digest.hexdigest() != checksum[0]:
        raise ValueError("bundle checksum mismatch")
    # Extract into a fresh sibling before exposing any files. Only regular files
    # and directories are part of a portable publication; no links or devices.
    count = size = 0
    with tempfile.TemporaryDirectory(prefix="saga-unpack-", dir=root.parent) as temp:
        target = Path(temp)
        with tarfile.open(archive, "r:gz") as bundle:
            for entry in bundle:
                name = PurePosixPath(entry.name)
                if name.is_absolute() or ".." in name.parts or "\\" in entry.name or ":" in entry.name or not (entry.isfile() or entry.isdir()):
                    raise ValueError("invalid bundle path or file type")
                count += 1
                size += entry.size
                if count > 1_000_000 or size > 64 << 30:
                    raise ValueError("bundle exceeds extraction bound")
                path = target.joinpath(*name.parts)
                if entry.isdir():
                    path.mkdir(parents=True, exist_ok=True)
                else:
                    path.parent.mkdir(parents=True, exist_ok=True)
                    with bundle.extractfile(entry) as source, path.open("xb") as output:
                        shutil.copyfileobj(source, output, 1 << 20)
        if not (target / "manifest.json").is_file():
            raise ValueError("bundle has no manifest")
        children = list(target.iterdir())
        if any((root / child.name).exists() for child in children):
            raise ValueError("bundle collides with downloaded files")
        for child in children:
            child.rename(root / child.name)
    archive.unlink()
    (root / "saga-bundle.sha256").unlink()
    return {"packed": True, "entries": count, "bytes": size}


if __name__ == "__main__":
    print(json.dumps(unpack(Path(sys.argv[1]))))
