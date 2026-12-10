# Define how a requirement is verified {#define-verification}

Quality describes a verification approach and where it is implemented. A test case connects a story's acceptance criteria to concrete preconditions, ordered actions and expected outcomes. Its definition is useful before test code exists. The same case appears under a planned Roadmap feature and under that feature after delivery.

Assertions can name the exact criteria they exercise. Implementation evidence connects stable steps to the automated test code, and may also identify the product code under test. These are references to canonical records, not copies of requirements or code. Manual and setup steps do not need code links. A linked test file establishes only what its cited assertions exercise; it does not establish every obligation in a broader story.

## Preserve definitions as the product changes {#preserve-definitions-as-the-product-changes}

Requirement relations and evidence retain their revision pins. Revising a criterion or case can make a link stale; changing source code can require reassessment of its evidence. Authors edit current definitions in place and explicitly reassess affected mappings and source pins after inspecting those changes. Git owns earlier content; superseding evidence preserves the original facts and pins. Legacy competing heads remain visible until deliberately reconciled. A planned case without implementation evidence is valid, and its absence is a useful statement of work still to do.

## Keep execution history separate {#keep-execution-history-separate}

Quality coverage and readiness describe defined verification, missing mappings, policy mismatches and stale references. They do not report execution success or failure. CI results do not mark Saga documents passed or failed. Historical runs remain available through the explicit `query quality-runs` operation and the deprecated compatibility writer; recorded command text is inert and must never be executed by a reader.

## This repository's verification definitions {#this-repository-s-verification-definitions}

The repository's earlier cases are proposed drafts grounded in the current user stories and inspected source at `cc75d453`. They retain exact criterion and step mappings and link only evidence that was actually inspected. Some steps have automation, some have partial evidence, and others describe planned manual verification. No execution result is implied by any of these definitions.

The accompanying [Verification definitions and gaps](/features/quality-verification#target-urn-change-saga-change-saga-fragment-verification-definition-f938bc30ae8f) document records the criterion-by-criterion assessment, evidence limits and missing tests. The retired confidence story and deferred hosting work are left unchanged. Older technical diagrams that describe run-gated Quality are historical explanations requiring reassessment; the current Quality stories and case definitions express the corrected model.


## Select runnable verification from recorded intent {#select-runnable-verification}

[Select runnable verification from a change](urn:change-saga:change-saga:story:quality-execution-documentation) describes reusable execution documentation and deterministic selection. Quality → Execution opens the feature’s ordered prose and shell instructions. Each suite invocation names the exact canonical cases it supports and pins their definitions. Commands can use a package, project, label selector or custom script across language ecosystems; the case catalog does not need to mirror every test function.

`quality list` follows recorded code dependencies to affected stories and cases. `quality exec --against BASE --head HEAD --format sh change.saga` emits their authored instructions without running them or requiring AI for each comparison. A release uses the same explicit range. Story, criterion, all-case and optional named-review scopes use that same selection. Shared setup and prerequisites retain authored order and working-directory semantics. Missing commands, manual portions, broken links, stale evidence and unmapped changes stay explicit; callers choose how to use a partial selection.

`quality coverage` distinguishes current definition presence, CURRENT implemented E2E coverage and authored execution availability over all current criteria of accepted stories in non-archived features, including zero-test stories. E2E requires explicit classification and current exact implementation evidence. Unit and integration cases remain useful without satisfying that E2E count. Fully, partially and uncovered stories retain their missing criterion identities and reasons. No run result supplies these counts.

The new selection and omission-count cases link exact implementation and test source at `7bf860aeb6abefce75b0a8d67bde78a4fb271bca`. Their classifications are integration and unit respectively; they do not relabel existing automation as E2E. Their authored execution mappings use their actual content digests. These records describe verification and its source implementation, not an execution verdict. Read `docs/quality-execution.md` in this checkout for authoring, emission semantics and a synthetic local demo.
