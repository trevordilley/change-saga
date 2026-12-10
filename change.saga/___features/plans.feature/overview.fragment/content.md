## Decide the approach before assigning implementation {#the-problem}

A Plan describes a body of work and how its implementation can proceed, including in parallel. Documentation explains what exists; Plans explain intended work; Reviews explain changes. A Plan connects the chosen design to concrete Tasks, user stories, assumptions and the Reviews that implement it.

Complete research, discovery, experiments and prototypes **before creating the concrete Plan**. Investigate the relevant stories and code, resolve material uncertainty, and use the findings to choose an approach. Attach completed prototypes as design evidence. Research, spikes and prototype building do not belong in the implementation Task queue. If later discoveries invalidate the approach, investigate outside that queue and revise the affected Plan before dependent implementation continues.

## Read the design and the work {#what-a-plan-is}

A Plan opens on its **Overview** essay. Its sidebar offers **Overview, Assumptions & Expectations, Data Model, Walkthrough and Work Plan** as separate destinations. The Overview explains the approach and links its walkthrough references; the Walkthrough uses the same slide viewer as a Review and can group slides by phase. Prototypes are also listed on Overview when the Plan has no slides.

A **Task** is a clear, concrete, actionable implementation outcome, such as adding a specified ownership check at a known write boundary. Its essay explains the change, constraints and completion checks; exact code references open the pinned source context, or explain why it is unavailable. Sizing records an author's confidence that the work would have taken one developer two days or less before AI assistance. Sizing is a judgment about understanding, not proof of feasibility or correctness.

All Tasks are visible peers. Dependencies order work; they do not create subtasks. The Work Plan whiteboard shows every Task, its phase, checkpoints and the stories it leads to. Selecting a Task or story highlights its path without dimming other Task nodes. A Task's own page retains independent work on the board while highlighting its chain. Checkpoints still hold execution of later work until explicitly passed; they never fold Tasks into summary nodes or hide them.

Walkthrough Items explicitly name Tasks through their stable record links. A slide lists each named Task once, even if several Items name it, and shows its current done state. Task pages and drawers link back to every walkthrough slide that names the Task. These links come from authored associations, never matching titles or file paths.

## Ask the human about Assumptions and Expectations {#assumptions}

**Assumptions** are premises shaping the approach. **Expectations** are consequences the human expects from the finished implementation. Ask for both sets, explain examples, clarify scope and checks, and save only statements the human supplies or explicitly confirms. A recorded human-input reference preserves that provenance; it does not establish that a premise or outcome is true.

Each assumption or expectation has a stable identity, statement, check, consequence if false and optional affected Tasks. With no Task list it applies to the whole Plan. The Assumptions & Expectations page separates the two kinds, and affected Task pages and drawers link back to their cards. Missing input means uncollected; explicit empty sets mean the human identified none. Older Plans must not have an answer inferred from their prose. The compatible JSON keys remain `initial` for Assumptions and `outcome` for Expectations; the wording change requires no data migration.

Assessment begins unverified. Supported or refuted assessments require actual evidence and its limits. A refuted Assumption calls for replanning the dependent work; a refuted Expectation means an expected consequence has not been achieved. Warnings and links expose these conditions, but do not change Task state or pass checkpoints. Done Tasks never prove Expectations.

## Show relationship changes visually {#data-model}

**Data Model is a native whiteboard**, using the shared diagram format and canvas. Draw entities, selected fields, ownership and cardinalities; distinguish existing context, creates, changes and deletions with labeled styles. Explicit bindings connect change IDs to the elements that explain them. Selecting a bound element opens the appropriate before/after descriptions and rationale. No graph is inferred from prose, and no database change is applied.

Existing entity nodes can pin an exact canonical entity target and content digest. Existing relationship edges can also name the relationship's stable identity on its owning entity. Selection opens the assessed definition and, when the assigned overall ERD depicts that exact baseline, offers links to each matching appearance with its board digest and instance path. Proposed new entities or relationships must remain labeled proposals; a baseline pin does not assert that the proposed state exists. Missing, stale or unavailable baselines are disclosed rather than replaced by a similarly named current entity.

An absent assessment means unassessed. An explicit summary with an empty changes array means the author assessed no relationship changes. Older prose-only assessments stay readable, with their missing visual disclosed; they are not a completed visual handoff. Strict older readers, including v0.9.1, cannot read these optional Plan fields.

## Trace every Task to a user outcome {#everything-links-to-a-story}

Every Task must lead to a canonical user story. It can name one directly or unblock Tasks that eventually do; cycles, unknown dependencies and changes that strand a Task are refused. A prerequisite storage change can therefore explain which story-bearing UI Task it enables without inventing another user story. A phased Task may depend only on an earlier phase. Ready work has satisfied dependencies and no holding checkpoint.

