# Local shared-fragment and static-site storage harness

This opt-in harness targets accepted base `db7a9b6c095155dd1fb7d93a3d203fb3ea679ad0` without changing production code. Its Compose project is `change-saga-shared-local`; the only data volume is `change-saga-shared-local-data`. All published ports bind **127.0.0.1**. It neither mounts AWS configuration nor the Docker socket, creates cloud resources, installs tools/trust, nor touches another Compose project. Docker, Compose, Python 3, OpenSSL, curl, and Go 1.26.6 must already be available.

## Design and scope

| Purpose | Local address | Storage |
| --- | --- | --- |
| Signed SDK-v2 S3 writes | `http://127.0.0.1:18090` | Actual MinIO |
| Strict shared reads | `https://127.0.0.1:18443/shared/<prefix>/` | `change-saga-local-objects/<prefix>/` |
| Browser static preview | `http://127.0.0.1:18080/current/` | `change-saga-local-site/releases/<manifest-sha256>/` |
| Explicit mechanics fixture | `http://127.0.0.1:18080/mechanics/` | `change-saga-local-site/mechanics/` |

The fragment bucket contains only native `objects/<digest>`, `fragments/<input>/descriptor`, and `contexts/<context>/surfaces/<surfacehash>/entry` keys below a caller prefix. Publication order is object, descriptor, entry, with immutable conditional writes. It has no mutable latest index and makes **no complete-site claim**. The separately verified whole export uses another bucket. Only after all site objects have been uploaded and read back does the helper update a local nginx routing include for `/current/`; that include is not part of the fragment protocol.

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

Setup generates a harness-only 30-day CA and a server certificate with SAN `IP:127.0.0.1` in ignored `dev/shared-minio/.local/tls/`. Only the server certificate/key are mounted into nginx; the CA private key stays on the host. Nothing is installed in a global trust store. Go on macOS uses the platform verifier and does not honor `SSL_CERT_FILE` automatically (see the official [Go macOS roots implementation](https://go.dev/src/crypto/x509/root_darwin.go)). The gated test explicitly loads this file into a verifying TLS transport through `NewSharedReader`’s existing transport argument; it does not change production defaults. Linux Go defaults honor the variable. A macOS production CLI with its default transport cannot trust this local CA merely through the wrapper, so that full runtime path is not claimed by this harness. `with-local-env.sh` sets command-local `SSL_CERT_FILE`, explicit fake credentials, empty isolated config/credentials files, and `AWS_EC2_METADATA_DISABLED=true`.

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

Append the current agent context before `--` as above. This invokes the existing `server.VerifyStaticExport` against the supplied tree, then checks the exact manifest file set and SHA-256 of every artifact, rejects symlinks, and refuses missing/incomplete manifests or a base path other than `/current/`. It never renders, patches object bytes, renames export files, or silently uploads a fixture. A different export base path requires an explicitly adjusted gateway adapter, not rewriting HTML. It uploads under a manifest-addressed release prefix, conditionally creates objects, compares all remote bytes/MIME, uploads the original manifest last, then activates the gateway include. Existing differing immutable objects fail the upload. An interrupted upload leaves `/current/` on the previous verified release (or 503).

Projection descriptors supply exported artifact MIME. File extensions supply MIME for entry documents and other files without a projection; concrete `_saga/objects/*.bin` use `application/octet-stream`, while the native response MIME stays in descriptors for the existing static adapter. Unknown extensions without a descriptor are refused. The exact source bytes and file names are retained. This is a transport adapter, not a renderer or an independent semantic closure verifier.

MinIO raw S3 does not provide website directory indexes and may add restrictive script headers. nginx maps `/current/` and slash-terminated subdirectories to the exact stored `index.html`, proxies known file names, forwards object Content-Type without compression/body transformation, and removes MinIO's `Content-Security-Policy` and `X-Frame-Options` for the dedicated whole-site locations. Shared-fragment headers are untouched. The gateway has no Change Saga backend dependency. It serves a single chosen release; unknown paths miss normally. Use slash-terminated document routes generated by the export. Runtime query adapters/native response metadata remain the export's responsibility.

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

The live project's bind mounts refer to the worker checkout where setup ran. To reuse this already-running deployment from another checkout, invoke that checkout's `upload-site.sh` (and its `.local` CA/include); otherwise stop this project without deleting its volume and run setup from the new checkout before uploading. Do not assume ignored local files move with a cherry-pick.
