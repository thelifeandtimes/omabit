# Platform experiment isolation

The user set completion of the platform roadmap as the active goal on
2026-10-21, with the following overriding operational constraints.

## Production exclusions

- Do not operate on the Omabit-managed `~lismyl-lismyl`: no stop, restart,
  migration, runtime replacement, import, copied pier or experimental enrollment.
- Do not inspect or operate on any user's ship running in tmux, or any ship/data
  under `~/temp-ur`, on any host. Do not attach to or manage those tmux sessions.
- Preserve all other identities in [protected ships](protected-ships.md).
- Do not change current installed plugins, their sessions/preferences, the active
  Omabit bootstrap/profile, runner services, Docker daemon or existing containers.
- Prior historical reset/deployment permissions do not authorize any of these
  actions for this goal. Test with freshly created disposable identities only.

## Native manual-review exception — 2026-10-28

The user explicitly replaced VM-only manual testing with separately namespaced
plugins on sourcebox's main desktop and a DEV runner/engine rooted at
`/srv/dev/urbit`. This supersedes the separate-desktop requirement below for this
manual review, including reuse of host dependencies and the real desktop/keyring
APIs with distinct DEV profiles. All production exclusions still apply. See M463
and [the native review guide](native-dev-review.md). Count native DEV storage in
the existing 40 GiB experiment budget. Do not turn human-review state into an
automated test fixture or reset it without authorization.

## Live0.4.0 review exception —2026-11-12

M575 records the user's explicit request for a real, persistent DEV runner and
menubar widget, plus permission to retire the old local trial040 plugin. The fresh
root `/srv/dev/urbit-040`, user units `omabit-dev-040-{docker,runner}.service`,
plugin `thelifeandtimes.omabit.review040` and `review-040` collector profile are
separate from production and the earlier `/srv/dev/urbit` installation. Both DEV
roots, installed review artifacts and archived TRIAL profiles count toward40GiB.
Only the fresh review fake was operated on. No remote runner or key revocation was
part of local TRIAL retirement. Preserve this new manual-review state thereafter.

## Issues16–21 temporary budget exception —2026-11-17

The user authorized a temporary48GiB aggregate cap for the issues16–21 goal.
Keep one runtime experiment active, declare scratch before admission, and preserve
production and existing ships. This replaces only the40GiB ceiling for this goal;
the normal cap and all retention/isolation requirements remain in force. Retire
only classified redundant outputs from this goal with manifests when finished.

## Issue22 temporary budget exception —2026-11-21

The user explicitly approved “Allow 48 GiB for issue #22”. This extends the temporary
48GiB aggregate cap to the runtime-profile review and upgrade qualification.
Keep one disposable runtime experiment active at a time and declare scratch
before admission. Preserve every existing ship and manual DEV installation.
Classify and manifest redundant generated build outputs before reclaiming space;
retain source, compact evidence and required immutable qualification inputs.
All production exclusions and other isolation/retention requirements remain.

## Manifest-project RC budget exception — 2026-12-08

The user authorized all four manifest-project stages and a complete experimental
release candidate without intermediate review, with an aggregate **80 GiB** disk
cap if needed. The focused offline VM declares at most16 GiB of additional scratch,
runs a6 GiB guest in a10 GiB/no-swap/three-CPU scope, and uses fresh
disposable fakes only. Its disks live under the repository's Btrfs
`build/manifest-labs/`, counted by the aggregate budget; `/tmp` is RAM-backed
on this host and must not hold the growing VM disk.
Keep one runtime lab active at a time. This changes no installed service, existing
ship, manual DEV root, protected identity or ordinary40 GiB default. Retain compact
evidence and classify generated disks before reclaiming them.

## Experimental desktop contract

Use separate experimental plugin IDs and visible labels; also isolate every state,
configuration, cache, credential keyring attribute, IPC name, hook and launcher.
Changing only `manifest.json` is insufficient. Keep the normal installed plugin
sources and defaults unchanged. Do not reuse production sessions or enrollment.

