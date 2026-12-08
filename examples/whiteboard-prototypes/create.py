#!/usr/bin/env python3
"""Create an isolated runnable example through the public Saga authoring tools."""
import argparse
import json
from pathlib import Path
import shutil
import subprocess


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--binary", required=True, type=Path)
    parser.add_argument("--output", required=True, type=Path, help="new directory; never overwritten")
    args = parser.parse_args()
    binary = args.binary.resolve(strict=True)
    output = args.output.resolve()
    output.mkdir(parents=True, exist_ok=False)
    repo = output / "repository"
    repo.mkdir()
    shutil.copytree(Path(__file__).parent / "counter", repo / "counter")
    saga = repo / "demo.saga"

    def git(*command):
        return subprocess.check_output(["git", "-C", str(repo), *command], text=True).strip()

    def run(*command):
        return subprocess.check_output([str(binary), *map(str, command)], cwd=repo, text=True)

    git("init", "-b", "main")
    git("config", "user.name", "Saga example")
    git("config", "user.email", "example@example.test")
    git("config", "commit.gpgsign", "false")
    git("add", ".")
    git("commit", "-m", "Save working counter source")
    commit = git("rev-parse", "HEAD")
    run("init", "--repo", repo, "--allow-local-repository", "--id", "prototype-demo", "--title", "Interactive architecture example", saga)
    run("feature", "add", "--id", "counter", "--title", "Example counter", saga)
    story = "urn:change-saga:prototype-demo:story:try-counter"
    run("story", "add", "--feature", "counter", "--id", "try-counter", "--title", "Try the example counter", "--statement", "As an example reader, I can count an event and reset the counter.", "--criterion", "increment=Add event increases the displayed count by one.", saga)
    story_pin = json.loads(run("query", "requirements", "--saga", saga, "--requirement", story))["data"]["requirements"][0]["content_digest"]
    pins = {}
    for id_, title in [("packaged", "Packaged event counter"), ("repository", "Repository event counter")]:
        if id_ == "packaged":
            run("prototype", "add-html", "--feature", "counter", "--id", id_, "--title", title, "--state", "ready", "--source", repo / "counter", saga)
        else:
            run("prototype", "add", "--feature", "counter", "--id", id_, "--title", title, "--state", "ready", "--path", "counter/index.html", "--root", "counter", "--repo", repo, saga)
        record = json.loads(run("query", "prototype", "--saga", saga, "--prototype", id_, "--repo", repo))["data"]["prototype"]
        pins[id_] = {"target": record["target"], "revision": record["content_digest"]}
        run("prototype", "annotate", "--prototype", record["target"], "--id", id_ + "-increment", "--target", story + ":criterion:increment", "--prototype-definition-digest", record["content_digest"], "--story-content-digest", story_pin, "--element-id", "add", "--rationale", "The Add event button demonstrates the example counter criterion.", saga)
    board = {"version": 1, "width": 2400, "height": 1400, "styles": {
        "title": {"fill": "none", "stroke": "none", "ink": "@diagram-title-ink", "stroke_width": 1, "font_size": 54},
        "normal": {"fill": "@diagram-normal-fill", "stroke": "@diagram-normal-stroke", "ink": "@diagram-normal-ink", "stroke_width": 2, "font_size": 32},
        "primary": {"fill": "@diagram-primary-fill", "stroke": "@diagram-primary-stroke", "ink": "@diagram-primary-ink", "stroke_width": 2, "font_size": 42}
    }, "elements": [
        {"id": "title", "kind": "text", "label": "Try the architecture in place", "x": 100, "y": 100, "width": 2100, "height": 90, "style": "title"},
        {"id": "intro", "kind": "text", "label": "Both counters run automatically. Navigate canvas lets you pan over them without resetting their state.", "x": 100, "y": 200, "width": 2100, "height": 70, "style": "normal"},
        *[{"id": id_, "kind": "prototype", "label": title, "summary": summary, "x": x, "y": 380, "width": 900, "height": 650, "style": "primary", "source": pins[id_]} for id_, title, summary, x in [
            ("packaged", "Packaged event counter", "HTML, CSS and JavaScript saved inside this Saga.", 100),
            ("repository", "Repository event counter", "The same working app, read from its exact source commit.", 1300)]],
        {"id": "state", "kind": "node", "shape": "rect", "label": "Each sandbox owns its temporary count", "x": 780, "y": 1160, "width": 840, "height": 150, "style": "normal", "note": "This is a toy example. The counter runs locally; no state is stored when a session exits.", "evidence": [{"commit": commit, "path": "counter/counter.js", "note": "The example event handlers."}]},
        {"id": "runs", "kind": "connection", "from": "packaged", "to": "state", "style": "normal"},
        {"id": "also-runs", "kind": "connection", "from": "repository", "to": "state", "style": "normal"}
    ]}
    board_file = output / "architecture.json"
    board_file.write_text(json.dumps(board, indent=2) + "\n")
    run("whiteboard", "publish", "--id", "architecture", "--name", "Interactive architecture", "--from", board_file, "--repo", repo, saga)
    run("whiteboard", "check", "--id", "architecture", saga)
    git("add", ".")
    git("commit", "-m", "Publish example prototypes, annotations and whiteboard")
    print(f"Created {saga}\nRun:\n{binary} serve --addr 127.0.0.1:4321 --repo {repo} {saga}\nOpen http://127.0.0.1:4321/technical/whiteboards/architecture")


if __name__ == "__main__":
    main()
