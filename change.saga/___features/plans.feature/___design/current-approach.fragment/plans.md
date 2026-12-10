# Plan ownership, execution context and review comparison {#plan-ownership}

A Plan owns intended work under one stable identity; a Review explains the source change that implements it. Research, discovery, experiments and prototypes precede the concrete Plan. The resulting overview and phase-organized walkthrough explain the chosen implementation using gathered evidence. Current records are edited in place and Git retains earlier intentions. The reader separates Plans from Documentation and Reviews.[^guide][^reader]

## Tasks are concrete peer outcomes {#task-outcomes}

Each Task belongs to one Plan and describes clear, concrete, actionable implementation work, with an essay explaining edits, constraints and completion checks. Research, spikes and prototype building are not implementation Tasks. If new uncertainty appears, investigate outside the Task queue, then reassess the affected approach. The guide teaches this contract; graph validation cannot determine whether arbitrary prose describes a concrete outcome.[^guide]

A Task names a canonical story or unblocks Tasks that eventually reach one. Validation rejects unknown dependencies, cycles and edits that strand Tasks. A storage change can unblock a story-bearing UI change without inventing a new product requirement. Phased Tasks can depend only on earlier phases. All Tasks remain visible peers: the dependency graph orders execution, never creates nested subtasks.[^graph]

The Work Plan board and individual Task pages draw the full set of Tasks and stories. Selection highlights dependencies and downstream outcomes; unrelated Task nodes retain full opacity. Checkpoints remain separate visible nodes, and the reader no longer folds stretches or filters a selected Task's board down to its chain. Execution readiness still respects both dependencies and checkpoint holds. Keeping a held Task visible does not authorize it to start.[^reader][^delivery]

## Separate reading surfaces, one authored source {#task-context}

The Plan opens on Overview, with sidebar destinations for Assumptions & Expectations, Data Model, Walkthrough and Work Plan. Overview lists saved prototypes even without slides and routes essay annotations to the separate walkthrough. Task pages combine the essay, story path, dependencies and exact code references. Code links open their saved commit and lines or explain unavailability; they do not establish completion.[^reader]

An Item's explicit Task record association derives the slide's deduplicated Task set, done count, and reverse slide links on Task pages, drawers and queries. Two Items naming the same Task count once on that slide; another slide remains another destination. Done state is read from Tasks without republishing diagrams. Titles and code paths do not infer these associations. Plan-to-feature lists are also derived through Task story links, including after a story moves; no parallel membership list is authored.[^reader]

## Follow canonical Task state in place {#live-tasks}

The Tasks view has an explicit Live on/off control. `open --plan ID --tasks
--live` selects that destination using the ordinary managed reader; navigation
is separate from server identity. Equivalent explicit, omitted and symlinked
source paths reuse the same physical checkout; different worktrees stay distinct.
Its existing Saga root and selected source checkout remain authoritative. About two seconds after a read finishes, one
conditional request checks the native freshness fingerprint. Unchanged state
returns 304 before loading the Saga, comparing Reviews or rendering the board.
Changed state renders the same canonical Tasks template as the normal page.
Uncommitted edits are observed through native working-tree freshness. The first
Live read establishes the validator; ordinary Tasks navigation requires no extra
full freshness walk. Review landing labels also follow the native source-ref
identity, so an updated main ref can refresh them while the checkout HEAD and
Saga files stay unchanged.[^live]

The browser retains the board and SVG camera surface, replaces the drawing,
header and drawer templates, then restores the selected path, visible drawer,
keyboard focus, scroll and expanded details. The camera keeps its current view
while Fit uses updated bounds. One request and one scheduled check are bounded
by the existing page lifecycle; Off or navigation aborts them. A persisted
browser restoration resumes enabled checks. Intentional aborts do not report
disconnection. Transient failures leave the last state visible with a disconnected
notice and retry. A missing Plan stops checks but leaves the toggle enabled for
an explicit retry after restoration. Unavailable openings disable Live. Pinned
openings and delivered Plans do not offer Live; static templates have no Live
capability. The viewer writes no Saga records and has no activity protocol or
cross-worktree aggregation.[^live]