Theme can apply Hyprland, theme and font configuration, so its initial experimental
desktop must run with private HOME/XDG roots and a private compositor or inert
desktop adapter. Do not give experiments the production desktop's D-Bus/Hyprland
control sockets or allow their hooks to target the existing plugin. Receiver and
transport tests can run headlessly before any separate UI installation.

Omabit profiles isolate desktop state, but not host runner services or piers.
They cannot by themselves establish this boundary. Collection profiles should
eventually automate the complete supported isolation contract.

## Fresh authentication lab

The initial real-runtime experiment uses Bubblewrap with new user, network,
mount, PID, IPC and UTS namespaces. Mount only read-only OS runtime files, copied
test artifacts, and a newly created private lab directory. Do not mount `/home`,
host `/run`, Docker sockets, SSH agents, keyrings or desktop sockets. Loopback is
private to the namespace; no host port is published and no external route exists.

Copy the standalone Vere executable into the lab and record its hash/version;
this does not update the installed runtime or certify it as Omabit's pinned image.
Download the repository-pinned bootstrap pill and verify its byte count and hash.
Boot a fresh fake `~zod` with no native control socket, no dock, and local-only
network behavior. Apply a deadline and low scheduling priority inside a uniquely
named transient user scope capped at 4 GiB memory, no swap and one CPU core.
This scope contains only the fresh lab; it does not restart or alter an existing
service. LMDB reserves a large virtual mapping, so a small address-space limit
is not a substitute for the actual-memory cgroup limit. Run only tests that verify the namespace guard before connecting.

Retain compact results and bounded logs as evidence. Keep a full pier only when
selected under the retention rule below. Gracefully stop only the child
process created by this invocation; a forced termination, if necessary, is confined
to the fresh process namespace and recorded as a failed clean-shutdown gate. No
global kill commands, Docker cleanup or searches for existing piers are allowed.

Later Docker networking, import, installer and upgrade qualification require a
separate disposable VM/engine boundary. This native authentication lab is not
evidence for those gates. Record the exact evidence and limits at each checkpoint.

## Experiment retention — supersedes indefinite full-copy retention (2026-10-26)

The user paused work because generated evidence consumed excessive disk. M447
and the [development review](development-review-2026-10-26.md) record cleanup.
Do not follow an old bundle's launch instructions when it contains a pruning
tombstone, or assume a historical retained-disk note means that disk still exists.

Limit retained data in `omabit-qualification-evidence` and
`omabit-private-docker-labs` to40 GiB including shared caches. Keep at most three
selected reference/current-failure VM disks by default, with required shared bases
and inputs. Keep one runtime experiment active at a time and declare its additional
scratch budget before launch. Measure storage before/after, reuse immutable
inputs/caches, and retain compact results/source identity instead of duplicating
whole stages. Remove only classified superseded generated data with a removal
manifest; preserve source, original migration fixtures and all production exclusions.
If the next run cannot fit, prune or reduce its scope before proceeding. This is
an operating rule; automated launcher enforcement remains to be implemented.

The app-development native launcher now enforces this admission before input
copies, pier transfers or process creation (M549). Its count includes both
evidence roots, physical `/tmp/omabit-*` paths and native DEV. The eighteen known
unreadable rootless overlay work directories carry an explicit1GiB estimated
reserve; new or different measurement failures refuse. It declares2GiB additional
scratch for a fresh run, monitors allocation, and records host-side interruptions.
This supersedes the preceding lack of automated enforcement for that launcher
only. The three-peer receiver capsule uses6GiB memory, requires8GiB available at
admission, and retains the one-CPU/no-swap/private-namespace boundaries. Single
peer capsules retain4GiB. Never use these limits as authorization for installed
services or another simultaneous runtime experiment.

M448 corrects a cleanup dependency error: always resolve symlinks and qcow backing
chains, inventory their actual targets, and verify all retained dependencies after
pruning. Preserving a `/tmp` alias is insufficient when its target is in an evidence
root. The three pre-review overlays currently lack their shared raw base.
