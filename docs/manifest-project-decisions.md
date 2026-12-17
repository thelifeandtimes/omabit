# Manifest-project decisions

## MP001 — repository configuration and developer control

Date:2026-12-08. Status: implemented; complete development workflow verified in VM08.
Evidence: the owner's current implementation request and `internal/projectmanifest`.
Supersedes the proposed fixed project-member loom/native-control restrictions and
mandatory runtime backport-versus-upgrade choice for this new fake-project API.
It does not change legacy project plans or live identity rules.

Use a versioned Git-friendly manifest, operation/ship/project/default precedence,
and explicit runtime profile/image/binary inputs. Keep strict identity, ownership,
copy publication and operation-receipt checks around effects. Developers choose
runtime compatibility, checkpoint policy, labels and overrides. Skills explain
tradeoffs rather than implementing a bespoke test scheduler.

## MP002 — advisory aggregates, hard ship limits

Date:2026-12-08. Status: implemented and tested with a real disposable fleet.
Evidence: owner direction, `internal/workspace/observe_linux.go`, focused VM02.
Supersedes the proposed parent project cgroup and filesystem quota design.

Aggregate RAM/CPU/disk values are alerts. Per-ship Docker ceilings stay enforced.
Actual usage and configured limits have separate meanings; missing observations
remain unknown. Storage accounting declares its scope and reflink limitations.
No threshold violation triggers a stop, prune or allocation rewrite.

## MP003 — one mutable fleet, flexible saved copies, explicit cleanup

Date:2026-12-08. Status: implemented; checkpoint, restore and cleanup verified in VM08.
Evidence: owner direction, publication-journal fault tests and workspace code.
Supersedes the proposed automatic expiry and concurrent checkpoint branching.

One project owns one active network/fleet. Multiple immutable checkpoints retain
resolved settings, artifact identities, provenance and free-form metadata. Copy
policy is configurable. Interrupted publication is reconciled from source and
destination evidence without replay; Stop alone does not erase uncertainty.
Explicit disposal, checkpoint deletion, project deletion and selected artifact
pruning remain separate operations. Existing shared/live resources are excluded.

## MP004 — brass output is an attachment

Date:2026-12-08. Status: verified in focused VM08.
Evidence: focused VM02 generated brass successfully but curl refused its response
at the old1 MiB bound. The checked `app/lens.hoon` returns `%sag` as an octet-stream
HTTP attachment, while `gen/pill/brass.hoon` accepts a list of desks. VM04
also exposed the container umask; output is now exclusively created with mode0600.
VM08 built, hashed and exported the brass attachment successfully.

Stream the attachment into the selected fake's private output directory with a
4 GB bound, verify the response type, hash the resulting file, then register it.
Do not collect pill bytes in management command output or assume Lens writes a
Unix file itself. A failed/lost download keeps its operation-specific output for
explicit review; it never automatically reruns compilation.

## MP005 — native socket addresses and local clients

Date:2026-12-08. Status: verified in focused VM02.
Evidence: all three fake sockets existed; connecting by the full host path failed
with AF_UNIX path too long, while a pier-relative socket path connected.

Keep the requested socket in its own pier, without TCP publication. Clients use
`.urb/conn.sock` with the pier as their working directory. SSH stream forwarding
may use an owner-private short-path alias. The absolute path remains observable
for tooling that can resolve the directory separately.

## MP006 — uncertain completion stays fenced

Date:2026-12-08. Status: implemented and race-tested.
Evidence: `TestWorkspaceUncommittedCompletionRequiresRecoveryWithoutRestart`
and the existing restart/publication/failed-boot fault tests.

A worker leaving the active-operation map does not prove that its effects or
final receipt committed. A durable queued/running receipt with no live worker
becomes interrupted before another mutation is admitted. Explicit Stop and
reconciliation remain available; unrelated projects remain independent. This
covers storage-write failures without waiting for a process restart, and avoids
both blind retry and permanent quarantine with no supported recovery action.

## Qualification update — 2026-12-08

The frozen rc.4 binaries from `1bb582c89bb7f5d164e54c52b53525ead7fc0b95`
passed the complete VM09 workflow, including all eight conventional fake codes.
This advances the runtime evidence for MP001–MP005 from development builds to
the exact candidate artifacts. MP006 retains its source fault/race evidence;
successful runtime checks do not replace the injected failure tests.
The packaged desktop also passed isolated activation and restart. See the
[qualification record](releases/0.6.1-rc.4/qualification.json) for hashes, preserved
baseline desktop warnings, support scope and untested cases.
