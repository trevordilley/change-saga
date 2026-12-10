## Defining work and deciding it is done {#quality-begins-with-an-explanation-a-person-can-judge}

Definition of Done covers the path from identifying something to work on to considering that work complete. Each kind of work needs an understandable account of both ends: how it becomes defined work, and what must happen before it is done. The workflow should carry the necessary meaning with as little ceremony as possible.

This repository's contributor guidance distinguishes review material from a human decision and treats coverage as an omission check. An explanation and its supporting evidence help a person judge the work; they do not make that judgment automatically.

## Work kinds {#connected-iterations}

Follow the workflow for the kind of work being considered:

- [Features](urn:change-saga:change-saga:fragment:change-saga-done-features) — define the capability and user outcome, then describe what makes its delivery complete.
- [Tasks](urn:change-saga:change-saga:fragment:change-saga-done-tasks) — define a bounded piece of work and the completion expectations for it.
- [Bugs](urn:change-saga:change-saga:fragment:change-saga-done-bugs) — define the problem and expected behavior, then describe what establishes the fix.

The child pages separate existing repository guidance from workflow rules still to be supplied. The README already connects personas and stories through design or tests to exact code, with focused records that support parallel contributions. Contributor guidance asks for focused changes and checkable behavior.

## Verification supports completion {#verify-behavior-with-the-right-checks}

CONTRIBUTING asks for formatting, vet, race-enabled Go tests and a build, with additional checks for the affected scripts, workflows, reader or documentation. A bug fix should include a regression test. CI pins its Go patch and bounds test concurrency. The current E2E workflow selects Chromium; the older contributor summary's three-browser CI description is broader than that executable configuration. These describe existing verification practice, without claiming a run passed or assigning new completion gates to every work kind.

## Keep shared contracts coherent {#keep-the-format-and-its-readers-coherent}

A format change includes SPEC, schemas, implementation, tests, CLI discovery, a compatibility account and a Format-marked changelog entry. Git owns content history. Preserve identities and the meaning of actual review decisions, comments and verification outcomes while updating current explanations.

## Keep evidence current {#keep-documented-knowledge-current-without-manufacturing-evidence}

The repository's CI health job checks documented knowledge. A changed source pin calls for reassessment of the source and its explanation. Refresh the affected evidence deliberately; a blanket repin cannot establish that the explanation still holds. A test definition describes a check, while a recorded run describes an execution that actually occurred.

## Acceptance is a real decision {#human-review-owns-acceptance}

Existing governance gives ordinary changes one maintainer's approval and requires explicit maintainer agreement for a format change. Contributor guidance permits a clear PR description and makes a review deck optional. These are documented repository responsibilities; the child workflows will state any additional work-kind completion expectations once supplied.

## Tool mappings and open workflow rules {#state-the-limits-of-repository-evidence}

A work-kind workflow may correspond to a Jira workflow or another operational system. The guidance should explain the meaning of the process and reference its actual configuration when available. No Jira workflow, status mapping or transition authority has been supplied for these pages. Entry rules, completion expectations and exceptions remain open on each child page.

Repository files also do not prove that hosted branch protection, required checks or release environment reviewers are enabled. Read [Version Control Strategy](urn:change-saga:change-saga:deck:version-control-strategy), [Reviewing Work](urn:change-saga:change-saga:deck:reviewing-work) and [Releasing Work](urn:change-saga:change-saga:deck:releasing-work) for the supported operational detail.
