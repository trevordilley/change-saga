# Reusable Saga views {#static-saga-views}

Prepare Saga UI fragments once, reuse them locally, package them as a static website and later share them across a team. These are capabilities of **one fragment-caching feature**, using one preparation pipeline and artifact format.

This is planned work, not an implementation or delivery claim. The [Plan](/plans/static-saga-views) currently has four concrete local Tasks and two unpassed human checkpoints. Its [Data Model](/plans/static-saga-views/data-model) and [walkthrough](/plans/static-saga-views/walkthrough) explain the shared design.

## Three user stories {#user-outcomes}

1. **[Load the Saga UI from local static assets](/requirements/reopen-prepared-saga).** Reopen prepared views without repeating their rendering. Local use requires no shared service.
2. **[Export a commit as a static Saga website](/requirements/share-prepared-saga-views).** Explicitly prepare the complete set of fragments at a selected commit and package them as a Pages-ready website. That same preparation leaves the normal local cache warm.
3. **[Use and populate shared views while working locally](/requirements/reuse-and-populate-shared-views).** Reuse compatible fragments prepared by teammates and contribute newly prepared fragments through a configured shared location.

These are three proposed stories in this feature, not three separate feature implementations. Existing story IDs, criterion IDs and proposed lifecycle states are preserved.

## One preparation pipeline, three delivery stages {#delivery-order}

1. **Local fragment caching:** storage, the narrative producer, request/background reuse and local cleanup.
2. **Full static export:** an explicit command drives the same cache-backed producer for the complete selected view, then packages its prepared objects. New output is already in the normal cache; warming it is a consequence of preparation, not another system.
3. **Incremental shared synchronization:** upload and reuse individually ready fragments through the configured shared source, using the same descriptors and object identities.

A cold export fills missing fragments through the normal producer. A warm export reuses them. The command can run without a viewing server or sync job, while ordinary requests never need to run a full export. The first four local Tasks establish this foundation; the export and sync Tasks are later expansions.

The two agreed human checkpoints remain: local-ready after stage 1, and the final checkpoint after export plus sync. Public/open-source hosting comes first; private-repository authentication and live writes remain deferred. Generated artifacts stay outside authored Git history.

## Snapshot context, fragment inputs and output bytes {#two-addresses}

A reader knows the repository, Saga path, selected commit and viewing context before it knows any generated HTML. For explicit static export, a predictable snapshot lookup locates the complete bundle manifest and its required pages, assets and prepared evidence. Normal runtime caching/sync instead resolves individually ready surface descriptors using fragment input fingerprints; it does not wait for a complete exported website.

Illustrative layout, not existing commands or a finalized public format:

```text
snapshots/<snapshot-key>/manifest.json  # complete static bundle
fragments/<input-fingerprint>/entry.json  # individually reusable output
objects/sha256/<fragment-digest>.html
objects/sha256/<asset-digest>.svg
objects/sha256/<data-digest>.json
```

The snapshot key includes canonical Saga/source identities, full commits, the selected comparison and the artifact/renderer format. A plain document view and two different review comparisons must not accidentally select the same manifest. An optional human-friendly branch/latest pointer is a moving lookup convenience; the selected manifest still names exact captured inputs.

Object hashes describe output bytes. Two snapshots can reference the same object when those bytes are identical. This does not by itself make every report reusable across code changes: preparation dependencies must include all selected source, comparison and rendering inputs. A renderer upgrade can change output for the same Saga commit.

Local working edits need a distinct captured content fingerprint. They must not claim to be a clean Git commit. Local working-view reuse is in scope; whether dirty or untracked content can be shared needs an explicit publication policy before implementation Tasks are finalized.

## Two separate operations {#incremental-generation}

**Normal server operation:** serve a requested view from compatible prepared fragments, render a miss, persist after the response, and sync ready fragments in the background. Watched commit changes can warm affected fragments. Input fingerprints let unchanged prepared output be reused across commits. This path does not invoke a website-export command or require every page to be prepared first.

