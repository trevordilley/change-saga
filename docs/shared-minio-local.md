# Local shared-fragment and static-site storage harness

This opt-in harness targets accepted base `db7a9b6c095155dd1fb7d93a3d203fb3ea679ad0` without changing production code. Its Compose project is `change-saga-shared-local`; the only data volume is `change-saga-shared-local-data`. All published ports bind **127.0.0.1**. It neither mounts AWS configuration nor the Docker socket, creates cloud resources, installs tools/trust, nor touches another Compose project. Docker, Compose, Python 3, OpenSSL, curl, and Go 1.26.6 must already be available.

## Design and scope

| Purpose | Local address | Storage |
| --- | --- | --- |
| Signed SDK-v2 S3 writes | `http://127.0.0.1:18090` | Actual MinIO |
| Strict shared reads | `https://127.0.0.1:18443/shared/<prefix>/` | `change-saga-local-objects/<prefix>/` |
| Browser static preview | `http://127.0.0.1:18080/current/` | `change-saga-local-site/releases/<manifest-sha256>/` |
| Trusted hosted delivery | `http://127.0.0.1:18080/hosted/<project>/...` | `change-saga-local-objects/hosted/<project>/...` |
| Explicit mechanics fixture | `http://127.0.0.1:18080/mechanics/` | `change-saga-local-site/mechanics/` |

The native fragment protocol contains only native `objects/<digest>`, `fragments/<input>/descriptor`, and `contexts/<context>/surfaces/<surfacehash>/entry` keys below a caller prefix. Publication order is object, descriptor, entry, with immutable conditional writes. It has no mutable latest index and makes **no complete-site claim**. The `/hosted/` namespace is dedicated to trusted bootstrap/package delivery: `/hosted/<project>/views/<immutable-view-id>/` contains bootstrap, entries, ready, bindings and packages, while `/hosted/<project>/objects/<outputdigest>/<MIMEhash>.bin` contains raw shared native bytes. Arbitrary authored originals do not belong in this namespace; root-owned sealed packaging controls publication. It is a generic GET/HEAD storage gateway with one bounded actual index-object fallback and dedicated HTML header handling; this harness does not produce hosted product output or implement progressive navigation/readiness. `/hosted/mechanics/` is only a labelled tiny gateway fixture. No progressive-site success is claimed. The separately verified whole export uses another bucket. Only after all site objects have been uploaded and read back does the helper update a local nginx routing include for `/current/`; that include is not part of the fragment protocol.

Both buckets permit anonymous `s3:GetObject` only. Anonymous listing/writing is checked to return 403. All writes use explicit fake local credentials: access key `changesaga-local-only`, secret `changesaga-local-only-secret`, region `us-east-1`. These credentials belong only to this disposable local deployment. The helper's signed S3 transport is fixed to loopback and these two buckets.

The Go integration test uses the **existing** `SharedPublishUnit.Publish(..., nil)` and `NewBackgroundS3Client` with standard `AWS_ENDPOINT_URL_S3=http://127.0.0.1:18090`. It does not add a production endpoint/path-style option. The test guards endpoint, fake credentials, metadata disablement, and empty isolated AWS files before making a request. It also exercises the real SDK with a recording delegate for create/reuse/412-conflict order and exact native bytes. The test is skipped unless `CHANGE_SAGA_SHARED_MINIO_INTEGRATION=1`.

## Pinned upstream dependencies

