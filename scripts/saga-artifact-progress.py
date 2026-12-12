#!/usr/bin/env python3
"""Run preparation with live stdout and a queryable GitHub Checks progress feed."""
import argparse
import json
import os
import signal
import subprocess
import time
from pathlib import Path
from urllib.request import Request, urlopen


def check_output(event):
    progress = event.get("progress") or {}
    discovery = progress.get("discovery") or {}
    activity = event.get("activity") or {}
    elapsed = int(event.get("elapsed_seconds", 0))
    state = event.get("state", "running")
    title = f"{state}: {progress.get('origin_accepted', 0)} accepted · {elapsed // 60}m {elapsed % 60}s"
    summary = [f"Updated: {event.get('at', 'starting')}",
               f"Pass: {event.get('pass', 0)}; stage: {progress.get('stage', 'starting')}",
               f"Local ready: {progress.get('local_ready', 0)}; origin accepted: {progress.get('origin_accepted', 0)}; reported incomplete: {progress.get('missing', 0)}."]
    if discovery:
        summary.append("Discovery at the last pass boundary: " + ", ".join(
            f"{key}={discovery.get(key, 'unknown')}" for key in
            ("discovered", "completed", "queued", "waiting", "failed", "enumerated")))
    else:
        summary.append("Discovery totals are not available until the first pass boundary.")
    for active in activity.get("active") or []:
        summary.append(f"Active: {active['stage']} ({int(active['elapsed_seconds'])}s).")
    counts = activity.get("counts") or {}
    if counts:
        summary.append("Cumulative counters: " + ", ".join(f"{k}={v}" for k, v in sorted(counts.items())))
    summary.append("Counts are observations, not a completion percentage. Completion requires the final full-Saga gate.")
    return {"title": title, "summary": "\n\n".join(summary)}


class Check:
    def __init__(self, env):
        self.token = env.get("GITHUB_TOKEN", "")
        self.repo = env.get("GITHUB_REPOSITORY", "")
        self.sha = env.get("SYNC_COMMIT", "")
        self.base = env.get("GITHUB_API_URL", "https://api.github.com")
        self.url = f"{env.get('GITHUB_SERVER_URL', 'https://github.com')}/{self.repo}/actions/runs/{env.get('GITHUB_RUN_ID', '')}"
        self.id = None
        self.enabled = bool(self.token and self.repo and self.sha)

    def update(self, event, conclusion=None):
        if not self.enabled:
            return
        try:
            data = {"name": "Saga publication progress",
                    "details_url": self.url, "status": "completed" if conclusion else "in_progress",
                    "output": check_output(event)}
            if not self.id:
                data["head_sha"] = self.sha
            if conclusion:
                data["conclusion"] = conclusion
            suffix = f"/{self.id}" if self.id else ""
            request = Request(f"{self.base}/repos/{self.repo}/check-runs{suffix}",
                              data=json.dumps(data).encode(), method="PATCH" if self.id else "POST",
                              headers={"Authorization": "Bearer " + self.token,
                                       "Content-Type": "application/json",
                                       "Accept": "application/vnd.github+json",
                                       "X-GitHub-Api-Version": "2022-11-28"})
            with urlopen(request, timeout=15) as response:
                self.id = json.load(response)["id"]
        except Exception:
            # Fork PRs can lack checks:write. Progress logging and preparation
            # continue even after a telemetry formatting error; never print
            # response bodies, headers or credentials.
            print("Live GitHub check unavailable; preparation stdout remains live.", flush=True)
            self.enabled = False


def read_event(path, commit, fallback):
    try:
        event = json.loads(path.read_text())
        if isinstance(event, dict) and event.get("version") == 1 and event.get("commit") == commit:
            return event
    except (OSError, ValueError):
        pass
    return fallback


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--file", type=Path, required=True)
    parser.add_argument("--check-interval", type=float, default=60)
    parser.add_argument("command", nargs=argparse.REMAINDER)
    args = parser.parse_args()
    command = args.command[1:] if args.command[:1] == ["--"] else args.command
    if not command:
        parser.error("preparation command required after --")
    if args.check_interval <= 0:
        parser.error("positive check interval required")
    check = Check(os.environ)
    event = {"state": "running"}
    check.update(event)
    # Only the progress wrapper needs this token, not the native renderer.
    child_env = dict(os.environ)
    child_env.pop("GITHUB_TOKEN", None)
    child = subprocess.Popen(command, env=child_env)
    cancelled = False

    def stop(signum, _frame):
        nonlocal cancelled
        cancelled = True
        child.send_signal(signum)

    signal.signal(signal.SIGTERM, stop)
    signal.signal(signal.SIGINT, stop)
    next_update = time.monotonic() + args.check_interval
    while child.poll() is None:
        try:
            child.wait(timeout=min(1, args.check_interval))
        except subprocess.TimeoutExpired:
            pass
        if child.poll() is not None:
            break
        if time.monotonic() >= next_update:
            event = read_event(args.file, check.sha, event)
            check.update(event)
            next_update = time.monotonic() + args.check_interval
    event = read_event(args.file, check.sha, event)
    conclusion = "cancelled" if cancelled else "success" if child.returncode == 0 and event.get("state") == "complete" else "failure"
    check.update(event, conclusion)
    return child.returncode


if __name__ == "__main__":
    raise SystemExit(main())
