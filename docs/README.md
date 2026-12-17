# Documentation

Start with the [README](../README.md) for what Change Saga is and how to author
your first saga. This directory holds the deeper material.

Use [reconciliation.md](reconciliation.md) for the implement → verify → PR
review deck → reconcile living documentation → check again workflow.

Use [authoring-operations.md](authoring-operations.md) to rename, move, reorder,
remove, or archive existing content and assign whiteboards to navigation roles.

## The format

| | |
| --- | --- |
| [deprecations.md](deprecations.md) | Authored deprecation scope, exact code evidence, optional story context, discovery and withdrawal. |
| [feature-themes.md](feature-themes.md) | Optional product themes, authored rationale decks, and Theme/Persona feature grouping. |
| [whiteboards.md](whiteboards.md) | Technical design: an approach essay, supporting pages, and ERD, Infrastructure, Data flows and Architecture whiteboards. |
| [erd-whiteboard-guide.md](erd-whiteboard-guide.md) | Current ERD whiteboard authoring, shared grammar, source evidence, current content, Git history and focused inspection. |
| [code-examples.md](code-examples.md) | Author API and library usage examples as measured code elements inside visual slides. |
| [deck-overview.md](deck-overview.md) | Current deck Overview, Front/Back, evidence citations, Viewed state, and compatibility guide. |
| [SPEC.md](../SPEC.md) | The one Saga format: layout, requirements, design, quality, the Technical deck, diff URIs, claims, and the review overlay. Normative. |
| [`schema/`](../schema) | JSON Schemas for every persisted record. The manifest and the records the format introduced are under `schema/v5`; component records name the schema version they use. |
| `change-saga spec` | The same contract as the CLI reports it, with `--json` for agents. If it disagrees with SPEC.md, the CLI wins — please open an issue. |

## Building and shipping

| | |
| --- | --- |
| [checkpoint-integration.md](checkpoint-integration.md) | Native checkpoint integration and explicit whiteboard editing with history retained only in Git. |
| [plan-cli-compatibility.md](plan-cli-compatibility.md) | Plan authoring versus queries, waves versus phases, checkpoint limits, current-record compatibility, executable diagnostics and pinned builds. |
| [support-access-proposal.md](support-access-proposal.md) | Proposed operational log/metric access, separate deployment triggers and temporary customer-data elevation; unresolved approval and revocation owners. |
| [CI and review ownership setup](../internal/cli/setup_ci_prompt.md) | The guide printed by `change-saga setup-ci`: no CI or CODEOWNERS for Saga-only changes by default, with checks and review ownership as opt-ins. |
| [releasing.md](releasing.md) | How a release is built, signed, notarized, checksummed, and published, plus the [versioning policy](releasing.md#versioning-policy) and release checklist. |
| [../CHANGELOG.md](../CHANGELOG.md) | Curated release history. |
| [../e2e/README.md](../e2e/README.md) | The real-browser end-to-end suite: how to run it and what it captures on failure. |

## Design notes

These record why the tool looks the way it does. They are history and intent,
not a contract — where they disagree with the code, the code is current. Notes
written before this repository's Saga was renamed call it by its former name,
`app.saga`; it is now [`change.saga`](../change.saga).

| | |
| --- | --- |
| [renderer-ui.md](renderer-ui.md) | Conventions the reviewer UI holds to, including the vocabulary boundary between reviewer chrome and format terms. Read before touching `internal/server/`. |
| [ux-reframe.md](ux-reframe.md) | Historical v2/v3 chapter-reader direction and the secondary code-workspace rationale. |
| [review-ux-improvements.md](review-ux-improvements.md) | Current v5 pull-request slide-deck contract, fidelity audit, and verification record. |
| [review-experience-audit.md](review-experience-audit.md) | Historical audit behind the v2/v3 chapter-reader reframe; explicitly superseded for pull-request decks. |
| [repository-saga.md](repository-saga.md) | The agreed goals and execution plan for the repository's Saga (one `change.saga` per repository, the recommended idiom): durable features, personas, code references instead of stored diffs, and opening a Saga to observe or to compare. |
| [requirements-design-quality-lifecycle.md](requirements-design-quality-lifecycle.md) | The plan behind the one Saga: from prototypes and requirements through design, exact implementation traceability, quality evidence, and completed review. |
| [living-saga-api.md](living-saga-api.md) | The contract for a Saga as a living specification: requirements, prototypes, design, relations, Plans, and the mutation and query surfaces. |
| [ai-facing-interface.md](ai-facing-interface.md) | The application boundary an AI client uses instead of walking `*.chapter` and `___review` paths directly. |
| [ai-query-security-test-plan.md](ai-query-security-test-plan.md) | Adversarial acceptance cases and reusable fixture contract for the AI query boundary. |
| [ergonomics-feature-context.md](ergonomics-feature-context.md) | The bounded feature-first query projection and its exact expansion contract. |
| [cli-ergonomics-plan.md](cli-ergonomics-plan.md) | Query-first persona/term access, explicit reference inspection, and guarded naming edits without replacing Saga's engine or model. Implementation plan. |
| [cli-record-queries.md](cli-record-queries.md) | The shipped persona/term read and reference-query contract, compatibility behavior, measurements, and guarded-rename safety decision. |
| [ergonomics-handoff-audit.md](ergonomics-handoff-audit.md) | The read-only feature handoff audit, stable findings, and readiness semantics. |
| [ergonomics-visual-qa.md](ergonomics-visual-qa.md) | Repeatable raw/reviewer rendering, managed output safety, and mechanical visual findings. |
| [technical-inventory-records-implementation.md](technical-inventory-records-implementation.md) | Delivered inventory format 2 records, explicit adoption, proposed/implemented authoring, data entities, ERDs, Item selections and saved views, with known limits. |
| [ergonomics-ai-instructions.md](ergonomics-ai-instructions.md) | How the shipped skill routes tasks to focused references without blanket loading. |

## Working on the project

| | |
| --- | --- |
| [../CONTRIBUTING.md](../CONTRIBUTING.md) | Setup, the checks CI runs, and the rules for format changes. |
| [performance.md](performance.md) | The payload boundary large sagas depend on, its hard budgets and diagnostic metrics, deterministic fixtures, before-and-after measurements, and remaining bottlenecks. |
| [health-check-performance.md](health-check-performance.md) | Persistent comparison caching, referenced-file patch generation, cold and repeated health-check measurements, invalidation, and remaining costs. |
| [large-saga-diagnosis.md](large-saga-diagnosis.md) | Why a whole-codebase saga reached 230 MB and 17 minutes, and how canonical range authoring plus direct selector indexing fixed the three diagnosed defects. |
| [compiled-saga.md](compiled-saga.md) | Experimental immutable binary compiler, memory-mapped reader, cache identities, integration boundaries and measurements. |
| [large-saga-index-design.md](large-saga-index-design.md) | Whether the reviewer server needs SQLite to index a large saga on first run, what first run actually costs, and the disposable content-addressed cache design that follows instead. |
| [../GOVERNANCE.md](../GOVERNANCE.md) | Roles, how decisions are made, and what is out of scope. |
| [../SECURITY.md](../SECURITY.md) | Threat model and private reporting. |
| [../SUPPORT.md](../SUPPORT.md) | Where to ask, and answers to the questions that come up most. |
| [../skills/change-saga/SKILL.md](../skills/change-saga/SKILL.md) | The reference authoring skill behind `change-saga install-skill`. |
| [../skills/change-saga-context/SKILL.md](../skills/change-saga-context/SKILL.md) | Read existing Saga context during everyday repository work; shipped alongside the authoring skill. |
