**Retrospective reconstruction.** This Task describes locally completed work. Its steps explain the chosen implementation; it is not an instruction to redo that work.

## Outcome and scope

Let an AI or person discover the authoring standards from normal help without already knowing a command or local skill filename.

## Starting code and resulting edits

The pinned references identify the committed starting point 24dce698191c. They do not pretend that the new working-tree implementation already existed in that commit.

- internal/cli/cli.go at 353-382: Baseline top-level help onboarding without an explicit Plan guide pointer.
- internal/cli/cli.go at 386-408: Shared subcommand help renderer.
- internal/cli/living_mutation.go at 128-141: Family help renderer used by Plans and Tasks.

Add a shared Plan/Task guidance pointer to top-level, family and authoring-subcommand help. Route to plan guide and plan guide --plan ID, and ship the full linked references through install-skill.

## Reconstructed implementation steps

1. State what the guide teaches and that selecting a Plan reports structural omissions.
2. Show actual invocations from top-level help and from Plan/Task family and authoring help.
3. Exclude plan guide itself from a redundant self-pointer; leave other command families unchanged.
4. Keep install-skill publishing the current bundled guidance and correct query descriptions.
5. Build bin/change-saga and inspect the executable that will serve this example, rather than assuming PATH resolves to it.

## Dependencies and assumptions

[teach-ready-tasks](urn:change-saga:change-saga:plan:readable-plans-retrospective:task:teach-ready-tasks)

R1 is a real rollout constraint: documentation bundled in an older executable does not update when the repository changes. This Task proves the local build, not a release or system installation.

## Verification and completion

Run help and shipped-skill contract tests. Invoke --help, plan --help, task --help, plan create --help, task add --help and task set --help; expect all six to show both guide invocations and exit 0.

**Observed after implementation:** All six help entry points were manually verified, relevant tests passed, and the rebuilt binary contains the updated authoring instructions. PATH still resolves to the older installed v0.9.1 build.

Completion means the behavior and invariants above are demonstrated, not merely that files changed or a worker reported done. The manager would review the diff and evidence against this outcome. This example was actually implemented by one agent; it does not invent worker assignments or commits.

## Sizing

A bounded help-discovery change, estimated at half a human developer day.
