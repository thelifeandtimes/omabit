# 0.6.1-rc.2 — failed maintenance recovery

Experimental local candidate; stable/latest remains0.6.0. Built on the Ames
proposal af08324, retaining builtin networking as the default and slirp4netns as
an explicitly limited standalone-runner opt-in. No service/plugin/pier deployment
is part of this work.

Michael (~dinnyt-divsud) reported an OOM137 when a loom34 ship with an11.93GiB
checkpoint ran pack under the4GiB/no-swap default. Cleanup released the runner-wide
maintenance gate, but no supported operation could acknowledge the remaining
quarantine. The report supplied by the owner is dated2026-12-04; its production
observations are reporter evidence, not a reproduction against that live ship.

The candidate implements the selected typed review/acknowledgement approach in
[the design and cross-operation audit](../../maintenance-recovery-design.md).
[The operator guide](../../maintenance-recovery.md) covers its exact CLI bindings,
retry behavior, preservation guarantees and unsupported states.

- Check effective container RAM, checkpoint size, available host RAM and both
  filesystems before pack/meld intent and again before dispatch. Scheduled work
  checks before stopping a running ship. An admission refusal does not quarantine
  a safely stopped pier or prevent resource edits.
- Review and explicitly acknowledge failed pack/meld after Stop. Verify exact
  daemon absence, pier/mount identity, bounded metadata and live Vere lock status.
  Retain the stale lock and immutable review receipt. Atomically release only this
  quarantine, leaving the same pier stopped and the original operation failed.
- Permit explicit1–64GiB RAM ceilings with a v2 capability and schema68 fence;
  keep default4GiB/two CPU/no swap. Warn about independent loom/RAM settings.
- Give the panel an actionable owner recovery explanation while guarded controls
  remain disabled. No generic force-clear, utility replay or automatic Start.

## Experiment scope

Use Linux/amd64 owner-user installations in a disposable environment. The
candidate binary bundle contains matching runner/collector/UI sources and built-in
help; the root checkout's stable bootstrap pins are intentionally not a release
publication. Do not install it over the protected production or retained DEV
review installations for this experiment.

A useful operator rehearsal is a fresh small fake pier, a deliberately failed
maintenance utility in an isolated engine, normal Stop, read-only review, explicit
acknowledgement, resource configure and Start. Test stale reviews and identical
request retries. Keep a backup and original operation evidence. For large piers,
measure actual Vere memory/disk peaks separately; this candidate's admission floor
is not a guarantee of sufficient memory.

Deterministic tests exercise the12,805,505,024-byte sparse checkpoint, OOM137
terminal state, host/container mismatch, both filesystems, changed metadata,
held/replaced/linked locks, overlapping containers, daemon failures, journal/commit
failure and replay. A20-run race-enabled fault repetition supplements ordinary
regressions. Real Qt controls run offscreen in private HOME/XDG roots.

These checks do not constitute native stable release qualification, real large-pier
benchmarking, power-cut durability or production data-integrity verification. The
normal reviewed-release, frozen artifact and installed upgrade gates still apply.


## Built local artifact

[The artifact receipt](artifacts.json) pins the clean170504c source, every asset
hash and schema68. [Validation evidence](../../diagnostics/2026-12-03-maintenance-recovery-tests.json)
records full source tests, targeted/repeated race tests, real Qt controls, packaging
checks and limits. The local bundle is under
`build/maintenance-061-review/assets/0.6.1-rc.2/`; its archive includes matching
binaries, UI and both recovery guides. No publication or installation occurred.
