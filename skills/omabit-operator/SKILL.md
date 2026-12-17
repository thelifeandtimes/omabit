---
name: omabit-operator
description: Manage Urbit runners, ship operations and stopped-pier imports through Omabit's collector CLI. Use for remote runner installation and recovery, host compatibility, fleet status, explicit start/stop, container RAM/CPU limits, import diagnostics, operation recovery, app development and publishing policy, fake-project lifecycle and private-chain review, reservations and local runtime input inspection.
---

# Operate Omabit

Use `urbit-collector` from the intended Omabit installation or development profile.
The collector selects runners; the runner owns piers and runtime operations.
A local desktop profile does not isolate the remote runner or its ships. Honor the
user's excluded ships, hosts and directories without probing them.

When Agent Help supplies an absolute skill path, use that bundle's guides,
tools, profile environment and configuration together. Check the release,
source commit and SKILLS.json digest before using any other copy or MCP
guidance. A profile with local setup disabled uses its own collector
`runners` registry. A host-wide `setup-status` can describe a different install.

For repository infrastructure as code, `omabit.manifest`, configurable fake
fleets, parallel starts, checkpoints, brass pills or project dashboards, read
[manifest projects](references/manifest-projects.md). Use its matching `omabit
project` CLI/MCP contract; legacy project commands have different IDs and limits.

For container RAM/CPU changes and OOM recovery, read
[operations](references/operations.md#container-ram-and-cpu-limits-040). Resource
changes require a stopped ship and a capable runner; retain its pier.

For remote runner installation, failed setup or distro prerequisites, read
[remote runners](references/remote-runners.md) first. It records tested platforms
and the host-specific checks an agent can help with.

For a ship's registered local, tailnet or public URLs, read
[fleet URLs](references/fleet-urls.md). It distinguishes URL configuration from
exposing a service, granting application access and obtaining credentials.
For Tailnet proxying, public tunnels, custom domains or taking a URL offline, read
[remote access](references/remote-access.md). Prepare a ship-bound access plan and
verify the intended network audience; URL registration alone does not expose or
unpublish a ship.

For app source deployment, desk creation, commits or publication, read
[app development](references/app-development.md). Agent desk creation, commit and publication
default to blocked, including on development fakes. Follow the effective gates
configured in **Setup → App development and publishing** and the application's
release configuration. Use only capabilities exposed by the selected tools.
Read `app-policy --instance ID --desk DESK` on a pinned, capable runner. Permission
authoring stays in Setup; agents must not enable their own gates or bypass them
through another transport. On runners advertising `desk-create-v1`, the matching
`omabit` CLI supports read-only creation planning, gated submission and durable
receipt/reconciliation; follow the app-development reference's exact sequence.
Read ship and desk `desk-settings` on `desk-workflow-settings-v1` runners to follow
their configured source path, release checks and instructions. Descriptive purpose
and workflow settings never grant agent permissions.
For Git-backed development through `%urgit`, also read
[the native Urgit workflow](references/urgit.md). It records the tested source
revision, Git-to-Clay failure checks and the distinction between Clay-to-Git
publication and Treaty releases. Omabit adds no separate Urgit adapter.
Use `desk-source-status` on capable runners to inspect saved Unix source versus
Clay; consult the reference for drift, stale evidence and baseline limitations.
Use the reference's `desk-plan-stage`, `desk-stage`, status and explicit discard
sequence for private cached transfers. A transfer receipt never authorizes or proves
a commit/publication, and unresolved effects retain their source.
For `desk-commit-v1`, follow the reference's review, saved-plan, gated commit and
read-only reconciliation sequence. Source acceptance does not prove app readiness.
For `desk-receiver-v1`, use the reference's saved receiver-install plan and
read-only pending-source status. Installation needs creation and commit permission;
it keeps the received desk private and establishes a continuing subscription.

Start with the shortest relevant read path:

1. Resolve the selected tool generation and collector registry. In a source
   checkout, `scripts/omabit-dev.py exec --profile NAME urbit-collector ...` runs
   that profile's tool without selecting it as the active desktop. Otherwise use
   the configured tool path and registry; do not silently substitute another
   binary from `PATH` or enroll a new runner to repair a missing selection.
2. For offline project planning, follow [project review](references/projects.md)
   without selecting or enrolling a runner. For fleet operations, run
   `urbit-collector --config-dir REGISTRY runners`. This reads saved connections
   without contacting runners. Select the requested name and its `runner_id`.
3. Use `--config-dir REGISTRY --runner NAME --expected-runner-id ID` before every
   selected-runner command. Read `hello` for capabilities/role and `snapshot` for
   the current instances and operations. Use `--format text` before the command
   for a readable view; JSON is the default.
4. Use `urbit-collector help` for offline task topics (`--format text help` for
   readable output), then `help TOPIC` and the relevant command's `--help`. Older
   builds without topic help still expose `--help` and `COMMAND --help`. Required
   effects/flags vary by command; this guide does not establish runtime support.

An instance ID is a management name, not necessarily its Urbit `~ship` identity.
Several independent fake instances can share an identity. Bind work to the runner
ID, instance ID, current configuration revision and the intended filesystem object.
Current managed fakes have container-local Ames: a common project directory does
not connect them. Do not infer networking support from a path or shared identity;
use the project capability and the project/member IDs to select a shared Docker
namespace. In the monitor, expand **Projects** under the runner. Manifest members
open their own project observations. Use the project ID, generation and member ID
to distinguish them from ordinary and legacy ships with the same name. Legacy
members support start/stop, logs, code and resource observations.

- For legacy fake-galaxy planning, reservations, lifecycle actions or saved project status, read
  [project review](references/projects.md).
- For private local chain/genesis/contracts review, reservations or sealed input inspection, read
  [private-chain review](references/private-chains.md). Its offline plan does not
  authorize registration or runtime actions.
- For observation, start/stop, revision conflicts and receipts, read
  [operations](references/operations.md).
- For a stopped pier, layout, import diagnostics or retained-source recovery, read
  [imports](references/imports.md).

Use the authorization already present in the task. Before an effect outside that
scope, explain the exact proposed change and resolve the missing authorization.
Do not ask again for an already authorized action merely because the CLI requires
an acknowledgement flag. A failed or timed-out client is not evidence that the
runner rejected a mutation; reconcile its request/operation receipt first.

Keep secrets out of arguments, logs and normal status reports. `ship-login NAME
--code-stdin` accepts the login code through standard input. `login-code` explicitly
reveals a secret and is unnecessary for ordinary fleet observation. Do not turn a
normal diagnostic into credential collection.

Use the collector for normal management. `urbit-runner doctor` is local metadata
inspection; `host-check --live` explicitly probes the installed owner's engine.
Installation, package verification/repair and `qualify-*` commands have different
effects: qualification creates disposable runtime resources and is not a read-only
health check. Run those only within the task's authorized host and test boundary.

Application connections use separate ordinary Eyre sessions. Omabit assists auth;
plugins send their own traffic directly to Eyre and can also sign in independently.
An Eyre cookie is broad ship access, not a desk permission boundary. Inspect the
specific application command's help and the approved plugin/profile before granting
access; do not copy a parent cookie into several plugins.
