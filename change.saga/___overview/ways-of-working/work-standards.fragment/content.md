## Make the work understandable across disciplines {#quality-begins-with-an-explanation-a-person-can-judge}

Definition of Done is the shared ground for cross-discipline iteration: the general things we define and know before and while changing the product. Make the intended outcome, the current understanding and the open questions legible to everyone contributing. Product intent, design decisions, implementation and verification should help explain the same change.

This repository's README describes a connected path from personas and stories through design or tests to exact code. Use that path to carry context between disciplines: who benefits, what behavior matters, why the design fits and what the evidence establishes. Revise the explanation as understanding develops, keeping a proposal or unknown visibly distinct from an implemented fact.

Change Saga's contributor guidance puts two commitments ahead of feature breadth: the application authors review material rather than conducting review, and the core stays deterministic, dependency-light and local. A useful change makes its behavior, intent and limits understandable to the person deciding whether to accept it. Coverage can reveal an omission; it cannot certify that an explanation is correct. Automated findings, quality scores and machine approvals are expressly outside the documented product scope.

That distinction shapes the shared documentation too. Explain what the code actually does, attach evidence to the precise claim it supports, and keep an unknown or proposed policy visibly uncertain. A drawing, a complete mapping or a schema pass is evidence of one property, not proof of the whole change.

## Keep each iteration connected and focused {#connected-iterations}

Use the connected account of the product to carry work between disciplines. Personas and stories keep user value visible; designs explain the approach; implementation and verification give people something concrete to inspect. As an iteration changes the understanding, update the affected explanation and make the remaining questions explicit.

The README describes stories, prototypes, designs, test cases and work items as focused records that separate authors can work on in parallel. CONTRIBUTING asks for one logical change per commit, an explanation of why, and a PR description expressed in checkable behavior. Together these support small, understandable contributions that can be combined without losing their purpose.

At a handoff, explain what changed, why, what was checked and what remains unresolved. A concrete example, prototype or exact source range helps the next person continue the reasoning. Keep proposals, implemented behavior and observed results distinguishable as the work develops.

## Make verification part of the iteration {#verify-behavior-with-the-right-checks}

CONTRIBUTING asks contributors to run formatting, vet, race-enabled Go tests and a build before pushing. A bug fix should include the regression test that would have caught it. Changes to scripts or workflows add shell, workflow-policy, installer and release-build checks; renderer changes add real-browser tests; documentation receives an offline relative-link check. These are documented expectations, not a claim that any particular commit has passed them.

The CI mechanism pins its Go patch through `.go-version`, uses `GOTOOLCHAIN=local`, and runs the suite on Linux, macOS and Windows, with race detection on Linux and macOS. It bounds package/test concurrency and preserves per-test JSON progress. The exact toolchain matters: reproduce a failure with the pinned version before attributing it to application behavior. There is no repository-wide numeric coverage, latency or defect target stated in this contributor checklist.

Browser coverage needs the same precision. The current E2E workflow runs Chromium, including a serial navigation regression and repeated critical mutation flows. Firefox and WebKit remain available in local Playwright configuration. CONTRIBUTING's older summary table describes three CI browsers; the executable workflow currently selects one. Do not promise the larger matrix on that table alone.

## Keep shared contracts and their readers coherent {#keep-the-format-and-its-readers-coherent}

A format change must arrive as one coherent change containing SPEC, schemas, implementation, tests and a written compatibility account, with a Format-marked changelog entry. The contract includes CLI discovery: `change-saga spec` must stay in step. Tell an author what an older reader will do, whether a newer reader accepts an existing Saga, and whether migration is required. Never erase unsupported data merely to obtain a successful load.

Git owns content history. Current documentation may be edited, while actual review decisions, comments and verification outcomes retain their recorded meaning. Deterministic identifiers and iteration make authored records mergeable; timestamps belong to events that really happened. Preserve these facts when revising an explanation.

## Keep documented knowledge current without manufacturing evidence {#keep-documented-knowledge-current-without-manufacturing-evidence}

This repository's `change.saga` is the showcase. Its CI health job checks that documented knowledge is not stale or broken, building the CLI from the commit under test and resolving pins with full history. For pull requests, that job runs when the target is the default branch; an integration branch defers reconciliation until its own pull request. This is a repository policy expressed in CI, not a universal requirement to document everything in every Saga.

A changed pin calls for reassessment: read the changed source and the dependent explanation, then update only the evidence or wording whose meaning has changed. Blanket repinning defeats the reason the references are exact. New tests are definitions until actually run, and a successful run says only what that execution observed.

## Human review owns acceptance {#human-review-owns-acceptance}

Governance gives ordinary changes one maintainer's approval and requires explicit maintainer agreement for an on-disk format change. Contributors supply a checkable behavior change, its reason and verification steps through the PR template. A large change may include a review deck and affected living documentation, but contributor guidance explicitly accepts a plain, clear PR description. No file inspected here establishes a mandatory Saga review deck on every PR.

The material must work for the person reading it: renderer guidance asks for quiet shared chrome, stable deep links, readable evidence, and a clear boundary between application language and storage terminology. Read the changed essay and slides at normal size in both themes; schema and mechanical checks cannot establish whether the story teaches the workflow.

## State the limits of repository evidence {#state-the-limits-of-repository-evidence}

The files define intended responsibilities and executable mechanisms. They do not prove that branch protection, required status checks, tag rulesets, immutable releases or signing-environment reviewers are enabled in GitHub. Release guidance asks the repository owner to configure those controls. Their actual settings, a release's signing state and any human approval must be checked when relevant, not inferred from a YAML declaration or this essay.

Read [Version Control Strategy](urn:change-saga:change-saga:deck:version-control-strategy), [Reviewing Work](urn:change-saga:change-saga:deck:reviewing-work) and [Releasing Work](urn:change-saga:change-saga:deck:releasing-work) for the sequences and recovery behavior supported by these sources.
