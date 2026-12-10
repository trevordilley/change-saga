# Follow a Plan as its records change

Open an existing Plan's Tasks with Live enabled:

```sh
change-saga open --plan PLAN_ID --tasks --live change.saga
```

The Tasks view's **Live on / Live off** control follows or pauses canonical state
from that server. An operator maintains ordinary Saga records through the CLI
or schema-aware raw edits. No notification command or commit is required.
The selected server's working tree supplies updates, including uncommitted edits
where normally served. Other worktrees are not aggregated.

Changes update task titles, state, dependencies, readiness and checkpoint display
without reloading the page. Selection, the open drawer, camera, focus, scroll and
expanded details survive. Matching conditional reads do no browser rebuild.
Transient read failures retain the last state with a small disconnected indication
and retry. A missing Plan stops checks with a clear notice; turn Live on to retry
after the Plan returns. Unavailable openings and delivered Plans disable Live.
Off and navigation stop checks; a persisted browser page restoration resumes Live
when it was enabled. Pinned `--head` openings, delivered Plans and static
pages do not offer Live mode. `--against` comparisons with HEAD can still use
Live: the comparison supplies code context while the Plan follows the working tree.

A code commit never completes a Task, passes a checkpoint or assesses a human
expectation. Those remain explicit authored state under the existing rules.

## Local demonstration using the existing example

From the repository root, copy the illustrative example so edits stay disposable.
Build a local binary and serve the copy; no installed binary or repository records
are changed. When working in DevSwarm, run the build through a tracked bounded
oneshot and the server through a tracked service.

```sh
demo_root="$(mktemp -d)"
cp -R examples/offline/change.saga "$demo_root/change.saga"
GOTOOLCHAIN=go1.26.6 go build -o "$demo_root/change-saga" ./cmd/change-saga
printf 'Demo directory: %s\n' "$demo_root"
"$demo_root/change-saga" serve --addr 127.0.0.1:0 \
  --plan arrival-window --tasks --live "$demo_root/change.saga"
```

Open the printed Tasks URL. Select **Describe the bulletin and its uncertainty**,
pan or zoom, and expand a detail. In another terminal, set `demo_root` to the
printed demo directory, then author normal records:

```sh
"$demo_root/change-saga" task set --plan arrival-window --task describe-bulletin \
  --title "Describe bulletin uncertainty clearly" --state in_progress "$demo_root/change.saga"
"$demo_root/change-saga" task depend --plan arrival-window --task show-window \
  --on describe-bulletin "$demo_root/change.saga"
```

The title, state and dependency update while the selection and camera remain.
Editing the copied Task JSON with the matching schema works too. Turn Live off,
make another edit, and observe that the view stays paused until Live is enabled.
Marking the first Task done still leaves later work held by the human checkpoint;
this demo supplies no checkpoint pass or assessment.

The automated browser demonstration is runnable with:

```sh
npm ci --prefix e2e
GOTOOLCHAIN=go1.26.6 npm --prefix e2e test -- --grep 'Plan Live' --workers=1
```

It exercises real Chromium pages in light and dark, ordinary CLI and raw edits,
unchanged reads, preserved reading state, Off/navigation cleanup, failed reads and
empty Plans. These executions are verification of the implementation, not authored
historical Saga test-run records.
