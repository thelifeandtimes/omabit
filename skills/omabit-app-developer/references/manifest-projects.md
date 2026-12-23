# Manifest-backed fake projects

Use this workflow for `omabit.manifest`, configurable fake fleets, checkpoints,
brass pills and project dashboards. It requires `project-workspaces-v1` and
operator access. The legacy `project-register` family has different IDs and
contracts. No private Azimuth chain is provisioned.

## Reading a desktop deployment

Use the Help prompt's exact binary and profile environment. Run `project list`
with `--runner NAME --expected-runner-id ID` to find the saved manifest projects,
then `project observe` with the same flags and `--project NAME` for live status.
Verify the project ID and generation. Inventory alone cannot tell you whether a
ship is running. The monitor groups both kinds of projects under a runner's
**Projects** section. Legacy entries come from the collector's reservations.
An ordinary `~zod` can coexist with several project members named `~zod`.
Keep each selection bound to its own inventory and runner.

## Repository workflow

Use the matching `omabit` binary, registry/profile and expected runner identity.
`project init --project NAME` writes a new version-1 JSON `omabit.manifest` without
overwriting. `project plan --manifest FILE` resolves it offline. Once startup is
authorized, `project up --runner RUNNER --expected-runner-id ID --manifest FILE`
stages artifacts, saves configuration and starts the fleet. `apply` saves without
starting. Opening/reading a repository executes no code and starts nothing.

Precedence: operation override → ship settings → project defaults → Omabit
defaults. Overrides are retained in receipts/effective settings, without rewriting
Git. `project export` returns the saved base manifest; `status` includes actual
member settings and immutable runtime image IDs. Checkpoints capture effective
settings, including operation overrides.

Project `defaults` and ship `settings` accept `loom` (30–34), `native_control`,
`memory_gib`, `cpu_cores`, `snapshot_minutes`, `runtime` and `pill`. Omitted
defaults are loom31, native control off, 4GiB RAM, 2CPUs, 2-minute snapshots,
official runtime and recommended-apps pill. The starter opts into native control.
HTTP is runner-loopback only; port0 selects an available port. `conn.sock` remains
in its pier and is not published. Members share one Docker network namespace.

Runtimes are developer policy: `{"profile":"ID"}` selects an installed immutable
profile; `{"image":"personal/vere:tag"}` selects a personal image. Optional
`binary` overrides `/bin/urbit` inside an explicit compatible image. Tags resolve
to an image ID retained with the working fleet; no Omabit vetting claim is implied.
Stop before changing ship/runtime settings. Images need Linux/amd64, `/bin/sh`,
and a compatible Vere invocation; the pill builder also needs `/usr/bin/curl`
and private Lens support. Check the capabilities the particular harness uses.

Artifacts use repository-relative files or explicit HTTPS sources. Staging pins
SHA256 and byte count. Keep pins in Git for reproducibility. Content-only exported
manifests require the blobs on the destination runner or corresponding source
files/URLs restored before staging. The runner-wide collection deduplicates
personal binaries/pills; each project gives pills names and provenance.

## Desk work on a member

Requires `project-workspace-desks-v1`. Read `urbit-collector app-policy` for the
selected runner and find the label `PROJECT / MEMBER`. Pass that target's
`instance_id` (form `ws-<project ID prefix>-<member>`) as `--instance` to
`app-preflight`, `desk-list`, `desk-plan-create` and the other desk commands. The
manifest's bare member ID is not an instance ID and may repeat across projects.

Start the member and wait for the project operation to finish before live desk
reads or effects. Grants stay with one project generation: stop/start keeps them,
while dispose or checkpoint restore needs new grants from the user in Setup.
Replan after any project operation, because it changes the revision. Gall desks are
supported; managed Grubbery source/restart recovery refuses manifest members.
Without the feature, `target-unresolved` means the runner is too old for this
workflow. Do not substitute raw Dojo, Eyre or `conn.sock` commands.

## Resources and concurrency

`budgets: {"memory_gib":32,"cpu_cores":6,"disk_gib":40}` is advisory: exceeding
thresholds emits alerts, never automatic stopping, throttling or pruning. Per-ship
RAM/CPU limits are real; memory-swap equals memory, granting no swap. Loom is
virtual address space, not a RAM allocation. Compare host availability and actual
usage before raising parallelism or starting memory-heavy compilation/maintenance.

`workflow.parallel` defaults to2; `up --parallel N` overrides it. Agents decide
whether tests need sponsor-first ordering using repeated `--member ID`. There is
no automatic scheduler/checkpoint recipe. `ready_seconds` defaults to1200 and
`stop_seconds` to300, configurable up to86400. Readiness timeout retains the
container; graceful-stop timeout retains the writer without SIGKILL.

`observe` returns actual settings/states, usage, host headroom, disk scope and
alerts. Unknown is not zero. Disk includes working generations, checkpoints,
staging and referenced artifacts; shared Docker layers/engine storage are excluded
and reflink extents may count twice. `budget` edits only advisory thresholds while
ships run. Export/reconcile those edits into Git.

## Fake hierarchy convention

| Galaxy | Star | Planet | Moon |
|---|---|---|---|
| `~zod` | `~binzod` | `~donryg-ribwyt` | `~doznec-donryg-ribwyt` |
| `~nec` | `~binnec` | `~ribser-poltyc` | `~doznec-ribser-poltyc` |