An operator still authors Task state, dependencies and checkpoint judgments
through ordinary commands or schema-aware raw edits. Commit observation can
refresh review context, but never infers completion or supplies assessments.
Checkpoint and human-assessment authority remain in the existing model.[^live]

## Human statements and observed evidence are distinct {#assumptions}

Plan assumptions retain human-input provenance and separate Assumptions (premises) from Expectations (expected consequences). Their stable IDs, statements, checks, if-false consequences and affected Task IDs are authored together. An empty Task list means the whole Plan. Authors must ask for both sets and save only supplied or explicitly confirmed statements. Absent input is uncollected, unlike an explicit human answer of no assumptions.[^assumptions][^guide]

Assessment defaults to unverified; supported or refuted states require evidence. Refutation produces warnings and affected-Task links, but never changes Task state or checkpoint judgments. A failed Assumption calls for replanning dependent work; a failed Expectation means the expected consequence is unmet. Task completion cannot establish it. These are authored observations, not independently proven approval or an automatic execution gate.[^assumptions]

## Native diagrams explain assessed relationships {#data-model}

The optional Data Model assessment contains a summary, stable change records, an optional native diagram and explicit change-to-element bindings. Create requires after text, delete requires before text, and change requires distinct before and after text; each record explains why. A drawing uses shared entity shapes, fields, cardinality ends, sections and canvas controls. Every change must bind to explanatory elements when a drawing exists; one element can explain several changes. The selection inspector joins these explicit IDs, not prose.[^model]

An absent assessment means unassessed; an explicit empty change list means no relationship changes. Legacy assessments without a drawing are preserved and disclose the missing visual. This is a document model, not database execution. Source code references stay on Tasks. Optional fields require a compatible reader rather than silently migrating older Plans.[^model][^guide]

A diagram node can pin an existing data entity by target and exact content digest; an edge can also pin a stable relationship on its owning entity. The reader resolves that assessed baseline independently of the overall ERD. Overall-ERD navigation requires an assigned board and an appearance with the same source target, digest and relationship identity. Links retain the board digest and instance path, so repeated appearances stay distinct. Stale, retired, unresolved, unavailable or unmatched baselines are disclosed; a name match never substitutes current content. A new proposal has no invented canonical pin.[^sources]

## Compare intention with implementation {#plan-review-comparison}

Review Items naming Tasks explain delivered work; Task-linked callouts describe departures. Comparison shows Tasks without a delivering explanation and Review work outside the Plan. A person judges the differences. Checkpoints retain expectations and the designated passer; recording a pass neither merges nor deploys code.[^reader][^delivery]

Delivery requires every Task done, at least one linked Review, all linked Reviews merged and all checkpoints passed. Delivered Plans are hidden by default, remain readable, and refuse further edits. For authorized multi-agent execution, guidance recommends a manager that reviews actual commits, checks and goal fit; it grants no additional authority. Neither Task completion nor structural guide success proves an outcome.[^delivery][^guide]

## Intent, historical artifacts and verification limits {#limits}

Existing story criteria and lifecycle decisions remain intact. Code opening and prototype listing without slides are implemented; those former defects are no longer current limitations. Broader proposed wizard automation and story-page lists of prerequisite Tasks remain gaps. The illustrative Plans prototype and dated/retrospective Plans retain their original context, rather than being rewritten as the current interface. Quality definitions describe checks; exact implementation evidence and old runs retain their real source and provenance. This upkeep records no new execution or review decision.

[^graph]: Plan Task graph validation preserves paths to stories and phase/dependency constraints.
[^reader]: Plan pages, full Task boards, explicit Item associations and exact code-opening context.
[^guide]: Read-only guidance requires completed pre-Plan research and concrete peer Tasks; it reports structure, not semantic readiness.
[^delivery]: Explicit checkpoint and delivery guards preserve execution boundaries independently of visibility.
[^assumptions]: Typed human-supplied sets, assessment evidence, warnings and affected-Task navigation.
[^model]: Native Data Model rendering, explicit bindings and distinct unassessed/no-change/legacy states.
[^sources]: Exact canonical baseline resolution and board-digest/instance-path ERD destinations.

[^live]: Conditional canonical Plan Tasks reads, explicit Live lifecycle and in-place board preservation.
