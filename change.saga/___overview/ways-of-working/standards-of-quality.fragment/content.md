## Quality begins with an explanation a person can judge {#quality-begins-with-an-explanation-a-person-can-judge}

Change Saga's contributor guidance puts two commitments ahead of feature breadth: the application authors review material rather than conducting review, and the core stays deterministic, dependency-light and local. A useful change makes its behavior, intent and limits understandable to the person deciding whether to accept it. Coverage can reveal an omission; it cannot certify that an explanation is correct. Automated findings, quality scores and machine approvals are expressly outside the documented product scope.

That distinction shapes our standard for documentation too. Explain what the code actually does, attach evidence to the precise claim it supports, and keep an unknown or proposed policy visibly uncertain. A drawing, a complete mapping or a schema pass is evidence of one property, not proof of the whole change.

## Verify behavior with the right checks {#verify-behavior-with-the-right-checks}

CONTRIBUTING asks contributors to run formatting, vet, race-enabled Go tests and a build before pushing. A bug fix should include the regression test that would have caught it. Changes to scripts or workflows add shell, workflow-policy, installer and release-build checks; renderer changes add real-browser tests; documentation receives an offline relative-link check. These are documented expectations, not a claim that any particular commit has passed them.

The CI mechanism pins its Go patch through `.go-version`, uses `GOTOOLCHAIN=local`, and runs the suite on Linux, macOS and Windows, with race detection on Linux and macOS. It bounds package/test concurrency and preserves per-test JSON progress. The exact toolchain matters: reproduce a failure with the pinned version before attributing it to application behavior. There is no repository-wide numeric coverage, latency or defect target stated in this contributor checklist.

Browser coverage needs the same precision. The current E2E workflow runs Chromium, including a serial navigation regression and repeated critical mutation flows. Firefox and WebKit remain available in local Playwright configuration. CONTRIBUTING's older summary table describes three CI browsers; the executable workflow currently selects one. Do not promise the larger matrix on that table alone.

## Keep the format and its readers coherent {#keep-the-format-and-its-readers-coherent}

A format change must arrive as one coherent change containing SPEC, schemas, implementation, tests and a written compatibility account, with a Format-marked changelog entry. The contract includes CLI discovery: `change-saga spec` must stay in step. Tell an author what an older reader will do, whether a newer reader accepts an existing Saga, and whether migration is required. Never erase unsupported data merely to obtain a successful load.

Git owns content history. Current documentation may be edited, while actual review decisions, comments and verification outcomes retain their recorded meaning. Deterministic identifiers and iteration make authored records mergeable; timestamps belong to events that really happened. Preserve these facts when revising an explanation.

## Keep documented knowledge current without manufacturing evidence {#keep-documented-knowledge-current-without-manufacturing-evidence}

This repository's `change.saga` is the showcase. Its CI health job checks that documented knowledge is not stale or broken, building the CLI from the commit under test and resolving pins with full history. For pull requests, that job runs when the target is the default branch; an integration branch defers reconciliation until its own pull request. This is a repository policy expressed in CI, not a universal requirement to document everything in every Saga.

A changed pin calls for reassessment: read the changed source and the dependent explanation, then update only the evidence or wording whose meaning has changed. Blanket repinning defeats the reason the references are exact. New tests are definitions until actually run, and a successful run says only what that execution observed.

## Human review owns acceptance {#human-review-owns-acceptance}

Governance gives ordinary changes one maintainer's approval and requires explicit maintainer agreement for an on-disk format change. Contributors supply a checkable behavior change, its reason and verification steps through the PR template. A large change may include a review deck and affected living documentation, but contributor guidance explicitly accepts a plain, clear PR description. No file inspected here establishes a mandatory Saga review deck on every PR.

The reader's own quality matters: renderer guidance asks for quiet shared chrome, stable deep links, readable evidence, and a clear boundary between application language and storage terminology. Read the changed essay and slides at normal size in both themes; schema and mechanical checks cannot establish whether the story teaches the workflow.

## State the limits of repository evidence {#state-the-limits-of-repository-evidence}

The files define intended responsibilities and executable mechanisms. They do not prove that branch protection, required status checks, tag rulesets, immutable releases or signing-environment reviewers are enabled in GitHub. Release guidance asks the repository owner to configure those controls. Their actual settings, a release's signing state and any human approval must be checked when relevant, not inferred from a YAML declaration or this essay.

Read [Version Control Strategy](urn:change-saga:change-saga:deck:version-control-strategy), [Reviewing Work](urn:change-saga:change-saga:deck:reviewing-work) and [Releasing Work](urn:change-saga:change-saga:deck:releasing-work) for the sequences and recovery behavior supported by these sources.
