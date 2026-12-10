# Shared view configuration

`serve` and `open` accept independent public HTTPS read and background S3 upload
settings. Both absent keep local operation. The configuration is available now;
shared reader, publisher, cache integration and commit watcher operations belong
to subsequent tasks and are not enabled by these flags alone.

```sh
change-saga open \
  --shared-read-base https://cdn.example.com/team/project/ \
  --shared-upload-bucket example-prepared-views \
  --shared-upload-prefix team/project \
  --shared-upload-region us-west-2 \
  --shared-read-timeout 250ms \
  change.saga
```

The operator owns the mapping from that CDN URL to the S3 bucket/prefix. The
read hostname never supplies upload authority. Either the read URL alone or the
upload bucket alone is valid. An omitted upload prefix means the bucket root;
otherwise use slash-separated letters, digits, dots, underscores and hyphens,
without absolute paths, empty internal segments, `.` or `..`. Trailing slashes
are normalized. Format-owned keys are appended by later reader/publisher tasks.
Read URLs require HTTPS and exclude credentials, queries and fragments.
Explicitly configured local/private HTTPS endpoints follow the same validation;
normalization makes no DNS or network calls and does not establish public
routability. Encoded separators and encoded dot segments are refused rather
than silently changing the configured namespace.

The proposed default total foreground shared-read budget is 250 ms, configurable
to any positive duration. It is an implementation policy, not an agreed human
latency target. A future reader must apply it to the whole lookup, including all
GETs and body reads, while uploads use a separate cancellable background budget.

The S3 client factory uses the [AWS SDK for Go v2 standard configuration and
credential chain](https://docs.aws.amazon.com/sdk-for-go/v2/developer-guide/configure-gosdk.html).
An explicit upload region wins; otherwise environment and selected AWS profile
configuration supply it. The SDK has no default region. The managed child
inherits its environment, including `AWS_PROFILE`; AWS secrets never enter child
arguments or runtime state. Only public URL, bucket, prefix, explicit region and
read budget appear under `shared` in `serve status --json` (the duration is
nanoseconds). A changed effective setting replaces the detached server on `open`.

No AWS config or credential resolution occurs during flag parsing, HTTP
readiness, local hits or public read-only startup. The factory loads and resolves
credentials only when explicitly called with a cancellable background upload
context. Missing configuration, region or credentials is a background error;
provider diagnostics are redacted to avoid leaking credential-process output.
Startup provisions no bucket, CDN, policy, account or authentication session.

The transport primitives use relative, format-owned immutable keys:
`fragments/<full-input-key>/descriptor`, `objects/<full-output-digest>` and
`contexts/<full-context-key>/surfaces/<native-surface-hash>/entry`. The surface
hash uses the same fixed native Surface JSON encoding as the local entry path.
These are the existing native descriptor/entry records, not website manifests.
Object containers use `application/octet-stream`; the descriptor retains the
native response media type, since identical bytes can serve different native
representations. JSON records use `application/json`.

Shared network reads are bounded to 1 MiB per record and 64 MiB per object.
These are transport eligibility limits, not new limits on native rendering.
An oversized remote result must miss and leave ordinary local preparation
available. Runtime read/upload operations remain subsequent implementation
work; defining their addresses does not enable synchronization.