A Plan belongs to no feature. Its stories come from its Tasks, and its features from those stories, so one Plan can span features and survive story moves. Story and feature pages derive their Plan lists from these links. The concrete Plan requires existing stories even when a team previously authored only Reviews.

## Follow the Plan while work happens {#live-tasks}

Open `change-saga open --plan ID --tasks --live change.saga` to follow the Work
Plan without reloading. Its explicit Live on/off control reads canonical state
from the selected server's working tree, including uncommitted Saga edits.
Tasks, dependencies, readiness and checkpoint display update together while the
reader keeps their selection, drawer, camera, focus and expanded details.
Unchanged checks do not rebuild the view; a small disconnected notice retains
the previous state while transient read failures retry. A missing Plan stops
checks with a clear notice; turn Live on to retry after the Plan returns.
Unavailable openings and delivered Plans disable Live. Off and navigation stop the
checks; restoring a retained browser page resumes them when Live was enabled.

An operator maintains ordinary Saga records through existing CLI commands or
schema-aware raw editing. No notification command or commit is required. A code
commit never completes a Task, passes a checkpoint or assesses an expectation.
Live does not aggregate other worktrees. Pinned `--head` openings, delivered
Plans and static pages do not advertise Live updates.

## Execute, compare and deliver {#what-people-can-do}

For authorized multi-agent work, the guidance recommends one manager agent to maintain the Plan, review workers' commits and actual checks, and evaluate their combined work against Task outcomes and the overall goal. A worker's done message or a passing test alone does not establish that goal. This recommendation grants no delegation, checkpoint-passing, merge or publication authority.

Agents can update content and mark Tasks done through checked CLI writers. Checkpoints carry expectations and a designated person or explicitly authorized agent passer. Passing records a judgment; it does not merge or deploy anything. A Plan links to the Reviews that implement it. Review Items naming a Task explain delivery; Task-linked callouts explain departures. The comparison exposes planned work without delivery links and Review work outside the Plan; a person judges the differences.

Delivery remains explicit: every Task is done, at least one Review is linked, all linked Reviews have merged, and all checkpoints are passed. Delivered Plans are hidden by default in the reader and text CLI list, remain readable through stable links and the delivered filter, and refuse further changes. Git owns earlier Plan content; there is no Saga revision graph.

## Current behavior and remaining intent {#what-is-true-today}

The descriptions above reflect v0.10.0, the Task visibility correction at `447256cc`, and the Live Tasks implementation linked from the technical design. Existing story lifecycle decisions are retained as recorded; they are not new acceptance or execution decisions. In particular, the proposed [Task context](/requirements/understand-a-task) and [prototype](/requirements/show-plan-prototypes) stories now have implemented code-opening and no-slide Overview listing behavior. Their former limitations must not be presented as current defects.

Two broader proposed obligations remain distinct from delivered behavior. [Show which Plans touch a story](/requirements/see-plans-from-stories) still asks for the story page to list direct and prerequisite Tasks, beyond its implemented Plan list. [Get guided to a confident Plan](/requirements/plan-with-a-guide) asks for a wizard that performs research and creates prototypes: the current read-only guide instructs authors or agents and names structural omissions, but does not perform that work or establish explanation quality.

[Plans and Tasks: first version](/plans/plans-first-version) and [Readable Plans - retrospective](/plans/readable-plans-retrospective) retain their historical or retrospective context. The [old prototype](/prototypes/plans) illustrates earlier exploration; its navigation, content and done states are not a specification of the current reader. Plans replaced an earlier unused work-plan system. Feature `plan.json` metadata remains separate Roadmap placement, despite the shared word.

## Authoring commands {#using-it}

Run `change-saga plan guide change.saga` before drafting, then complete the research and prototypes before creating the concrete Plan. Use `plan create`, `plan add-phase`, `task add`, `task depend` and `task set` to record implementation work. `task list --ready` accounts for dependencies and checkpoint gates. `apply-slide --plan` and `deck overview --plan` author the explanation; Task essays own exact code references.

`plan set --assumptions-source FILE` publishes both human-supplied sets atomically. `plan set --data-model-source FILE` publishes the assessment, native drawing and explicit bindings. Omitted fields preserve existing values; null is refused. `plan add-prototype` attaches completed design evidence. `plan guide --plan ID` reports structural gaps without editing records. `plan link-review` and `plan deliver` connect implementation and explicit delivery.

## Open questions {#open-questions}

Per-slide Plan approval is not implemented. The comparison displays departures but does not prescribe a team's response. The manager workflow provides guidance, not an automatic evaluation of whether arbitrary content edits preserve intent. Delivered design also remains intended or retrospective work until an author reconciles the corresponding living documentation.
