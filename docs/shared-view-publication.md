# Independently ready shared publication

`NewSharedPublishUnit(captured, descriptor, body)` owns one native fragment's
bytes and metadata, validates its supported native descriptor and digest, and
constructs the exact native context/surface entry through `captured.Key()`.
The context must explicitly name committed Saga and source snapshots. Its view
renderer and the descriptor's native producer renderer validate independently;
assets, code and inspectors can have different renderers in the same context.
The caller must prepare or independently match
the descriptor against immutable captured inputs; setting a committed tag on
live working files or passing a HEAD hint does not establish that contract.
There is no raw ContextKey constructor. Dependencies remain the native explicit
empty list: nonempty dependencies are unsupported and rejected before S3 work.
Lazy surface requests are independent publication units.

Call `unit.Publish(ctx, options, client)` only from background reconciliation or
an explicit background operation, with a cancellable context. Passing nil for
client lazily calls `NewBackgroundS3Client`; constructing a unit performs no AWS
configuration discovery or SDK operations. An injected client implements only
the SDK-v2 HeadObject, PutObject and GetObject methods. Configuration discovery,
all stages, reads and retries share a maximum 30-second deadline. Each SDK
operation gets one attempt; each immutable key gets at most three conditional
409 attempts, separated by cancellable 10/20 ms waits.

The operation confirms output bytes, then the deterministic native descriptor,
then the exact context/surface entry. Keys, bounds and container media types
follow [shared configuration](shared-view-configuration.md). Records use the
same indented JSON plus final newline as local persistence. A checksum-enabled
HEAD proves reuse only with matching SHA-256, length and container content type.
Otherwise a conditional `If-None-Match: *` PUT supplies SHA-256 and content type.
A 412 triggers authenticated GET of that exact key, reads at most candidate
length plus one byte, and compares exact bytes and metadata. Identical content
succeeds; conflicting content is never overwritten or deleted. No ETag proof,
mutable latest pointer, growing context map, multipart upload, complete website
manifest, remote cleanup or cloud provisioning is involved.

No Store/global mutation lock spans remote operations. Local eviction after
unit capture cannot invalidate the owned bytes. If local prerequisites are
missing before ownership, the selected reconciler must refetch or recompute
from captured inputs and retry that unit. Failed prerequisites block their
referencing entry; another independently ready unit can still publish. The same
unit can retry or be published concurrently without changing its captured
context. A later context can reuse existing object/descriptor checksum hits
and publish only its new entry; this proves transfer avoidance, not render
avoidance.

Errors identify the failed stage, cancellation/deadline, immutable conflict or
S3 HTTP status while discarding raw SDK/provider diagnostics that could contain
secrets. Factory errors retain the accepted safe configuration/credential
categories. Callers must observe/report these errors independently of local
render success. The selected background worker now uses this primitive;
foreground handlers remain readers and local persistence handoffs. Website
bootstrap and route readiness use the same conditional engine through the
[progressive hosted delivery adapter](shared-progressive-hosting.md).

Focused `SharedPublish` tests use an injected in-memory SDK client and a real
SDK-v2 client with static fake credentials and an in-process fake HTTP transport.
They inspect operation order, conditional writes, exact stored native bytes,
checksums, metadata, reuse, GC ownership, conflict, attempt bounds, cancellation,
credential denial and concurrent convergence. They do not access an AWS account,
bucket, user credentials or actual provider network, and do not certify WAN,
S3-origin or CDN visibility.
