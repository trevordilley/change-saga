#!/usr/bin/env python3
"""Create an isolated synthetic Quality demo; emit scripts, never execute them."""
import argparse
import hashlib
import json
from pathlib import Path
import subprocess

parser = argparse.ArgumentParser(description=__doc__)
parser.add_argument("--cli", required=True, type=Path, help="locally built change-saga binary")
parser.add_argument("--output", required=True, type=Path, help="new directory (must not already exist)")
args = parser.parse_args()
cli = args.cli.resolve()
root = args.output.resolve()
root.mkdir(parents=True, exist_ok=False)
saga = root / "change.saga"


def run(*argv):
    return subprocess.check_output([str(x) for x in argv], cwd=root, text=True).strip()


def git(*argv):
    return run("git", *argv)


def author(*argv):
    return run(cli, *argv, saga)


git("init", "-b", "main")
git("config", "user.name", "Synthetic Quality Demo")
git("config", "user.email", "quality-demo@example.invalid")
git("remote", "add", "origin", "https://example.invalid/quality-demo.git")
(root / "app.txt").write_text("old fixture\n")
(root / "smoke.sh").write_text('#!/bin/sh\n# Synthetic fixture assertion, not a product test.\n[ "$(cat app.txt)" = "new fixture" ]\n')
git("add", "app.txt", "smoke.sh")
git("commit", "-m", "Synthetic baseline")
base = git("rev-parse", "HEAD")
(root / "app.txt").write_text("new fixture\n")
git("add", "app.txt")
git("commit", "-m", "Synthetic fixture change")
head = git("rev-parse", "HEAD")
author("init", "--repo", root, "--id", "quality-demo", "--title", "Quality execution demo")
author("feature", "add", "--id", "verification", "--title", "Synthetic verification")
author("persona", "add", "--id", "reader", "--name", "Demo reader", "--description", "Inspects synthetic test selection")
for story_id, title, criteria in [
    ("fixture", "Verify the fixture", ["value=The fixture has the expected value", "empty=An empty fixture is rejected"]),
    ("uncovered", "A deliberately uncovered outcome", ["missing=This synthetic outcome has no case"]),
]:
    argv = ["story", "add", "--feature", "verification", "--id", story_id,
            "--title", title, "--statement", "As a demo reader I can inspect this synthetic outcome",
            "--persona", "urn:change-saga:quality-demo:persona:reader"]
    for criterion in criteria:
        argv += ["--criterion", criterion]
    author(*argv)
    author("story", "set-state", "--story", f"urn:change-saga:quality-demo:story:{story_id}", "--state", "accepted")
test = "urn:change-saga:quality-demo:test-case:fixture-value"
criterion = "urn:change-saga:quality-demo:story:fixture:criterion:value"
author("quality", "test-case", "add", "--id", "fixture-value",
       "--title", "Inspect the fixture value",  "--kind", "positive",
       "--step", json.dumps({"id": "assert", "action": "Read the fixture", "expected_result": "Its value is expected", "criteria": [criterion]}),
       "--expected-result", "The synthetic fixture has the expected value")
author("relation", "add", "--feature", "verification", "--id", "verifies-value", "--type", "verifies",
       "--from", test, "--to", criterion, "--rationale", "The synthetic assertion checks this value")
for role, location in [("test_implementation", f"{head}:smoke.sh#L3"), ("implementation_under_test", f"{head}:app.txt")]:
    author("quality", "evidence", "add", "--test", test, "--step", "assert", "--role", role, "--code", location, "--repo", root)
case = json.loads(run(cli, "query", "quality", "--saga", saga))["data"]["test_cases"][0]
execution = {
    "$schema": "https://changesaga.dev/schema/v5/test-bank.schema.json",
    "version": 5,
    "template": '#!/bin/sh\n# {{.Bank.Title}}\n{{range .Gaps}}# {{.Code}}: {{.Target}} — {{.Message}}\n{{end}}saga_source_root=$PWD\n(\nset -e\n{{range .Blocks}}# {{.Kind}}: {{.ID}}\n{{if .Prose}}{{range lines .Prose}}# {{.}}\n{{end}}{{end}}{{if and .Current .Shell}}{{if .Cwd}}(\ncd "$saga_source_root"/{{shquote .Cwd}}\n{{.Shell}}\n)\n{{else}}{{.Shell}}\n{{end}}{{end}}{{end}})\nsaga_execution_status=$?\nif [ "$saga_execution_status" -ne 0 ]; then exit "$saga_execution_status"; fi\n',
    "id": "posix",
    "platform": "posix",
    "runtime": "POSIX sh",
    "tests": [{"id": "fixture-suite", "title": "Synthetic fixture suite", "level": "e2e",
               "cases": [{"test_case": test, "test_revision": case["content_digest"]}],
               "code": [{"commit": head, "path": "smoke.sh", "digest": "sha256:" + hashlib.sha256((root / "smoke.sh").read_bytes()).hexdigest()}],
               "implementation_under_test": [{"commit": head, "path": "app.txt", "digest": "sha256:" + hashlib.sha256((root / "app.txt").read_bytes()).hexdigest()}]}],
    "title": "Run the synthetic fixture suite",
    "blocks": [
        {"id": "requirements", "kind": "instructions", "prose": "This isolated demo uses POSIX sh. Real projects can call .NET, Java, Node, or a checked-in wrapper. The fixture is synthetic; no product outcome or run result is asserted."},
        {"id": "setup", "kind": "setup", "prose": "Environment is local to this document's shell session.", "shell": "export APP_ENV=quality-demo"},
        {"id": "fixture-suite", "kind": "invocation", "cwd": ".", "prose": "A suite or label command can map several canonical cases. This example maps one explicit E2E case.", "shell": "sh ./smoke.sh", "automated_tests": ["fixture-suite"]},
        {"id": "manual-requirements", "kind": "instructions", "prose": "The empty-fixture and uncovered-story criteria are deliberate coverage gaps. Adding a unit case would improve definition coverage without implying E2E coverage."},
    ],
}
(root / "execution.json").write_text(json.dumps(execution, indent=2) + "\n")
author("quality", "bank", "set", "--from", root / "execution.json")
# Missing sibling criteria deliberately produce partial output.
result = subprocess.run([str(cli), "quality", "exec", "--against", base, "--head", head,
                         "--repo", str(root), str(saga)], cwd=root,
                        text=True, capture_output=True, check=False)
if result.returncode not in (0, 3):
    raise RuntimeError(result.stderr or result.stdout)
(root / "selected-tests.sh").write_text(result.stdout)
(root / "coverage.json").write_text(author("quality", "coverage", "--repo", root, "--json") + "\n")
print(json.dumps({"root": str(root), "base": base, "head": head,
                  "script": str(root / "selected-tests.sh"), "script_executed": False,
                  "reader_command": [str(cli), "serve", "--addr", "127.0.0.1:7462", "--repo", str(root), str(saga)],
                  "reader_path": "/quality/banks/posix"}, indent=2))
