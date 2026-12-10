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

## Copying to a static host

For a project at `https://OWNER.github.io/REPO/`, export with
`--base-path /REPO/`. A generic host mounting the bundle at `/org/repo/` needs
that exact prefix instead. The output directory itself contains `index.html`,
`manifest.json`, `.nojekyll`, objects and `_saga/`; it does **not** contain an
extra `REPO/` directory. Copy **all contents**, including dotfiles, into the
host's directory for that URL prefix. Preserve the bundle layout and ordinary
HTML/JS/CSS/SVG/font content types. Serve directory indexes without an SPA
fallback, query router, application headers or a Change Saga server. Visitors
need neither Git nor the source checkout. Re-export to change the mount prefix;
the prefix is compiled into the hosting projections, not the native cache keys.

Extensionless native HTML resources use physical `index.html` wrappers, and
passive SVG deliveries use `.svg` filenames so an ordinary host supplies their
content types. Keep these emitted paths intact. The adapters preserve the
original logical URL, relative-resource base, query values and anchors.

The artifact is public reading material: select and inspect what will be
published before copying it. Static reading discloses unavailable live
mutations; it provides no login, private GitHub viewer authentication, review
writes or running source backend. External links still lead to external sites.

## Optional Pages artifact workflow

This is a documented operator example, not an installed workflow or evidence of
a Pages deployment. Configure the repository's Pages publishing source as
GitHub Actions and its `github-pages` environment before adopting it. This
example assumes this Go module is the repository being published and that its
Saga is `change.saga`. A separate source repository needs its own fetched
checkout and explicit `--repo`/`--head` arguments. Fetch every saved source pin;
`fetch-depth: 0` covers the history of this checkout, not unrelated repositories.

```yaml
name: Publish selected Saga
on:
  workflow_dispatch:
permissions:
  contents: read
concurrency:
  group: saga-pages
  cancel-in-progress: false
jobs:
  build:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v6
        with:
          fetch-depth: 0
      - uses: actions/setup-go@v7
        with:
          go-version: '1.26.6'
      - uses: actions/configure-pages@v5
      - name: Export committed Saga outside authored history
        env:
          SAGA_PREFIX: /${{ github.event.repository.name }}/
        run: |
          go run ./cmd/change-saga export --commit "$GITHUB_SHA" \
            --output "$RUNNER_TEMP/saga-site" --base-path "$SAGA_PREFIX" \
            --cache-root "$RUNNER_TEMP/saga-cache" --json change.saga
          test -f "$RUNNER_TEMP/saga-site/.nojekyll"
      - uses: actions/upload-pages-artifact@v5
        with:
          path: ${{ runner.temp }}/saga-site
          include-hidden-files: true
  deploy:
    needs: build
    runs-on: ubuntu-latest
    permissions:
      pages: write
      id-token: write
    environment:
      name: github-pages
      url: ${{ steps.deployment.outputs.page_url }}
    steps:
      - name: Deploy Pages artifact
        id: deployment
        uses: actions/deploy-pages@v4
```

Use `/` for a user/organization root site or a root custom domain, and adjust the
prefix for any other host layout. The generated directory stays in runner
temporary storage, outside authored Git history; the cache is also separate.
The export requires a new output directory, so an operator rerunning locally
must choose a new destination. `.nojekyll` is emitted by export; artifact
publishing uploads prebuilt files and does not run Jekyll. The example uses
`upload-pages-artifact@v5` with `include-hidden-files: true` to retain the
marker; v4 and v5's default archive exclude dotfiles.

Each deployment replaces the site's published artifact. Uploading a new
snapshot does not retain the previous site's paths. To keep historical URLs,
assemble them deliberately in the **same next artifact**, for example by
exporting retained commits under `/REPO/snapshots/COMMIT/` with matching base
paths and copying each complete output beneath `snapshots/COMMIT/`. Include all
snapshots to retain on every later deployment. Git history, the local native
cache, and old workflow artifacts are not a browsable historical site by
themselves. Do not put generated snapshot trees into authored history.

The CLI flags above match `internal/cli/export.go` and the command help tests.
The example was checked against the official
[custom Pages workflow documentation](https://docs.github.com/en/pages/getting-started-with-github-pages/using-custom-workflows-with-github-pages),
[upload-pages-artifact v5 inputs](https://github.com/actions/upload-pages-artifact/blob/v5/action.yml),
[deploy-pages](https://github.com/actions/deploy-pages),
[checkout](https://github.com/actions/checkout) and
[setup-go](https://github.com/actions/setup-go) documentation on 2026-12-09.
Installing/running it, account configuration, and checking an actual published
URL remain operator actions.
