#!/usr/bin/env python3
"""Render the finite sync's explicit complete/partial report for CI."""
import json
import sys
import argparse

parser = argparse.ArgumentParser(description=__doc__)
parser.add_argument("manifest")
parser.add_argument("--require-complete", action="store_true")
args = parser.parse_args()
with open(args.manifest, encoding="utf-8") as stream:
    manifest = json.load(stream)
report = manifest.get("report", {})
progress = report.get("progress") or {}
discovery = progress.get("discovery") or {}
print("## Progressive Saga artifact")
print()
print("State:", "**complete**" if report.get("complete") else "**partial — preparation remains**")
print()
print("Commit:", report.get("saga_commit", "unknown"))
print("Elapsed:", round(report.get("elapsed_seconds", 0), 2), "seconds")
print("Publication records:", len(manifest.get("records", [])))
print("Discovered units:", discovery.get("discovered", "unknown"))
print("Completed units:", discovery.get("completed", "unknown"))
print("Queued/waiting/failed:", discovery.get("queued", "unknown"), "/", discovery.get("waiting", "unknown"), "/", discovery.get("failed", "unknown"))
print()
print("Download this run's `saga-…` artifact, unzip it, and run:")
print()
print("```sh")
print("python3 artifact/inspect_saga.py --verify")
print("python3 artifact/inspect_saga.py")
print("```")
print()
if report.get("complete"):
    print("All discovered preparation obligations are complete.")
else:
    print("This snapshot is incomplete. Saved output can be resumed, but is not a completed Saga.")
    if args.require_complete:
        sys.exit("Saga snapshot is incomplete; refusing a successful completion gate.")