The official [MinIO repository](https://github.com/minio/minio) is archived and its [release instructions](https://github.com/minio/minio/releases/tag/RELEASE.2025-10-15T17-29-55Z) describe source builds. No `minio/minio:latest`, third-party rebuild, transient peer image, registry authentication, or downloaded installer is used.

- MinIO release: `RELEASE.2025-10-15T17-29-55Z`.
- Exact upstream commit: `9e49d5e7a648f00e26f2246f4dc28e6b07f8c84a`.
- Official source archive: `https://codeload.github.com/minio/minio/tar.gz/9e49d5e7a648f00e26f2246f4dc28e6b07f8c84a`.
- Archive SHA-256: `45521908307306e925c98d629e1c17d78c8b72b6ee242b1bfb1409f7d8ee5841`, checked before and inside the build.
- Builder: `golang:1.26.6-bookworm@sha256:116d58cbd88c1297624acc6e967a060012422bacf9930927e23fb719189c6f36`.
- Gateway: `nginx:1.28.0-alpine@sha256:30f1c0d78e0ad60901648be663a710bdadf19e4c10ac6782c235200619158284`.

The source image uses upstream's `go.mod`/`go.sum`, `GOTOOLCHAIN=go1.26.6`, `GOMEMLIMIT=512MiB`, `GOMAXPROCS=2`, `CGO_ENABLED=0`, and `go build -p=1`. Its runtime is scratch with only the resulting MinIO binary. Setup prints the actual image ID (locally built images need not have a registry repo digest). An operator may set `MINIO_IMAGE` to their own already-present pinned image; setup inspects it and never implicitly pulls that override. MinIO is limited to 1 CPU/512 MiB; nginx to 0.5 CPU/64 MiB. The named volume is owned solely by this harness.

## Setup and bounded verification

Run from the repository root. On DevSwarm, append **your own current** `--agent-context VALUE` immediately before the literal `--`; do not reuse another agent's context.

```sh
hivecontrol exec oneshot 20m -- sh dev/shared-minio/smoke.sh
```

This single FIFO job builds the source image, starts only this Compose project, waits for actual MinIO health, creates the buckets and read-only policies, checks unsigned write/list denial, and tests the gateway with explicitly labelled tiny static mechanics bytes. It then runs only:

```sh
dev/shared-minio/with-local-env.sh env CHANGE_SAGA_SHARED_MINIO_INTEGRATION=1 \
  go test -p=1 -parallel=2 -count=1 -timeout=2m \
  -run '^TestSharedMinIOLocalIntegration$' -v ./internal/fragmentcache
```

The real MinIO test covers accepted nil-client SDK upload, object/descriptor/entry exact bytes and MIME, create order, checksum reuse without PUT, real conditional 412 conflict with no overwrite or successor publication, strict HTTPS `Lookup`, and committed-context `Prefetch`. Cleartext and an untrusted CA are rejected. It does not replace MinIO with synthetic HTTP. The job also compiles the native export verifier and tests transport refusal of missing/incomplete manifests. No normal test depends on Docker.

For setup alone, run `sh dev/shared-minio/setup.sh` within the same managed FIFO mechanism. The setup command does not export a Saga. Before a verified export has been uploaded, `/current/` deliberately returns 503.

## Local TLS trust

Setup generates a harness-only 30-day CA and a server certificate with SAN `IP:127.0.0.1,DNS:gateway` (the private Compose service only) in ignored `dev/shared-minio/.local/tls/`. Only the server certificate/key are mounted into nginx; the CA private key stays on the host. Nothing is installed in a global trust store. Go on macOS uses the platform verifier and does not honor `SSL_CERT_FILE` automatically (see the official [Go macOS roots implementation](https://go.dev/src/crypto/x509/root_darwin.go)). The gated test explicitly loads this file into a verifying TLS transport through `NewSharedReader`’s existing transport argument; it does not change production defaults. Linux Go defaults honor the variable. A macOS production CLI with its default transport cannot trust this local CA merely through the wrapper, so that full runtime path is not claimed by this harness. The smoke script additionally runs a bounded scratch Linux proof using the actual default root loader and `NewSharedReader(..., nil)`: the trusted command-local CA must produce an exact native hit, while fresh processes with absent and unrelated CAs must fail specifically with x509 unknown-authority errors. No TLS transport, RootCAs, fallback-root override, global trust, or production CA flag is used in that Linux proof. `with-local-env.sh` sets command-local `SSL_CERT_FILE`, explicit fake credentials, empty isolated config/credentials files, and `AWS_EC2_METADATA_DISABLED=true`.

```sh
curl --fail --cacert dev/shared-minio/.local/tls/ca.crt \
  https://127.0.0.1:18443/healthz
```

No `-k` or `InsecureSkipVerify` is used. Browser preview uses the loopback HTTP address; there is no security interstitial to bypass. Testing HTTP preview does not substitute for the independent strict shared-reader HTTPS test. If the local certificate expires, stop this project, remove only its ignored TLS files, and rerun setup to generate a new local CA; no global trust cleanup is needed.

## Upload the actual completed export

The literal export is a separate operation owned by the caller. Never substitute the mechanics fixture or render another Saga because an export has not finished. For the currently requested literal output, **after its existing managed export job succeeds**, run:

```sh
hivecontrol exec oneshot 10m -- sh dev/shared-minio/upload-site.sh \
  /tmp/static-saga-literal-export-db7a9b6c/site
```

Append the current agent context before `--` as above. This invokes the existing `server.VerifyStaticExport` against the supplied tree, then checks the exact manifest file set and SHA-256 of every artifact, rejects symlinks, and refuses missing/incomplete manifests or a base path other than `/current/`. It never renders, patches object bytes, renames export files, or silently uploads a fixture. A different export base path requires an explicitly adjusted gateway adapter, not rewriting HTML. It uploads under a manifest-addressed release prefix, conditionally creates objects, compares all remote bytes/MIME, uploads the original manifest last, then activates the gateway include. Existing differing immutable objects fail the upload. An interrupted upload leaves `/current/` on the previous verified release (or 503). The exact file table produces an anchored, case-sensitive regex map from nginx's once-decoded `$uri` to an escaped concrete S3 URI. Each listed `index.html` also creates slash and nonslash directory aliases; concrete listed files take precedence. Plain nginx map string keys are not used because those fold case. The single `current.map.conf` include is replaced atomically, tested with `nginx -t`, reloaded and checked against the captured original index/manifest bytes and MIME. Any configuration, reload or activation-probe failure atomically restores the previous include, tests it and reloads it. Upload does not write to the export tree.

Projection descriptors supply exported artifact MIME. File extensions supply MIME for entry documents and other files without a projection; concrete `_saga/objects/*.bin` use `application/octet-stream`, while the native response MIME stays in descriptors for the existing static adapter. The exact root `.nojekyll` marker emitted by native `StaticEntries` is explicitly admitted with empty bytes, the ordinary verified empty-body SHA-256 and `text/plain; charset=utf-8` transport MIME; a nonempty marker is refused. Other unknown extensions/dotfiles without a descriptor are refused. The exact source bytes and file names are retained. This is a transport adapter, not a renderer or an independent semantic closure verifier.

MinIO raw S3 does not provide website directory indexes and may add restrictive script headers. nginx serves the exact verified file table for `/current/` and the separately labelled `/mechanics/` fixture. Root, slash, nonslash and explicit `index.html` routes resolve to the listed object without changing the browser URL. Unknown routes return 404; there is no SPA fallback. File names in the manifest are decoded filesystem/raw S3 names. Unicode, spaces, literal `%`, `?`, `#` and literal `%2e%2e` are escaped exactly once for S3; case distinctions remain distinct. The gateway forwards stored bytes/MIME without compression or body rewriting.

All visitor query arguments are discarded from the upstream URI, including repeated arguments, `versionId`, `uploads` and S3 response overrides. The browser URL stays unchanged. `/shared/` and `/hosted/` retain the original encoded path while constructing a complete variable proxy URI, so percent escapes are not decoded a second time. `/shared/` stays opaque and retains S3 headers. `/hosted/` first checks the exact key, then only on 404 checks its actual `index.html` key (one lookup, no renderer, listing, recursive fallback or native backend). The dedicated site/hosted locations remove MinIO's `Content-Security-Policy` and `X-Frame-Options`; shared-fragment headers are untouched. Only GET/HEAD can retrieve gateway objects.

The only serving processes are nginx and MinIO. No custom file-origin service is needed. `setup.sh` initializes ignored `current.map.conf` and `mechanics.map.conf` includes; `/current/` returns 503 until a verified export activates it. Existing live bind mounts must point at the checkout containing these includes and the checked nginx configuration. Switching checkouts requires an explicit nginx-only `docker compose up -d --no-deps --force-recreate --no-build --pull never gateway`, preserving the MinIO container, volume and command-local CA. Keep the previous mounts available for rollback until the focused checks pass; do not use `--remove-orphans` or recreate unrelated services.

The bounded gateway check is `python3 dev/shared-minio/check-local.py --gateway` within the existing host FIFO. It uploads only labelled mechanics fixtures, verifies real MinIO GET/HEAD bytes/MIME, slash/nonslash/index routes, query stripping, raw key escaping, paired-case/wrong-case behavior, 404s, method denial and opaque shared headers. It tests real nginx configuration/probe rollback and uses fault injection to check manifest-last upload ordering, every failed transfer leaving routing unchanged, activation test/reload/probe rollback and source bytes remaining unchanged. The synthetic transport manifest is never uploaded or presented as a native export. Paired-case/Unicode tests use actual MinIO keys because the host filesystem can fold those names. The check expects `/current/` to remain unpublished and makes no hosted product or browser acceptance claim.

## Inspect, stop, and explicit reset

```sh
docker compose -f dev/shared-minio/compose.yaml ps
docker compose -f dev/shared-minio/compose.yaml logs --tail=40 minio gateway
docker compose -f dev/shared-minio/compose.yaml down
```

`down` preserves the isolated named volume and ignored local CA/config. Do not stop other projects or prune Docker resources. The following **destructive reset is documentation only** and must be explicitly chosen by the operator:

```sh
# Deletes only this project's demo storage volume:
docker compose -f dev/shared-minio/compose.yaml down --volumes
```

## Recorded verification

Initial design and checks: exact accepted base above; only new harness/doc/integration-test paths; `docker compose ... config --quiet`, shell syntax, Python compilation, Go formatting, and `git diff --check` pass. The integrated check was submitted once to the FIFO queue behind the already-running literal export. Actual runtime results and image/container IDs are recorded below after that check completes. The harness itself does not claim that the literal repository export succeeded, was uploaded, or was browser-verified.

Runtime evidence on 2026-12-10 UTC:

- Initial managed job `2219ba20-bad7-40da-a2d2-396594425083` (PID `89269`) timed out during builder-image download; it created no project containers. It was not bypassed or duplicated while running.
- Sequential retry `87257e1b-252d-40a0-988a-0153da07d635` (PID `37068`), same `hivecontrol exec oneshot 20m -- sh dev/shared-minio/smoke.sh` command with this worker's own current context before `--`, ran `02:59:08Z`–`03:02:35Z` and **exited 0**.
- Built MinIO image ID/repo digest: `sha256:a6fd844b713c60ce5199f04f66035b2735a31f5f86dfd1d9d7d78ad7632fee54`; OCI platform manifest `sha256:f39cf4c87071fa8c6158c3f2b42670cf8537fc00d2fe5b2529458212a95afdf1`. Source checksum and OCI revision label match the pinned commit above. The source build's actual startup banner reports `DEVELOPMENT.GOGET (go1.26.6 linux/arm64)`, so this is a locally compiled pinned source image, not an upstream prebuilt release binary.
- MinIO container: `dd9e611e2c6ed10e3340e429ee016ea7454e7abc5bb1668333ab6de21c825be0` (`change-saga-shared-local-minio-1`, Docker VM PID `7013`). Gateway: `09c75eb5e9d56b4ed4cf75b200a1eb2a34df7994f2e1e33bbcfa6393014cd289` (`change-saga-shared-local-gateway-1`, Docker VM PID `7089`). Full inspect/Compose metadata remains in ignored `.local/minio-image.json` and `.local/containers.json`.
- Actual MinIO health and bucket initialization passed, including unsigned list/write 403 checks. The labelled mechanics fixture passed exact bytes/MIME, root/nested indexes, an escaped space filename, and absence of S3 script-blocking headers. curl passed trusted TLS using `--cacert`.
- `TestSharedMinIOLocalIntegration` **passed** (`0.18s`, package `0.379s`): accepted nil-client factory upload, comparison with native local-store object/descriptor/entry bytes and key order, trusted HTTPS lookup/prefetch, cleartext/untrusted-CA rejection, real `HEAD 404 → PUT 200` creation for all three keys, three `HEAD 200` reuse operations with no PUT, and `HEAD 200 → PUT 412 → GET 200` immutable conflict preserving the conflicting bytes with no later keys.
- The new native verifier compiled successfully. Missing/incomplete-manifest refusal checks passed. No authored Saga, full export, browser automation, volume deletion, or production-code edit was performed. `/current/` was separately observed to return **503** after smoke: the actual literal export has not been uploaded by this worker. Only `/mechanics/` is a tiny explicit fixture; it is not evidence of full-site success.

The original live project's bind mounts referred to the worker checkout where setup ran. The nginx-only correction below moves only gateway mounts to its checked checkout, retaining the same CA and MinIO data. Do not assume ignored local files move with a cherry-pick; use the active checkout's `upload-site.sh` and `.local` includes, or explicitly migrate only nginx mounts as described above.


Follow-up infrastructure design: the gated Linux proof is added to the same `smoke.sh` workflow, using the native fixture already uploaded by its real SDK test. `linux-proof.sh` cross-compiles only the fragmentcache test binary (`CGO_ENABLED=0`, Linux, inspected local image architecture, pinned Go, `-p=1`) and puts it plus two public CA certificates in a scratch image. Three isolated Compose one-off processes run only `TestSharedMinIOLinuxDefaultTrust`, with `-test.parallel=2`, `-test.count=1`, a 20-second test timeout, 1 CPU and 512 MiB. They join only the harness network and publish no host ports. The unrelated CA private key remains host-only. The `/hosted/` mapping changes only the storage gateway; root owns future context-bound delivery production and the integrated browser proof where a real ready page browses while another native surface is held pending. This foundation does not meet that full product acceptance by itself.

Follow-up runtime evidence on 2026-12-10 UTC:

- Exact managed command: `hivecontrol exec oneshot 15m -- sh dev/shared-minio/smoke.sh`, with this worker's current context before `--`. Job `77eb0d26-cc4c-4f9f-904f-3333ee3b8f4b`, PID `83380`, ran `03:46:59Z`–`03:47:37Z` and **exited 0**. All new paths remained within the harness/doc/gated-test ownership.
- The existing host nil-client SDK/native byte/order/reuse/412 tests passed again (`0.07s`, package `0.401s`). Gateway mechanics passed both `/mechanics/` and `/hosted/mechanics/`, including exact stored bytes/MIME, directory indexes and escaped file names. This verifies gateway transport only, not browser execution or progressive navigation.
- Scratch Linux proof image: `sha256:9c960b2532981a1484e2134f5b4505266ffda7732feb08cf5008c021896a22d6`, `linux/arm64`; platform manifest `sha256:3aa87288dd2480c5c27d0f992640e71412fe2127fecb135a3ffc9a3367b9c82a`. Its test binary used actual Go production trust loading with `NewSharedReader(..., nil)` and prepared native objects at `integration/linux-trust-1796874423` in real MinIO.
- The trusted process with `SSL_CERT_FILE=/ca.crt` passed an exact descriptor/body hit (`0.01s`). Two fresh processes with `SSL_CERT_FILE=""` and `/wrong-ca.crt` each passed by rejecting specifically with `x509.UnknownAuthorityError` (`0.00s` each). No injected TLS transport, RootCAs, fallback root or production CA flag was used. Compose one-off names were `change-saga-shared-local-linux-proof-run-1f5e7fc5917c`, `...-e6812d50555c`, and `...-2c378f143503`; `--rm` removed each on exit. Both host-only CA private keys remain outside images and mounts.
- Current MinIO image index is `sha256:6c8194d34dfed6fdbb5f45aaa8bbf6fdcfe1a2a5f4679477c0b84775e2f5a2ab`; its platform manifest remains the earlier `sha256:f39cf4c87071fa8c6158c3f2b42670cf8537fc00d2fe5b2529458212a95afdf1`. Rebuilt OCI provenance changes the index even when cached binary/platform layers match. Setup recreated only the owned MinIO container, now `0811eab3fc3e19fa77722f444628ecce3b2e38ef7fda4d74f32d129e08f313f0` (Docker VM PID `7373`), preserving its named volume; gateway ID/PID remain unchanged.
- `/current/` still returned **503** after this job. No literal export, full hosted progressive site, ready-versus-held-route browser scenario, production-code change, cloud resource, global trust installation, or volume deletion is claimed. Default macOS CLI local-CA trust is still not proven; the Linux result is a distinct successful production-default trust proof.

## Nginx-only routing correction

This correction starts at exact parent `d0448154a8783f5e5ae95016597e7be00f8e5108`. The rejected custom Go file-origin architecture/commit `a74c04e39ffc14cdb9b9111cfc9db3bc85245784` is not imported. The previous worker checkout, source, image and evidence remain preserved. Only ignored public CA/server certificate, server key and empty fake AWS files are prepared in the correction checkout; no CA/global trust change is needed.

The focused managed command is `hivecontrol exec oneshot 5m -- env GOTOOLCHAIN=go1.26.6 GOMEMLIMIT=512MiB sh dev/shared-minio/.local/check-nginx-correction.sh`, with the correction agent's own context immediately before `--`. The ignored launcher records container IDs, checks the original ownership/loopback exposure, compiles only Python, validates shell/Compose configuration, runs bounded transport checks, recreates only nginx with the cached pinned image and `--no-deps --no-build --pull never`, then runs `python3 check-local.py --gateway`. If validation fails it restores only nginx's previous Compose mounts. Only after independent nginx/MinIO validation may it remove the exact rejected extra container `8a048b19cec7de8ed229257f16570a8dac0ea165eeefaf510bf0248dd822918b`. No Go compilation, image build, full smoke, Linux/TLS repeat, browser or export belongs to this correction command.

The initial attempt, managed job `ee1f05c0-0587-4498-8c77-3d0b9fe30abd`, exited 1 at `04:18:04Z` before any live mutation: the synthetic transport fixture used paired-case filenames on the case-folding macOS filesystem. Those names are now tested as raw MinIO keys instead. It matched the original MinIO/gateway/extra IDs and the original CA SHA-256 `a9ba7a9fc40690330cc257c23fdf9d4b4659e34a21676c335c7c5cb65ef28efc`. The FIFO granted this lightweight attempt while the root export was still running. After the root operator reaffirmed the existing FIFO submission instructions, the correction proceeded only through that mechanism. No root process is interrupted or duplicated.

The sequential focused attempt `e7a3a832-9db5-4665-b41c-38366f730f15` ran `04:23:20Z`–`04:23:24Z` and exited 1. Requested real MinIO byte/MIME, slash/nonslash, queries, raw names, case, methods, shared headers and real configuration/probe rollback checks passed before an additional encoded-namespace test found a local 404 entering the hosted index fallback with an empty replacement URI. The named fallback now checks for an empty object before proxying, preserving a 404 without any S3 request. The launcher's outer rollback recreated only nginx with the previous mounts, yielding container `9b1d6fc97887d157cfb284286bf87ae81f4c3f0f281713fa82a34cd0c5091f39`; MinIO and the exact extra container were unchanged. Before/after inspect evidence is retained in ignored `.local/`; the previous worker's checkout remains untouched.

The corrected sequential job `0fbb6aef-2a22-4b11-bcc0-18b7664b207b` queued at `04:24:06Z`, ran `04:24:51Z`–`04:24:57Z`, and **exited 0** using exactly the bounded command above. Python compilation, shell syntax, Compose `config --quiet`, manifest refusal/order/upload-failure/source-preservation checks and test/reload/probe rollback passed. Real nginx/MinIO checks passed GET/HEAD bytes, MIME and length; root/slash/nonslash/explicit indexes; repeated visitor and S3 API query arguments; Unicode/space/literal `%`, `?`, `#`, `%2e%2e` directory and `%25` names; paired-case/wrong-case; missing paths; method denial; encoded-namespace rejection; and unchanged opaque shared headers. The deliberate `invalid_nginx_directive` error in the log is the expected configuration-rejection rollback test. No Python fixture was uploaded to `/current/`; its synthetic upload calls are mocked.

Final gateway container is `13b3f64d0a2b9cd14c4df861682b1216a16bd9421d79c9657669c8f9f7d3dabc`, using the unchanged pinned nginx image, with nginx config, local includes and server certificate/key mounted read-only from correction checkout `774a250c-02b0-480e-9744-05138efc14fb`. MinIO remains exactly `0811eab3fc3e19fa77722f444628ecce3b2e38ef7fda4d74f32d129e08f313f0`, image `sha256:6c8194d34dfed6fdbb5f45aaa8bbf6fdcfe1a2a5f4679477c0b84775e2f5a2ab`, with named volume `change-saga-shared-local-data`; CA fingerprint remains the value above. Ports remain only `127.0.0.1:18090`, `127.0.0.1:18080`, and `127.0.0.1:18443`. After successful nginx-only checks, only exact extra container `8a048b19cec7de8ed229257f16570a8dac0ea165eeefaf510bf0248dd822918b` was removed; a subsequent ID-filtered Docker listing was empty. Its image, source checkout and retained evidence were not removed or edited. Ignored `correction-before-e7a3a832.json`, `correction-before.json` and `correction-after.json` retain inspect evidence.

`/current/` was explicitly checked to remain **503**. This correction proves labelled storage-gateway mechanics only. It makes no actual native export, hosted product, browser, ready-versus-held-route, repeated SDK/TLS/Linux trust or canonical root acceptance claim. No Go or Docker image build, full smoke, export, browser session, cloud account or global trust change occurred. The active gateway mounts require preserving this worker checkout and ignored `.local` state after integration.

A concrete pre-upload follow-up confirmed `StaticEntries` always emits an empty root `.nojekyll` (`staticrouteentries.go:249`), which suffix-only MIME fallback previously refused. Only that exact marker receives the explicit transport MIME above. Its source bytes must be empty and its manifest digest is checked normally; the native `VerifyStaticExport` step in `upload-site.sh` is unchanged. The synthetic complete file table now includes the marker and checks the actual mocked upload tuple `(b"", "text/plain; charset=utf-8")` plus SHA-256 `e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855`. Wrong digest, nonempty marker (even with a matching digest), unrelated dotfiles and unknown extensions are refused before any upload or activation. Manifest-last and failure-preserves-routing checks include the marker transfer.

The follow-up command was `hivecontrol exec oneshot 2m -- env GOTOOLCHAIN=go1.26.6 GOMEMLIMIT=512MiB python3 dev/shared-minio/check-local.py`, using the same agent's context immediately before `--`. Managed job `9ea89a14-f32b-4a35-9223-74c1e6e14b40` queued at `04:28:01Z`, ran `04:28:13Z`–`04:28:14Z`, and **exited 0**. This reran only the bounded synthetic transport/refusal/upload-order/rollback tests; it performed no real site upload, nginx/container mutation, export, Go build, full smoke or TLS/browser repeat. Earlier real nginx/MinIO mechanics evidence remains applicable to the unchanged gateway configuration. The marker follow-up is folded into the same single correction commit on parent `d0448154`.

## Scoped progressive native acceptance attempt

At exact accepted parent `e2b9264dc7e198b9025c793ad881a1dfd1c10159`, the
new gated `internal/server/sharedhostedminio_test.go` and browser probe used
actual committed `watchNarrativeFixture` selections, the normal native
preparation/runtime, nil-client SDK publication, existing MinIO and the
unchanged ordinary nginx gateway. There was no custom origin/backend, response
replacement, copied native deployment, fetch/XHR replacement, cloud resource,
service recreation, volume reset or trust installation. This is bounded fixture
evidence, not literal-repository or canonical acceptance.

All managed commands used this worker's own host-provided context immediately
before `--`, the active correction checkout's `with-local-env.sh`, Go 1.26.6,
`GOMEMLIMIT=512MiB`, `-p=1 -parallel=2 -count=1`, and existing loopback services.
The eight-minute jobs ran only
`go test ./internal/server -run '^TestSharedHostedMinIONativeAcceptance$'
-timeout=6m -v` with explicit local opt-in, installed Playwright and a fresh
absolute evidence directory. The wrapper supplied fake local credentials,
empty AWS files and the explicit loopback SDK endpoint; guards ran before SDK
configuration discovery. No queued/running job was duplicated.

- Job `0690d7c0-cd98-4540-a7f2-434e609ed630`, PID `99449`, ran
  `2026-12-10T05:19:37Z`–`05:20:30Z`, exited **1**. HOME's actual native raw
  bytes, unchanged descriptor/status/native media/headers and all runtime
  bootstrap bytes/MIME passed. The fixture incorrectly expected `/features`
  before product acquisition; native traversal prepares those directories
  later. It failed before launching a browser. Source commit was
  `ccff07d327d8e92c69649805d9333e851456d751`; retained evidence is
  `/tmp/sharedhosted-minio-e2b9264-first{.log,/initial.json}`.
- Sequential corrected job `3c7e1ca4-8c6c-46d3-add5-08404b2d00eb`, PID `26858`,
  ran `05:22:51Z`–`05:27:39Z`, exited **1**; test time was `261.49s`, package
  time `261.857s`. It held the real `/features/core` product owner, then
  delegated actual capture; a second real technical-owner hold allowed
  observation after directory traversal without changing traversal. All
  original nil-client native publications reached actual MinIO. Source commit
  was `7fba1f2107b04e1770525df68db475eeda8e773d`, context
  `context:v1:sha256:df7cc7b6438ee805a7042618e2ef9d5efd6e211e4d916dd190984362d106f1d7`.
  Exact native envelope/raw-byte checks passed HOME Full, all sixteen actual
  `/features` shell/query variants and all four `/features/core` shell variants.
- Chrome `159.0.8154.59` issued **35 GET requests**, with **zero page errors**.
  It browsed real native HOME while product capture was held, followed the
  original `/features/core` link to an honest visible pending/retry error,
  loaded actual derived CSS with SRI and actual packaged fonts, and preserved
  global fetch/XHR. Direct navigation and reload of the held Full route both
  returned **404** at this parent. The pending-state screenshot was visually
  inspected. Browser continuation failed its `120s` native-milestone wait;
  directory readiness arrived afterward. No successful HX/lazy continuation,
  ready direct reload or two-context browser result is claimed.
- Native preparation itself completed with **six joined `surface is not
  completed` errors**, rather than a timeout. All **147** native completion
  envelopes remain in `native-first.json`. The earliest six units are fragment,
  history and deprecation reads for the `other` and `story` narrative targets.
  A real gateway GET audit found **selection 200, binding 404, ready 404** for
  every one of those six exact canonical selectors. Their original native
  cache objects/descriptors were published. The inferred cause is the runtime
  `deliveryUnits` early `assets == nil` prerequisite refusal before native
  infrastructure acquisition, with no later retry in this plain selection.
  Root owns that runtime correction; this worker did not remove these reads,
  normalize the failure, fake readiness or edit production code.

Full failure evidence is retained at `/tmp/sharedhosted-minio-e2b9264-second.log`
and `/tmp/sharedhosted-minio-e2b9264-second/`: `native-failure.json`,
`native-first.json`, `six-native-readiness.json`, `browser-evidence.json`,
`browser.log`, `initial.json`, `first-ready.json`, `phase.json` and
`held-native-product.png`. The first-ready milestone means the independently
observed product/directory stage, not complete native selection success.

The independent strict native-cache read check then passed in managed job
`9d5b43a8-e406-45af-8869-06907216c4d8` (two-minute bound). It ran only
`TestSharedHostedMinIOExistingNativeRead` with a 90-second Go timeout, using
this worker's retained actual SDK descriptor/body evidence and a fresh real Git
fixture (`79e141daf7ed6449abeed48f5a39f3ac3c84f67a`). Two isolated normal owner
cache locations each performed exactly the native input descriptor GET then
output object GET over strict CA/hostname-verified HTTPS, with **zero observed
projection renders**. Test time was `1.09s`, package time `1.484s`. The shared
input was `input:v1:sha256:de9612c2e1fc68d882a1ad115d197e1f01760cd95e25b41382bcfbf689cbf914`.
This proves existing direct-input native reuse despite missing hosted readiness;
it does not imply the hosted lazy route is ready. On macOS the existing reader
transport seam loaded only the command-local CA; default macOS CLI trust is
still unproven, separate from the earlier Linux production-default proof.

The same managed job ran both new tests without opt-in: both skipped before
SDK/network discovery and the package passed (`0.412s`). Logs are
`/tmp/sharedhosted-minio-e2b9264-readers.log` and
`/tmp/sharedhosted-minio-e2b9264-skip.log`; detailed read paths and source are in
`/tmp/sharedhosted-minio-e2b9264-readers/{cold-readers,read-source}.json`.

Final progressive acceptance is **blocked** pending root's exact accepted
runtime/prerequisite and native-outcome/pending-entry baseline. Two committed
hosted contexts, original-link recovery/reload, actual SDK raw-object PUT reuse
counts and the later browser assertions are implemented probe targets but were
not reached and are not passing evidence. `/current/` remains an independently
unpublished export, and no complete manifest or full-site success is claimed.

A supplemental read-only browser check reused **the same** already published
native fixture, without another preparation call or any S3 writes. It runs the
probe's explicit `existing-native` mode with
`CHANGE_SAGA_HOSTED_MINIO_EXISTING=/tmp/sharedhosted-minio-e2b9264-second` and a
fresh output directory, through the same active local wrapper and installed
Playwright package. Every browser job had a two-minute managed bound, ran only
this worker's browser and exited before the next was submitted.

The first two attempts (`15eb5fb1-235d-4941-9d27-be0f36337291` and
`44c5e6fd-2b17-47b6-a969-a157ba4f3965`) exited **1** because the probe watched
adapter error markup instead of the original native lazy-fragment placeholder.
The diagnostic retained DOM and event traces showed that native callbacks did
run: the page-root `htmx:load`, OOB `afterSwap` events, shell readiness and
sequential native scripts were present. Both fragment placeholders already
showed the native failure/reload message. This was a probe assertion error,
not evidence of a production callback defect; no synthetic error UI was added.

The corrected confirmation job `868df876-4439-4dcc-8305-151df9b6095a`, PID
`37336`, ran `05:37:04Z`–`05:37:05Z` and **exited 0**. It recorded **39 GETs**,
**zero page errors**, actual HOME-to-Core native HX and title change, native
page-root/OOB callbacks, unchanged bootstrap/context and both original visible
“This explanation could not be loaded. Reload the page to try again.” messages.
The native prose was correctly absent. The screenshot was visually checked.
This passes the independent native HX and visible failed-prerequisite probe;
it does **not** turn the original full progressive attempt green, prove a
successful lazy read, repair missing readiness or establish final acceptance.

Evidence is retained in
`/tmp/sharedhosted-minio-e2b9264-existing-browser-confirm/`: JSON request/event
counts, DOM, two screenshots, and the adjacent `.log`. Earlier failed diagnostic
runs retain their own logs, DOM and evidence directories. The probe's existing
fixture mode has its own 90-second watchdog, armed through bounded close and
owned kill fallback. Runtime/prerequisite and pending-entry fixes, two-context
reuse and successful original-link/reload acceptance still await root's exact
accepted baseline.

The stricter `TestSharedHostedMinIOHOMEBeforeHeldHistory` now gates the first
native `SurfaceHistory` `/api/history` typed selection before owner acquisition
or `DescribeSurface` can touch old trees. It leaves the default nil-client
native publisher intact and uses the actual runtime constructor, MinIO and
nginx. Once accepted ordering makes HOME available, its `history-home` browser
mode will verify native shell readiness, scripts and CSS/SRI while that owner
is still held. Cancelling the bounded owned call is permitted only after the
observation; every non-cancellation error leaf remains a failure.

On unchanged production `e2b9264`, managed job
`bfa5fdea-bb5f-4a70-85be-5a5db4d81cd3`, PID `89667`, ran
`05:41:23Z`–`05:41:51Z` and **exited 1 as the negative control should**. The
focused test took `1.79s` (package `2.190s`): first history target `other` was
held before acquisition, HOME returned **404**, and **zero HOME native units**
had completed. Source commit was `41bf922430d40b1a51839c2a1cef6c98ef026a9b`.
The owned worker was cancelled/reaped, retaining the preceding genuine
`surface is not completed` alongside cancellation errors and recording
`onlyCancellation: false`; that prerequisite error was not hidden by a generic
cancellation pass. No browser was launched because the prerequisite assertion
failed. The same two-minute managed job then verified all three gated tests
skip without opt-in and the package passed (`0.381s`). Exact command was the
active wrapper plus explicit local opt-in and fresh output directory, running
only `^TestSharedHostedMinIOHOMEBeforeHeldHistory$` with `-p=1 -parallel=2
-count=1 -timeout=90s -v`, then the normal default-skip regex. Evidence remains
in `/tmp/sharedhosted-minio-e2b9264-held-history{.log,/history-held.json,
/history-worker-result.json,/initial.json}` and adjacent `-skip.log`.
Root's accepted early-stage ordering fix is still required for the positive
history-held integration check; no WIP or production changes were imported.

Root then explicitly accepted ordering/derived-guard correction
`0d4fe2ceeed19ff700bfdb1f2c9505eab6a1c4d3` (parent `e2b9264`). With the
owned checkout clean and every owned job exited, only that exact production
commit was imported, as local cherry-pick
`327eb23a0995e076fc4684c58b010bc337e5d2d2`. No outcome draft or WIP was imported.
MinIO and gateway health remained 200; `/current/` remained 503.

The same strict HOME-before-first-history test **passed** against that accepted
fix in managed two-minute job `a092c34f-347c-48f2-8e76-11fdbe8e4c4f`, PID
`13790`, `05:43:40Z`–`05:44:11Z`: test **8.52s**, package **8.895s**. Actual
HOME Full raw bytes, unchanged native descriptor/status/media/headers and every
runtime bootstrap artifact matched through the ordinary nginx/MinIO path while
the **first** typed history selector was still held before owner acquisition
and Describe. The native publisher remained the normal nil-client SDK path.
Chrome issued **32 GETs**, with **zero page errors**, and verified actual native
shell readiness, sequential scripts, loaded CSS/SRI and the original context.
The screenshot was visually inspected; a native Linked code drawer was visible
and initially blank, so no completed secondary read is inferred. Cancellation
then reaped only the owned worker: its complete retained error aggregate had
`onlyCancellation: true`, with no hidden prerequisite error before this hold.

Fixture source commit was `34155477ad7d4eedc281bfae5f567ba0c41e588f`, context
`context:v1:sha256:8d2ca31ef9cd40a2095425f276d5183e8e1dc97068518d8ba7368c793a7f8211`.
Evidence is `/tmp/sharedhosted-minio-0d4fe2c-held-history.log` and its adjacent
directory: `history-held.json`, `history-worker-result.json`, `initial.json`,
`browser-evidence.json`, `browser-dom.html`, screenshots and browser log.
The exact focused wrapper/Go command and flags match the preceding negative
control, adding only the installed Playwright package and a fresh output path.
This establishes the positive ordering integration for the accepted fix, not
completed history, a complete fixture selection or canonical acceptance. Final
pending Full direct/reload and two-context checks still await root's exact
accepted native-outcome commit.

One explicit diagnostic exception to the wait for the final combined root hash
ran **only** the stored-fixture Node/Chrome probe, with no Go build, publication,
new server, synthetic event or response replacement. Managed one-minute job
`9f5bf129-30af-4f1f-91cb-74320c1d9396`, PID `40882`, ran
`05:47:10Z`–`05:47:13Z`, **exited 0**, and then stopped. It used the same old
`e2b9264` stored fixture/source `7fba1f2107b04e1770525df68db475eeda8e773d`, not
a new acceptance fixture or an unaccepted production import.

The extended probe records console errors, request failures, downloaded script
byte counts/SHA-256, actual installed runtime functions, both `htmx:load`
`event.target` and `detail.elt` identity/matches, full DOM, URL, computed
visibility/rectangles and native fragment-loading attributes. It found:

- **39 GETs**, zero page errors and zero request failures. The sole console
  error was the actual `/favicon.ico` 404; it is retained rather than hidden.
- htmx **2.0.11**, native `onLoad` and all three static transport functions were
  installed. Delivered theme (**2,496 bytes**), htmx (**52,182 bytes**) and app
  (**339,483 bytes**) scripts were HTTP 200, and their actual downloaded SHA-256
  values exactly matched this worker's earlier original native bodies/descriptors.
- The actual page-root `htmx:load` had **both** target and `detail.elt` equal to
  a DIV with empty ID and `matches('[data-page-root]') == true`; native OOB
  events and `shellReady=true` were present. No missing native callback or
  uncaught preparation exception was observed.
- `#page` and its page-root used `display: contents`, explaining their own zero
  rectangles. The active Saga view was visible/block with a **903×427** rectangle;
  both articles were visible at approximately y=298/376 and had empty
  `fragmentLoading`. Both displayed the original native could-not-load/reload
  message. The fragment failure was not a hidden view or fictitious success.

Exact diagnostics, original DOM, screenshots and
`installed-script-native-comparison.json` are retained in
`/tmp/sharedhosted-minio-e2b9264-target-detail-diagnostic/` with adjacent `.log`.
The probe changes only observation; no hydration was forced. This single
exception has settled, and no further run is queued while awaiting the final
accepted combined hash.

Final-test timing/coordination has been prepared **without** a production import,
Go build, MinIO publication or browser run while awaiting root's combined hash.
The proposed selector remains `^TestSharedHostedMinIONativeAcceptance$`. Its
coordination now uses two selected native prefixes instead of two 147-unit
sweeps: Core is initially held for strict pending Full/original-link/reload
checks, then the next actual `/design-system` owner is held after the four Core
shell variants. Before each ready milestone, real gateway GETs must verify HOME
Full, every Core shell, both native narrative receipts and exact original native
bodies/descriptors/status/media/headers. Only then is the unrelated owner
cancelled/reaped; every non-cancellation error leaf is a failure. No unrelated
native read is declared successful or silently dropped.

A `first-browsed` handshake requires original pending Full recovery, actual HX/
lazy prose and ready reload before creating the second Git commit. Second-source
browser checks, retained first-source direct/reload checks, immutable bootstrap,
read-only controls, CSS/font/SRI and actual SDK unchanged native/hosted zero-PUT
reuse assertions remain required. Pending Full transport 404 is now a hard
failure rather than an observational status. Worker results explicitly mark
`completeSelection: false`. The required-readiness evidence is separate from
native completion records, and browser failure promptly stops milestone waits.

Proposed finite bounds: **5m overall native context / 6m Go timeout / 7m managed
host / 4m30s browser watchdog / 2m maximum required milestone inside that overall
budget**. The rationale is the measured 26 native units before Core plus its
four shell units per prefix, versus 147 per old sweep; the accepted HOME-before-
history proof took 8.52s. These are planned bounds for the smaller actual fixture,
not a claimed passing final run. Only Go formatting, JS syntax and diff checks
were performed during preparation. Root's exact final accepted combined hash
and authorization still precede any final test/build/publication run.

Root subsequently accepted clean combined production
`9559f4c91ac65a97d4a262842a2eb2765e71f8ca` and authorized one final managed
fixture/native-reader run behind its own literal job. On the clean owned chain,
only these exact root commits were imported in order, without conflicts or
repicking equivalents:

| Exact root source | Local cherry-pick |
| --- | --- |
| `a5f29235c387024b9c0f015be6aae40f4b43f5ba` | `f97a3975ed5bbdb9cea5f685f8f91712a17a8d53` |
| `a0cd01bab839517222491eec5776bab73d8f14d2` | `4251f9e1a29b46bd74907b11ece50da5d78fb733` |
| `e4e61f0d93a3babe80eae23009eff744ab376722` | `c4511e8c403752b2b4dfc8622d241e382d69bec9` |
| `9559f4c91ac65a97d4a262842a2eb2765e71f8ca` | `1509c3e56356754df0a3e47dcb6f76e0532534e9` |

A source comparison against accepted `9559f4c` found only the owned test/probe
files different under `internal/server`; no unaccepted runtime patch was added.
Static final-test review uses the actual four native shell representations
(Full, read-only Core, kept HX, replacement HX) and the accepted direct pending
button `Retry this captured page`. Pending direct/reload must return HTTP 200
and preserve the exact original request in the fixed entry-v3 context launcher;
Ready must restore the original browser URL. Actual stored pending/Ready entry
bytes and MIME are also compared unchanged. This follows the accepted native
handoff rather than inventing an entry or replacing a response.

The final authorized bound supersedes the smaller proposal: **10m overall
context / 9m30s browser / 5m required milestone inside overall / 12m Go / 13m
managed host**. The prior measured complete fixture sweep was 261s; two such
sweeps would consume roughly 523s before browser/read/cleanup overhead. The
smaller two-prefix coordination remains, while this explicit finite bound
provides measured headroom instead of weakening acceptance. One selector,
`^TestSharedHostedMinIONativeAcceptance$`, includes both strict HTTPS normal-
owner native cache readers and the full retained browser/SDK assertions; no
second duplicate job or literal-repository fixture is needed. Earlier failures
and the positive held-history evidence remain preserved. Execution evidence is
recorded separately after this single queued run settles.

The one authorized final job `09a201a4-6570-427a-b1ad-5321cf6f782e`, PID
`49287`, ran `2026-12-10T06:21:30Z`–`06:22:34Z` and **exited 1**. Its test took
**25.84s** (package **26.242s**). The frozen owned setup was
`8ffa8d724572d043fa8f866df82f8660131ac4a3`, on the exact accepted production
imports above. Command: the active `with-local-env.sh` wrapper, explicit local
opt-in, installed Playwright package and fresh
`CHANGE_SAGA_HOSTED_MINIO_OUTPUT=/tmp/sharedhosted-minio-9559f4c-final`, followed
by `go test ./internal/server -run '^TestSharedHostedMinIONativeAcceptance$'
-p=1 -parallel=2 -count=1 -timeout=12m -v`, inside one `hivecontrol exec oneshot
13m` with this worker's current context before `--`. No duplicate was submitted.

Actual nil-client SDK/MinIO/nginx HOME, original-link pending behavior,
**pending Full direct and reload HTTP 200**, exact native original-request
handoff/bootstrap, CSS/SRI and loaded fonts passed. Fixture source was
`5390a8b8248cd921f4aa8e32a258feaa8b50fcd9`, context
`context:v1:sha256:7f334a13e4432bb67594337667662b69ffec20255883b0574b674019958cfe94`.
Thirty native units reached the unrelated Design System hold. Its owned worker
was cancelled/reaped with **only cancellation errors**; the earlier six
pre-infrastructure prerequisite failures were not present before this hold.
The browser recorded **58 GETs**, zero page errors, actual favicon/pending-
selection 404 console messages, and was closed after the Go assertion failed.

The failure was an **owned test expectation error**, not a native byte or
production header regression. The first required narrative's actual raw body,
digest, descriptor, status (200) and media matched exactly. The test incorrectly
compared ready HTTP headers with the legacy cache `PrepareResult` header slice.
That original cache format intentionally has no headers; normal
`fragmentContent`/`writeIncrementalHeaders` adds `Cache-Control: no-store` outside
the cache. `staticNativeHTTPResponse` explicitly reconstructs this finite native
HTTP policy, and `TestStaticRouteLegacyNarrativeHTTPEnvelopeKeepsNormalIdentity`
provides the existing independent ordinary-handler baseline. Source audit and
actual ready data both showed the correct no-store response, without changing
the header-free original descriptor/input/output identity.

Only the owned required-route assertion was corrected to compare the complete
normal `staticNativeHTTPResponse` contract (including policy, status, media and
headers), while retaining byte-for-byte body and exact original descriptor
checks. It now logs each differing field explicitly and retains native HTTP
receipts in required-readiness evidence. No header was removed/normalized, no
cache descriptor rewritten and no production fix added. This correction has
been formatted/source-reviewed but **has not been rerun** under the one-job
authorization. Current-run lazy recovery, second context, SDK PUT counts and
strict readers were **not reached** and are not claimed passing.

Failure evidence remains at `/tmp/sharedhosted-minio-9559f4c-final.log` and its
adjacent directory: `native-first.json`, `pending-full-entry.json`,
`first-worker-stop.json`, `fragment-envelope-diagnostic.json`, browser JSON/log,
initial selection and screenshot. The earlier `e2b9264` failure, positive
accepted held-history evidence and independent prior native-reader proof remain
untouched. No rerun or additional browser/publication job is queued.

A complete retained-field audit of that same failed attempt confirms:
`bodyBytesEqual`, `descriptorUnchanged`, `expectedInputEqual`,
`nativeOutputEqualsBodyDigest`, `rendererEqual`, `surfaceEqual`, `statusEqual`,
`mediaEqual`, `deliveryIsOctetStream`, `cacheDescriptorHeaderFree`,
`nativeHTTPPolicyCorrect` and `normalFragmentHTTPNoStore` are all **true**.
Only `rawCacheHeadersEqualHTTPHeaders` is **false**, as the documented legacy
cache-versus-HTTP boundary requires. These individual comparisons are retained
in `fragment-envelope-individual-checks.json`; no rerun was used to obtain them.

The corrected fixture now explicitly requires the original narrative descriptor
to remain header-free and the audited native HTTP policy to be exactly
`native-fragment-http-envelope-v1` with exactly `Cache-Control: no-store`.
Full response-contract equality and all body/input/output/renderer/surface/
descriptor assertions stay strict. Root authorized a future single corrected
attempt **after** its separate HTMX repair check; none is submitted before that
condition or against old production merely to bypass the repair. No production
or descriptor was changed by this expectation correction.

### Actual native Onboarding component acceptance

The separate `TestSharedHostedMinIONativeDeckAcceptance` passed all ten strict
Chrome checks on frozen source `92888dd721037633b2d3449c9f678591cba92a97`
after exact accepted provider fix `0f8a30a17752af76e5f6fcf65ce69c08db973747`.
Managed job `088cefe8-2c43-477f-972a-ede260d723e8` ran one selector through the
existing isolated local environment wrapper, with host 8m / Go 6m / native
5m30 / browser 180s / phase 30s bounds. It exited 0: test 11.20s, package 11.563s.
The command was `go test ./internal/server -run
'^TestSharedHostedMinIONativeDeckAcceptance$' -p=1 -parallel=2 -count=1
-timeout=6m -v`, with explicit local acceptance opt-in and a fresh output path.

Real committed Onboarding HTML/SVG sources were captured through existing native
APIs; both selected trees and the original checkout were deleted before normal
native preparation. The actual nil SDK published to the existing MinIO bucket
and ordinary nginx gateway. Native Onboarding click, pending original Slides
reload, repeated one-alert/one-retry behavior and original continuation produced
one native `/decks` swap. Its separately pending HTML asset retained its source
and recovered the same sandboxed iframe through the real `Retry this slide`
button after actual package publication. Real fonts, SVG aspect/reveal hash,
native dark toggle, CSS SRI, read-only controls and unmodified global fetch/XHR
passed; there were 141 GETs, 28 script receipts and zero page errors. Expected
held-binding/favicon console 404s are retained. Exact native descriptor/body/
response receipts and isolated-wrapper digest checks passed; original active
raw bytes were not exposed as a public HTTP object.

The fixture commit was `8853be958f98c2e905d6ccd654a2bcf885eec0a6`, context
`context:v1:sha256:d3c0ffbbceb5c931da36d40d965c3ec05122495dc82906f21e5496749eaa373f`.
Retained evidence is `/tmp/sharedhosted-minio-decks-0f8a-theme/` plus `.log`;
the detailed fixture/API description, exact production imports and preceding
honest red observations are in
[`sharedhostedminio_decks_probe.md`](../internal/server/sharedhostedminio_decks_probe.md).
This was the dedicated direct-capture native component acceptance boundary;
the two-context continuation had not run at that point. Its later result is
below. Literal serving and automatic native catalog publication remain
separate root-owned acceptance boundaries.

### Two-context required-native-prefix acceptance

`TestSharedHostedMinIONativeAcceptance` passed the strict real MinIO/browser
case on frozen `f5e4454eb28b367c9f16d85ba53316a29b3a8a23`, managed job
`b29afa08-6b05-4b45-9e28-d97f2bf2c413`: test 37.58s / package 37.927s,
311 GETs, 47 script receipts and zero page errors. It used the same existing
local services/volume and the isolated fake-credential wrapper. The bounds were
host 7m / Go 6m / context 5m / browser 270s / milestone 120s, one active job.
The exact selector was `^TestSharedHostedMinIONativeAcceptance$` with
`-p=1 -parallel=2 -count=1 -timeout=6m -v`.

Two actual 30-unit native prefixes accepted seven exact required route receipts
each, then independently cancelled/reaped the unrelated Design System owner
with cancellation-only errors. Original pending Full direct/reload returned
HTTP 200, and original Full/HX retry, native lazy bodies/title/OOB callbacks,
ready reload and old original link/reload after a second real commit all
passed. The second commit waited for actual first-context browsing. Native
body/input/output/descriptor/HTTP envelope checks were exact, including the
unchanged header-free legacy narrative descriptor and its separate no-store
HTTP envelope. No source was mixed or normal read omitted.

The first actual source commit was `a295085e546269fc3dcf9bd97a1a155fda8ff62e`,
the second `ba7a7c13d84029344c4aafa0e07829c00888fec6`; their contexts were
`context:v1:sha256:75783ec66cb459cf9863f652224170e025e805ed8c933143f2e03e1de2dc20f7`
and `context:v1:sha256:5103c6e33c788c069e2f62a70ad8475727333a85660f1cae64cd6143d7d059e3`.
The first SDK client was nil; the second was only a recording delegate around
the real SDK. The unchanged native raw object and its hosted raw container
each had one successful checksum HEAD and zero PUTs. Other changed native
objects had eight new PUTs, and changed hosted raw containers had eight new
PUTs; overall successful object HEAD counts were 22 native and 76 hosted.
Two isolated normal-cache readers used strict CA/hostname verification,
fetched only the exact native input descriptor/output object and observed
zero projection renders. This retains the explicit macOS command-local CA
transport caveat; it does not claim macOS default CLI HTTPS trust.

Evidence is retained in `/tmp/sharedhosted-minio-0f8a-two-context-retry/` and
the adjacent `.log`, including `acceptance-summary.json`, exact first/second
native receipts, cancellation audits, SDK events and browser evidence. The
preceding `/tmp/sharedhosted-minio-0f8a-two-context/` failure is preserved: the
probe asserted against the old pending alert immediately after native retry,
while the actual Full body/scripts were arriving. Only the owned wait was
corrected to await a new native page or returned retry error; all original
body/context/no-error assertions stayed strict. No production changed for
that correction. The separate real native Onboarding proof above remains
passing. These are fixture/required-prefix proofs, not literal repository,
automatic-catalog, full-export, complete-site or canonical acceptance.