These derive from atoms0/1, 512/513, 66048/66049 and `2^32 + planet`. Edit the
manifest to choose others. Sponsor fields document a convention, without chain
provisioning or mandatory closure for deliberately partial fake fleets.
Verified deterministic fake codes may be saved as `login_code` metadata, in Git
or fixture guidance. Bind verification to the exact fake and boot inputs; do not
invent codes or copy live-ship credentials. Routine observation needs no code read.

These standard fake-key codes were observed in the disposable VM08 workflow
with the release-pinned bootstrap and generated brass (2026-12-08):

| Fake | Conventional `+code` |
|---|---|
| `~zod` | `lidlut-tabwed-pillex-ridrup` |
| `~nec` | `ropnys-batwyd-nossyt-mapwet` |
| `~binzod` | `podrym-dilhul-bontus-dabfyr` |
| `~binnec` | `palfen-finrem-watryx-foslyd` |
| `~donryg-ribwyt` | `lavtem-siclup-misnus-lomseb` |
| `~ribser-poltyc` | `mipmyr-livnep-raltes-dathep` |
| `~doznec-donryg-ribwyt` | `rivlun-nampex-lagpet-lodped` |
| `~doznec-ribser-poltyc` | `tolped-sondec-mocmer-barnyl` |

The starter includes them as editable `login_code` metadata. A custom pill or
runtime that changes fake-key conventions must supply its own verified values.

## Checkpoints and reuse

One project has one mutable working fleet and multiple immutable named checkpoints.
`checkpoint save NAME --stop` cleanly stops all members, verifies no container
retains writable mounts, then copies the complete fleet. It records identities,
effective settings, content fingerprints, runtime IDs, pill provenance and optional
`--metadata '{"git_commit":"...","suite":"..."}'`. Without `--stop`, writers
must already be stopped. This is not a transaction over external services.

`checkpoint restore NAME --stop` prepares a new working generation and selects it
only after every copy verifies. It retains the previous generation until explicit
disposal. `up` starts the selected generation. Restore accepts ship overrides.
`workflow.copy_method` is `auto` (try reflinks), `copy`, or `reflink` (refuse when
unsupported). Mutable piers are never hard-linked. Partial copies stay in staging.

After applying a target manifest, `member import --member ID --source
/absolute/runner/stopped-fake --acknowledge` copies a prepared stopped fake.
`member clone --member ID --source-project NAME --source-member ID --acknowledge`
copies a stopped project member. Identity is preserved; cloning cannot rename a
ship. Stop/remove the source container first. Sources are neither moved nor reset.
Ordinary standalone/live management records are not modified.

Status exposes paths/fingerprints for the developer's own backup tools, Git tags
and harness recipes. Do not edit immutable checkpoints; restore working copies.

## Brass pills

`pill build NAME --member ID --desks base,APP` uses `+pill/brass` by default and
registers the hashed output with producer, generation, runtime, recipe, desk
revisions/hashes and source checkpoint. The collection also records the producer's
resolved settings, including a personal binary hash. If a desk changes during
compilation, output is retained for review instead of assigning false provenance.
`--recipe` permits another generator.
`pill register NAME --source FILE` imports an existing pill with optional metadata.
Select collection names in project/ship `pill` settings for future fresh boots;
changing a pill never resets an existing pier.

After a lost build reply, inspect the original receipt and the uniquely named
`.urb/put/omabit-REQUEST_ID.pill`. Do not blindly repeat a costly build: it may
have completed in the ship. Register a verified finished output explicitly.

## Recovery and explicit cleanup

Accepted actions retain actor-bound request IDs, expected revisions and receipts.
CLI output supplies an ID before dispatch. After a lost reply use `operation
--request-id ID` or `--resume --request-id ID`. Closing the client does not cancel
runner work. Exact retry returns the receipt; changed inputs under the ID refuse.
Restart records interruption and never automatically replays effects.

After review, `stop` removes known writers; `reconcile --acknowledge` checks
ownership/writer absence, handles a confirmed stale container PID-1 lock and can
adopt a fingerprint-verified copy after interrupted publication. It never redoes
an uncertain build/start/copy or repairs pier contents. An incomplete initial boot
needs explicit disposal or a complete stopped import. Stop alone does not erase
recovery uncertainty. Never edit SQLite/state JSON to clear a failure.

- `dispose` stops/removes working fleets, retaining checkpoints/pills.
- `checkpoint delete NAME` removes one selected checkpoint.
- `discard-staging --name ORIGINAL_REQUEST_ID` removes an earlier inactive copy.
- `delete --acknowledge` removes project piers/checkpoints/network, retaining
  a tombstone/receipts. Use a new project name afterward.
- `artifacts` lists shared references. `artifact-prune --project NAME --artifact
  SHA256 --acknowledge` removes only selected unreferenced content with no active
  project operations/uploads. A deleted project's tombstone can hold this receipt.

No TTL, expiry daemon or global Docker pruning runs.

`up --project NAME` restarts the saved working fleet and preserves its resolved
settings. Include `--manifest FILE` when intentionally reapplying the repository's
configuration after a checkpoint restore or an earlier operation override.

Export a collection blob for another repository or runner with
`omabit project artifact-export --runner NAME --artifact SHA256 --output FILE`.
The file must not already exist, and its content hash is checked before success.
Use a repository-relative artifact `source` plus its hash/size in the portable
manifest. Registration does not infer the format of an arbitrary imported pill.

Linux limits Unix-socket address strings to107 bytes. A deep runner storage path
can exceed that while Vere's shorter container path works. Native-control clients
should change directory to the member's pier and connect to `.urb/conn.sock`.
For SSH stream forwarding, create an owner-private short-path symlink on the
runner or run the relay with that working directory; Omabit does not publish the
control socket on TCP.
