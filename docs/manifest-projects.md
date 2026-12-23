# Repository-defined fake projects

Omabit's version-1 `omabit.manifest` is JSON configuration that belongs in a
project's Git repository. `omabit project init --project NAME` creates an editable
starter; `plan` resolves it without launching anything; `up --runner NAME`
stages its artifacts and starts the selected fleet. CLI, shared service and MCP
expose the same project coordinator. The Projects pane observes that state and
can edit advisory resource budgets.

The full [operator reference](../skills/omabit-operator/references/manifest-projects.md)
contains commands, defaults, settings precedence and recovery procedures.

## Configuration and runtime policy

Operation overrides take precedence over ship settings, project defaults and
Omabit defaults. Configuration includes loom, native control, per-container RAM
and CPU, snapshot interval, runtime profile/image/binary and pill selection.
An explicitly selected image resolves to an immutable image ID for a working
fleet. Personal binaries are copied into a content-addressed collection and
mounted read-only. Runtime combinations are the developer's choice; a known
profile is a convenience, not a mandatory qualification whitelist.

`up --project NAME` resumes the saved working fleet, including checkpoint and
previous operation overrides. `up --manifest FILE` explicitly reapplies repository
configuration. A configuration change requires stopped members. An exported
manifest contains versioned configuration and artifact hashes; keep the original
repository artifact paths or HTTPS URLs alongside those pins for portability.
Reading a manifest never executes repository scripts.

The starter convention has galaxies ~zod/~nec, stars ~binzod/~binnec, planets
~donryg-ribwyt/~ribser-poltyc and one moon under each planet. All identifiers,
sponsors and settings are editable. Sponsor entries document the desired
hierarchy; they do not create an Azimuth chain. Fake ship networking does not
require a realistic sponsor chain. Urbit's
[environment setup guide](https://docs.urbit.org/build-on-urbit/environment)
also describes fast restarts from stopped pier copies.

## Resources and execution

Project RAM, CPU and disk thresholds produce alerts only. They do not reserve
host resources, throttle a parent cgroup, kill ships or delete data. Per-ship
container memory/CPU limits still apply. An agent should consider the sum of
configured ceilings, actual observations, host availability and maintenance
headroom before choosing concurrency. The default is two parallel starts;
`workflow.parallel` and an operation's `--parallel` override it.

Usage reports include running members and their network helper. Disk accounting
covers project working copies, checkpoints, staging and referenced pill/runtime
blobs; engine image layers are reported as outside that scope. Allocated bytes
avoid treating LMDB address-space reservations as occupied storage. Shared
reflink extents can be counted more than once. Missing readings remain unknown.

Each project has one working fleet on one Docker bridge/shared network namespace.
Multiple saved checkpoints are allowed. Restoring selects a new working copy,
retaining the old copy until explicit disposal. It does not run two branches of
a checkpoint at once. HTTP is published on runner loopback; native `conn.sock`
remains inside each member's pier. Remote access uses the owner's SSH transport.

## Desk development on members

A runner advertising `project-workspace-desks-v1` accepts manifest members in the
same policy, preflight and desk operations as other managed ships. A member's
instance ID is `ws-<first 12 characters of project ID>-<member ID>`, because two
projects may both define a member called `zod`. Read the exact value from
`urbit-collector app-policy`, where the label is `PROJECT / MEMBER`.

Listing a member grants nothing. Its permissions inherit the runner's settings,
which default to Block, until the user changes them in Setup. A grant binds the
full project ID, fleet generation and member. Stop/start keeps it; disposing or
restoring a checkpoint selects a new generation and starts without it.

Live desk work requires a running member and an idle project. It checks the saved
project revision, exact container, launch time, mounts, network, HTTP ports and
answering ship. Project operations and desk effects on one project do not overlap.
The runtime image needs `/usr/bin/curl` and `/bin/sh`, as the pill builder does.

Gall desk operations are supported. Managed Grubbery source and restart recovery
is not: it depends on evidence from a release-pinned runtime, while manifest
runtimes are the developer's choice. Preflight reports `missing-workflow-adapter`
for a selected manifest member, and the runner refuses before any effect.

## Checkpoints, pills and cleanup

A checkpoint requires the whole fleet stopped. It records source hashes,
resolved settings, selected runtime artifacts, pill provenance and arbitrary
user metadata (for example repository revision, suite version or a descriptive
label). Copy policy is `auto`, ordinary `copy`, or required `reflink`. This is a
copy-and-restore primitive; agents choose when and why to checkpoint.

`pill build` defaults to a brass generator, recording the producing fake,
runtime, source checkpoint, recipe and desk revisions/hashes checked before and after compilation. The
producing ship's resolved settings include personal runtime binary bindings. Custom recipes and
imported pills are allowed. A custom recipe is marked `custom` rather than
claiming a verified brass format. Omabit's recommended release pill remains a
pinned bootstrap option; it is not relabeled as a newly built brass pill.

Cleanup is explicit: dispose working generations, delete a selected checkpoint,
delete a complete project, discard a failed operation's staging, or prune exact
unreferenced content hashes. Whole-project deletion requires acknowledgement.
Project deletion retains its audit tombstone; use a new project name for a new
identity. No expiry timer or automatic storage pruning is installed.

## Interrupted operations

Every mutation has an actor-bound request ID, expected revision and durable
receipt. Save the ID before dispatch. Lost client replies and expired waits do
not mean an effect failed, and never cause automatic replay. Query the original
receipt. A runner restart marks an in-flight operation interrupted and preserves
its resources.

After stopping all writers, `reconcile --acknowledge` checks exact owned
containers, mount inventory, prepared publications, snapshot structure and locks.
It may adopt a verified copy already published before an interrupted reply, or
retain an unpublished copy for inspection. It does not rerun the old copy or
claim to repair Urbit state. Only a confirmed stale container PID-1 lock can be
retired. Deletion also checks for native Vere locks on saved project copies.
Uncertain or partial first boots remain blocked until explicitly reconciled,
restored or disposed. Sibling projects remain independent.

## Dashboard and agent context

In the fleet sidebar, expand **Projects** under a runner, then expand the project
name. Select a member to see its status, settings, usage and connection details.
The larger **Projects** button opens the dashboard directly. Selecting an
ordinary ship or legacy network member from there opens that ship's overview.
Manifest members and legacy reservations are separate even when they share a
ship name. A saved list supplies membership. Only a fresh observation supplies
manifest status dots. The desktop reads expanded projects and the visible
dashboard about every 30 seconds while the monitor is open.

The Projects pane shows member state and runtime settings, usage against
thresholds, network bindings, checkpoints, pills and the last operation. Its only
project mutation is a budget edit. The two Agent Help entries bind the selected
runner/project identity and a bounded observation snapshot:

- **Agent Help** in the header and **Explain this project's deployment** use the
  same verified bundle and selection. They ask the agent to refresh state and explain allocation, actual usage,
  networking, checkpoint choices and storage in plain language.
- **Work on project** also loads the developer guidance, reviews configured
  repositories and available open issues, then proposes next steps.

Repository metadata and old observations provide context, not authority. Neither
entry authorizes deleting data or silently acting on stale project selections.

Linux limits Unix-socket address strings to107 bytes. A deep runner storage path
can exceed that while Vere's shorter container path works. Native-control clients
should change directory to the member's pier and connect to `.urb/conn.sock`.
For SSH stream forwarding, create an owner-private short-path symlink on the
runner or run the relay with that working directory; Omabit does not publish the
control socket on TCP.