**Explicit static export:** the [static-export story](/requirements/share-prepared-saga-views) within this feature takes a commit and output location and creates a complete standalone website bundle. It shares renderer/artifact code, reuses compatible cached output, and stores newly prepared fragments in the normal local cache. It runs independently of a viewing server or sync job. GitHub Pages is a deployment target for this full bundle; a bucket can also receive individual objects from runtime sync. Generated artifacts stay outside Git.

All three stories belong to this fragment-caching feature and use the same preparation pipeline. The Work Plan starts with the four local runtime Tasks; export/shared implementation Tasks are later expansions rather than prerequisites of those Tasks.

## What exists now {#current-foundations}

The inspected starting point is main commit `3878e1ddf01f328a7e63ac3c40eaaaeac7f7f5b5`, not the separate in-progress Clojure port.

- [`sagaFiles`](https://github.com/trevordilley/change-saga/blob/3878e1ddf01f328a7e63ac3c40eaaaeac7f7f5b5/internal/server/sagafiles.go#L16-L105) lazily retains parsed content, inventories and presentation in memory while a local fingerprint matches. Embedded deck HTML already has a shared presentation cache.
- [`buildSnapshot`](https://github.com/trevordilley/change-saga/blob/3878e1ddf01f328a7e63ac3c40eaaaeac7f7f5b5/internal/server/snapshot.go#L230-L269) persists expensive comparison/coverage generations. [`snapshotcache`](https://github.com/trevordilley/change-saga/blob/3878e1ddf01f328a7e63ac3c40eaaaeac7f7f5b5/internal/snapshotcache/snapshotcache.go#L10-L34) publishes staged generations atomically outside every Saga. Its key currently includes local path identity, so copying that cache directory is not a portable snapshot protocol.
- [Incremental reader endpoints](https://github.com/trevordilley/change-saga/blob/3878e1ddf01f328a7e63ac3c40eaaaeac7f7f5b5/internal/server/server.go#L756-L850) already render sections and narrative fragments on demand. Some carry live review state and deliberately return `no-store`; recording their raw HTTP responses is not a safe static export design.
- [`renderPage` and `decksPage`](https://github.com/trevordilley/change-saga/blob/3878e1ddf01f328a7e63ac3c40eaaaeac7f7f5b5/internal/server/server.go#L1141-L1170) separate full-page and partial-page rendering. Deck responses revalidate using content/renderer identity. [Shell assets](https://github.com/trevordilley/change-saga/blob/3878e1ddf01f328a7e63ac3c40eaaaeac7f7f5b5/internal/server/assets.go#L22-L108) already use hashed URLs.
- [Prototype serving](https://github.com/trevordilley/change-saga/blob/3878e1ddf01f328a7e63ac3c40eaaaeac7f7f5b5/internal/server/prototype_page.go#L20-L25) relies on a sandbox boundary. [The existing offline example test](https://github.com/trevordilley/change-saga/blob/3878e1ddf01f328a7e63ac3c40eaaaeac7f7f5b5/internal/cli/offline_example_test.go#L25-L100) proves a deliberately source-independent authored Saga can be read without a checkout, but it still starts the Go reader; it does not prove static hosting.

These are source-inspection findings. No fragment implementation, browser experiment, performance benchmark or hosting deployment has been executed for this draft.

## First Work Plan stretch: local fragments {#first-work-plan}

Follow the user's direction to start direct and expand. The Plan now has four visible peer Tasks with code-referenced essays and concrete checks. It initially supports non-slide Markdown/plain-text narrative fragments fetched through the existing narrative endpoint. Store and renderer extraction can run independently; integration joins them; cleanup follows. This establishes a real local pipeline without hiding a complete-site exporter inside one oversized Task.

Keep the existing data caches useful and add retained rendered output. Use one bounded persistence owner, simple local generation retention and the current atomic-file helpers. No fleet scheduler, cloud control plane, durable delivery broker, remote-deletion policy or authentication implementation is included in this slice. The broader read-only utility outcome remains; subsequent surfaces and the shared/static stretch will be expanded after review rather than represented by speculative Tasks.

The sections below describe the later architecture direction as well as the first slice. They are not all prerequisites of beginning the local Work Plan.

## The proposed implementation sequence {#implementation-sequence}

### 1. Define the portable snapshot contract {#snapshot-contract}

Choose explicit input descriptors for a document view, a review comparison and a local working generation. Define manifest versioning, renderer compatibility, canonical surface keys, media types, object digests and relative dependencies. A route can have full-page, shell and partial representations; these cannot be conflated in one cache key. The contract must be independent of absolute checkout paths and deployment hostnames.

Define a complete supported read-surface inventory before calling a bundle complete: overview, directories, stories/criteria, terms, quality descriptions, Technical Design, decks, whiteboards, Plans/Tasks, supported prototype viewers, anchors and prepared code/diff surfaces. Optional historical snapshots and comparisons not generated must be explicitly unavailable, not promised by the word static.

### 2. Add a local content-addressed fragment store {#local-store}

Build a local store outside the authored repository with the existing user-cache convention and configurable root. Store immutable bytes by their digest and keep manifest lookup separate. Use staged writes plus rename, verify object bytes/format before reuse, bound resource use and make damaged or incomplete derived data disposable. Reuse existing durability/publication primitives rather than persisting a new content-revision graph.

A valid warm read should resolve a compatible manifest/object without running the corresponding renderer. If inputs are available, a miss can regenerate; a read-only consumer without those inputs must report the missing material. Deleting this local cache changes latency, never authored content.

### 3. Extract reusable read-only rendering {#readonly-rendering}

Reuse the current templates and native SVG renderer, while making a read-only projection explicit. Generate content-only HTML fragments and supporting assets/data; omit mutation forms, runtime tokens, shutdown controls, local paths, credentials and personalized controls. Preserve navigation and normal browser-side interactions.

Separate captured historical discussion displayed in a snapshot from live mutable comments. Static viewing does not implement GitHub login, new comments, approvals or cloud tenant permissions. Avoid a Next.js rewrite and avoid maintaining two independent visual renderers.

This is a material extraction, not a response-cache switch: today's incremental handlers can mix live review data and page variants. Existing `no-store` behavior remains appropriate until the read-only boundary is explicit.

### 4. Connect open to disk reuse and background preparation {#open-pipeline}

Open serves its shell immediately and selects one captured generation. Without shared reading configured, resolve compatible memory/disk hits first. With shared reading configured, check its exact snapshot manifest and objects before local generation; fall back to matching local bytes or generation on a miss or unavailable source. Prepare missing read surfaces without blocking unrelated ready content. Write the completed response before handing its owned bytes to background persistence. Deduplicate concurrent work for the same input/surface. Recheck the captured inputs before publishing a generation, cancel obsolete work safely and never relabel an older view as a newer one.

Warm local reuse is the first independently deliverable slice. It must work with no network configuration and across process restarts. Visible status distinguishes preparing, ready, unavailable and failed; upload status is a separate concern.

### 5. Explicitly export a complete static bundle {#portable-publication}

Provide a separate explicit command using the same projection/renderer/store contract, usable by a developer or CI at a selected commit. Cache reuse is optional for this command; normal server operation does not call it. Enumerate and prepare all promised surfaces and their transitive dependencies, not only pages the author happened to visit. Include the shared shell, JS/CSS/fonts, diagrams, allowed assets, navigation/anchor maps and the selected code/diff data. Validate the graph before declaring the manifest complete.

The artifact dependency graph is proposed new derived data: a snapshot manifest references many fragment descriptors; each descriptor names an immutable object and its dependencies; multiple manifests may reference one object. Source/comparison descriptors name exact repository inputs. None of these derived objects belong in `change.saga` or its Git history.

Read-only mode must not depend on hidden API endpoints. Direct page loads, lazy drawers, browser back/forward and deep links must resolve from static URLs, including under a project subpath. The static-host test must fail any attempted Change Saga API call rather than accidentally leaving a local reader running.

### 6. Consume shared artifacts and optionally publish them {#shared-transfer}

Configure a read source independently from the upload destination, because a write endpoint and public/CDN read prefix can differ. The configured shared read source is checked before local rendering: resolve a compatible ready fragment descriptor for the captured context/input fingerprint, then retrieve and verify its object. Runtime sync publishes ready fragments independently; a complete static-export manifest is not a precondition. A hit supplies the response without rerendering; after responding, schedule local persistence of downloaded bytes for later reuse. On a miss or unavailable source, use a compatible local fragment or render from the exact captured inputs. Remote miss, timeout, integrity failure and successful hit remain distinct outcomes. Choose a bounded lookup policy before implementation so a remote outage cannot indefinitely stall local reading; no timeout value has been agreed. Do not substitute another snapshot when a remote object is absent.

The local Change Saga server owns a background sync/watch job when shared sync is configured. On startup and changes to the selected committed repository context, reconcile the exact snapshot against the shared store, reuse verified published fragments, prepare missing views, persist locally and upload through the configured destination. This does not require visiting every route or running a manual sync command. Read the captured commit, never label dirty working files as that commit. Watch the selected repository context; this proposal does not implicitly fetch remote Git refs or render every branch.

The watcher lives with the server. Stopping the server stops its work; startup reconciles the currently selected snapshot and retries incomplete publication. It does not promise to publish every intermediate commit missed while stopped. A separate daemon, CI job or Git hook is unnecessary for this local workflow and is outside this draft.

Each teammate's server is both a consumer and a possible producer through the configured shared storage. Once one has published compatible objects, another can reuse them without rendering again. This is decentralized production, not direct peer discovery or a central rendering coordinator. Two machines can race to prepare a missing snapshot; content-addressed immutable objects and idempotent publication must make duplicate work harmless. Reuse requires the same repository, selected source/comparison context and compatible renderer, not merely a matching short commit label. Inspect shared availability before speculative work, bound concurrency and retries, and keep warming/persistence/upload off the foreground response path. Speedups remain a hypothesis to measure, not a recorded performance result.

For optional publication, queue immutable objects after local persistence, deduplicate by digest, retry idempotently and publish the completed manifest only after its required objects are present. Keep credentials in local/environment/provider configuration, outside shared artifacts. A local render, successful disk write and completed shared publication are separate status events.

The first upload protocol/provider and credential integration are still design choices. A filesystem export plus static HTTP read path is enough to exercise the portable boundary and GitHub Pages; a native S3/S3-compatible or generic authenticated HTTP upload adapter must be selected before its implementation Tasks are finalized. No infrastructure or access is created by this draft.

### 7. Prove static-host interoperability {#static-hosting}

Use one artifact format for a plain static file server, GitHub Pages and S3/CloudFront. Pages deployment can consume an Actions artifact; generated files do not need commits to a deployment branch. Keep publishing workflow definitions in Git, while the build output stays in artifact/cache storage.

Validate `/change-saga/`-style subpath hosting and direct links without server rewrite assumptions. Include the Pages publishing example and a repository entry-link pattern. A selected latest pointer may move, but exact snapshot retention must be explicit; a Pages redeployment does not automatically preserve every old snapshot forever.

Sandboxing is an open boundary to prove before Tasks are ready: Pages does not provide arbitrary per-response security headers, so the static prototype/HTML viewer must preserve isolation, including full-page/new-tab entry. In-flight whiteboard prototype nodes are separate work; this draft does not claim their branch is merged. Exercise the applicable prototype presentation supported by the eventual implementation base.

### 8. Verify local and portable behavior {#verification}

Measure the local cold/warm path with the same authored snapshot and workload, and assert that compatible warm reads do not rerun the relevant projection/render step. No latency percentage or SLA has been agreed. Test a fresh process, a cleared cache, incompatible renderer, changed code/base, corrupt object, interrupted write/upload and two clients preparing the same snapshot.

Run the finished publication on a plain static HTTP server in a process with no repository checkout or Change Saga backend. Navigate every promised surface, a direct deep link, the subpath deployment, code drawers, the saved diff and supported HTML/prototype interactions. Network inspection must distinguish allowed asset loads from accidental live APIs. Verify local caches and exports leave all authored files unchanged and preserve real review/test facts.

When multi-agent implementation is authorized, use a manager to maintain the Plan, assign visible peer Tasks, inspect workers' commits and assess completion against these stories. Workers should not each be responsible for maintaining the full Plan. No manager or agent is authorized to fabricate human assumptions, approvals or test outcomes.

## Two delivery checkpoints and demand-priority warming {#delivery-checkpoints}

The [draft implementation Plan](/plans/static-saga-views) has exactly two human checkpoints, neither passed:

1. **Local pipeline ready:** disk-backed rendered views work without a remote service, survive a reader restart, preserve generation/atomic-publication correctness, and prioritize hot fragments across their data preparation and rendering. This is the first independently useful delivery.
2. **Static publication ready:** CDN-first local reuse and server-owned background watching and team reuse work; a selected-commit snapshot is complete, can be transferred through configured locations, and is navigable on plain static hosting without a Saga backend or source checkout. GitHub Pages and object-store/CDN hosting use one artifact format.

The foreground sequence is open the shell; check the configured CDN for the exact snapshot, otherwise use matching local bytes or prepare only the requested view's required data; render and display the requested view; persist those bytes asynchronously; then optionally upload. The optional warming path can prepare other fragments as their dependencies become ready. Do not wait for unrelated data caches as a global barrier.

User requests use a read-through fragment cache: return matching bytes when present; otherwise prepare the required data and render the requested view normally, then write the response before handing owned completed bytes to an asynchronous disk writer. The request never waits for disk I/O, upload or a full persistence queue; a saturated best-effort queue may skip cache persistence. Skipping is not successful publication, and complete publication requires its own retry/completion accounting. There is no second render just to populate disk. Optional warming is separate background work and must not put queued speculative fragments in front of a requested view. Identical in-flight work can be shared, and background work remains bounded. Do not introduce an application-wide priority scheduler unless later measurements demonstrate the need. Captured generations still prevent old content from being mislabelled as current.

Current Go source already provides background snapshot/watcher goroutines, eight-way directory listing, four-worker prepared-reference warming, and reusable Git child pools sized from GOMAXPROCS. However, `warmCaches` visits its three page routes serially, and the browser's existing linked-code fetch priority is not an end-to-end backend scheduler. This draft records source inspection, not a benchmark or a claim of full multi-core utilization.

## Decisions to settle before concrete Tasks {#open-decisions}

- Five human Initial Assumptions and Expectations from the user's earlier explicit directions are recorded in the Plan, all unverified. The human clarified full read-only utility without a running Saga server and then chose public/open-source repositories first; viewer authentication and private-host access are deferred. Checks and thresholds are not implementation proof.
- Choose one first upload target; S3 plus an independent HTTPS read URL has been proposed to the user. Keep read and write locations independent; do not build a multi-provider framework for the first slice.
- Define the publication policy for dirty/untracked local content and source inclusion. Local working caching must work without disguising it as a commit.
- Define the first complete supported surface catalog and verify static HTML/prototype isolation and subpath navigation with a focused experiment. No research Tasks should be put in the concrete implementation Plan.
- Set public snapshot retention and local eviction policy independently. Remove obsolete/incompatible local artifacts safely, preserving active reads and objects used by retained snapshots or pending publication. An old committed view can remain valid even if its local copy is evicted; local cleanup never revokes a remote publication. Decide which historical contexts are included in each publication.

## Scope and authority {#scope-boundary}

The first hosted path uses intentionally public Saga artifacts and public/open-source repositories. Public GitHub commit/compare reads can be made from the browser without a token; prepared source/diff artifacts avoid repeated API calls. GitHub login/private-repository authentication is deferred. Local reading of a private checkout is unaffected; this does not publish any data.



This feature covers the open-source generation, local reuse, portable read-only artifacts, configurable transfer boundaries and static-host interoperability. It does not include hosted GitHub authentication, a collaboration database, live commenting, remote mutation, account permissions or a cloud deployment. Those can consume the publication protocol in separately authorized work.

Sources for hosting capability: [GitHub Pages](https://docs.github.com/en/pages/getting-started-with-github-pages/what-is-github-pages), [Pages custom artifact workflows](https://docs.github.com/en/pages/getting-started-with-github-pages/using-custom-workflows-with-github-pages), [S3 static website content](https://docs.aws.amazon.com/AmazonS3/latest/userguide/WebsiteHosting.html) and [CloudFront S3 origins](https://docs.aws.amazon.com/AmazonCloudFront/latest/DeveloperGuide/DownloadDistS3AndCustomOrigins.html). These document hosting capabilities, not a deployed Change Saga publication or proof that the current reader is static.
