# Publish a selected Saga

`change-saga export` creates a standalone directory for a specific committed
Saga. It prepares the native reading surfaces through the ordinary local
fragment cache, then assembles the complete static transport and resource
packages. No Change Saga process is needed to read the result.

```sh
change-saga export --commit v1.2.0 --output /tmp/saga-site \
  --base-path /org/project/ --json change.saga
```

The output directory must not exist. Its parent must exist outside Git
repositories. Export refuses source/output/cache overlaps and never replaces
an existing publication. Upload the directory's contents under the exact
`--base-path` URL prefix; `/` is the default. A host must serve ordinary static
files, including directory `index.html` files. `.nojekyll` is included.
Published directories use mode `0755` and files use `0644`. Export leaves the
parent directory and private cache permissions unchanged.

`--commit` selects the Saga document. In the same repository, its commit also
selects source code unless `--head` is provided. With a separate `--repo`, supply
`--head`, or use the source cursor committed with that Saga. `--against` compares
the selected source head with its merge-base against the requested revision.
Each saved review retains its own independently resolved native comparison.
Fetch every required commit/pin first; missing required objects fail export.

The default fragment cache is `<user-cache>/change-saga`. The existing
`CHANGE_SAGA_CACHE_DIR` override and an explicit `--cache-root` select that same
normal store layout and original Saga owner. Native cached bodies keep their
logical links and prefix-neutral fingerprints. Hosting projections are separate
derived records in the same store. Removing output or temporary staging does
not remove the warmed native cache.

Preparation uses at most `min(GOMAXPROCS, 4)` workers. Interrupting or failing an
export cancels and joins its workers. Valid cache objects already written remain
useful, but no completed bundle or successful report is exposed. A successful
text or JSON report names the resolved Saga/source context, output directory,
prefix, the selected shell receipt policy, and prepared/reused counts. `manifest.json` marks completed publication.

Selected read-only shells use `selected-content-v1`, a deterministic receipt of
the same documentation file set used by the native shell. Ordinary live reading
keeps its existing stat-based freshness token. The opaque version is a captured
shell input before cache lookup; native content and templates remain shared.

Authored active HTML/SVG are isolated through the existing package adapters;
their source bytes are not published as executable raw resource files. Native
read requests retain their original response metadata through the static
transport. Native theme controls use the captured OS-following, light and dark
renditions. External prototype links remain external links and still require
their external service when followed.
