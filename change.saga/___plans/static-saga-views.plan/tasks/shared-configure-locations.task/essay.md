# Configure shared reads and publication independently

Let a developer opt into reading public prepared views and contributing prepared views without choosing a cloud vendor. Add proposed server options and CLI flags `--shared-read-base`, `--shared-publish-dir` and `--shared-read-timeout` to `serve` and `open`. The read base is an HTTPS URL, including any static-host project prefix; the publication location is a separately named writable directory outside the repository and authored Saga. Either direction can be configured alone. Both absent preserve ordinary local operation. This Task serves the existing reuse-and-populate-shared-views story.

## Chosen first transport and current entry points

The first publisher writes immutable files to a shared mounted directory or the document root of an operator-managed static host. This is a concrete file transport, not an S3 adapter or a cloud uploader disguised as a path. A local staging directory reaches a remote CDN only when the operator supplies the mount or synchronization; document that boundary. The user has not selected an upload provider. Do not add a provider registry, credentials, executable hooks or a GitHub deployment service. The manager must describe the mounted-directory scope accurately when accepting the Plan; a later requirement for direct bucket upload calls for a concrete transport change.

Edit `Serve`, `ManagedOptions`, `startDetachedServer` and `runManagedServer`. Today the CLI forwards the opening range but no shared options. Detached reuse compares only against/head. Thread the new values into the spawned command, save the effective non-secret configuration with runtime state and include it in reuse matching, so changing destinations cannot silently reuse a server with old settings. Keep loopback serving and current HTTP endpoint contracts. Do not add these flags to every query command through `registerOpenFlags`.

## Implementation and limits

Normalize the read base once, join only format-owned escaped digest paths beneath its prefix, and reject invalid URL/directory configuration with a useful CLI error. Resolve the publication path without putting portable context identity under the absolute local path. The proposed default total foreground read budget is 250 ms, configurable to a positive duration; this is an implementation policy, not a human-agreed latency target. It covers the full descriptor/object chain, not a fresh timeout for every GET. Background reconciliation gets its own cancellable operation budget and never borrows the foreground deadline.

Document read-only mode, publish-only mode and a split CDN-read/mounted-origin-write example. Explain that public prepared content is the first scope, private GitHub authentication is deferred, and filesystem publication requires atomic create-if-absent semantics supported by the existing store helper. A failed mount is a publication error, not a reason to alter local endpoint output.

## Dependencies and verification

Consume the normal local cache and the export artifact contract after the export phases; the manager links the completed export closure Task before execution. Assumptions `shared-transfer` and `bounded-cache-cost` remain unverified; related outcomes are `automatic-sync`, `team-reuse` and `response-before-caching`. The walkthrough's shared configuration section will link this Task.

Add CLI tests for flag parsing, independent read/write values, detached argument forwarding and replacement when the effective shared configuration changes. Extend the existing managed lifecycle test without changing its status/stop semantics. Run `go test ./internal/cli ./internal/server -run 'SharedConfig|ManagedServerStatusAndStopLifecycle'` after adding the focused cases. The manager inspects actual spawned arguments and an unconfigured local launch. No cloud deployment or provider access is demonstrated by this Task.
