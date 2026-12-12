#!/usr/bin/env python3
"""Render the finite sync's explicit complete/partial report for CI."""
import json
import sys

with open(sys.argv[1], encoding="utf-8") as stream:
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
print("change-saga artifact verify ./artifact")
print("change-saga artifact inspect ./artifact")
print("```")
print()
print("Partial output is inspectable; a successful job does not assert full-Saga completion.")
