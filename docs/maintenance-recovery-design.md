# Failed operation recovery and resource admission

2026-12-03; implementation plan for the next experimental 0.6.1 candidate.
The supplied Michael (~dinnyt-divsud) report is dated 2026-12-04. Its observations
are reporter evidence; tests here use synthetic piers and fresh disposable labs.

## Findings and alternatives

A failed dispatched pack/meld remains quarantined even after Stop removes its
container. This is intentional conservative cleanup, but no supported completion
of operator review exists. Host RAM admission does not compare the no-swap
container ceiling with the snapshot. Registered external storage roots already
wrap admission with a second filesystem check, but maintenance must explicitly
check the actual pier parent as Start does, including the default storage root.

1. Automatically clear quarantine on Stop: rejected. Container removal proves
   resource cleanup, not durable pier integrity or successful utility completion.
2. Generic force-clear or editable SQLite: rejected. It conflates failed utilities,
   partial bootstrap, destructive pruning, handoff, and unknown dispatch outcomes.
3. Typed review and explicit resolution: selected. Separate retained intent,
   observed resource state, possible data effects, and operator disposition.
   Use operation-specific eligibility with a common evidence-bound journal pattern.

The initial recovery surface is an owner-local offline helper, analogous to boot
identity repair. It holds the existing manager lock; the manager is stopped while
the dedicated engine stays available. Review makes no pier or instance changes.
Apply is pinned to runner, instance, configuration revision, original operation,
review digest and caller request ID. It records intent before any lock retirement,
rechecks evidence, and commits the audit receipt and quarantine release together.
Retries reuse the original request and journal. A changed review must be repeated,
not accepted through a force flag. Existing operation bodies remain immutable.

A recovery receipt means the operator accepted resuming this retained pier; it
never means pack/meld succeeded or that snapshot contents have been certified.
The review explicitly says integrity is unverified and requires operator consent.
Metadata equality is a change detector, not proof that failed maintenance wrote
nothing. Restoring a verified backup remains a separate option when integrity is
in doubt. No automatic restart, utility replay, re-import or pier deletion occurs.

## Initial supported resolution

Only initialized standalone piers with completed identity provenance, an unfinished
pack/meld report, and one matching dispatched utility with saved terminal state
and confirmed removal are eligible. Other containers must also be resolved.
Verify exact container ID/name absence with positive daemon 404s; daemon errors
are not absence. Read a bracketed all-container mount inventory to reject another
container referencing the pier. Check directory identity, safe state files and a
bounded metadata manifest. Preserve the original failed operation and Stop receipt.

A stale .vere.lock is retired by a same-directory, no-overwrite rename, only when
its bytes and object identity match the review and a nonblocking kernel byte-range
lock excludes a live Vere holder. Do not interpret container PID1 as host PID1 or
signal it. Other/unsafe lock names refuse. Keep the retired lock and durable journal
across interruption. Operator consent includes exclusive use outside this engine;
no finite engine inventory can exclude an administrator starting another engine.

## Admission and limits

Before any pack/meld intent, and again at dispatch, inspect the selected checkpoint
without reading its contents. Require container RAM >= checkpoint bytes + max(1GiB,
25% checkpoint bytes). This is a conservative admission floor, not a peak-RSS
prediction. Require sufficient available physical host RAM for that floor plus
1GiB, retaining the existing minimum5GiB. Require free space on work and pier
filesystems, retaining minimum8GiB and accounting for a checkpoint-sized rewrite.
Missing, linked or unsafe checkpoints fail before maintenance uncertainty.

Keep historical4GiB/2CPU defaults and zero swap. Expand explicit RAM ceilings to
64GiB with capability negotiation and an older-writer schema fence. Never infer
RAM demand solely from reserved loom address space. Show the independent RAM/loom
warning in configure/import guidance and the desktop; no implicit resource edits.

## Audit matrix and regression strategy

Review each state machine for: intent-before-effect, exact resource identity,
positive absence evidence, saved terminal outcome before cleanup, immutable history,
phase-specific recovery, replay binding, observation without mutations, and an
operator-visible next action. Inspect bootstrap/import, start/stop, pack/meld/roll,
prune/delete, move/handoff, project additions/anchor replacement, and desk jobs.
Existing project and desk review/reconcile journals are patterns to reuse, not
candidates for a universal quarantine reset. Keep unknown/destructive phases fenced.

Tests cover OOM137, nonzero exit, timeout, missing outcome, changed ID/name/pier,
live or restarted resources, unsafe lock/link/owner, stale review, insufficient RAM
and both filesystems. Cut every recovery persistence/effect/commit boundary and
retry; assert original receipts, same pier, sibling admission, configuration and
normal Start afterward. Migrate prior stable state without rewriting its bodies;
verify old-writer refusal. UI tests cover warnings and actionable recovery guidance.

Use sparse checkpoint fixtures for 12GiB/loom34 admission, not 12GiB host allocations.
Fault injection is more deterministic than repeatedly provoking host OOM. A bounded
private engine test can validate actual cgroup failure and recovery when it fits
40GiB. No benchmark will be presented as a universal maintenance RAM estimate.
Build matching experimental artifacts and document support/limits; installation
into production or preserved human-review DEV is not part of this task.

## Reviewed operation families

This is a source/state-machine audit, not a claim that every historical failure
has been reproduced against a real ship. The common rule is: classify authority,
resources and possible data effects separately; append a bound resolution receipt;
never rewrite the failed operation as successful.

| Family and source | Existing containment and continuation | Result of this review |
| --- | --- | --- |
| First boot / import (`boot_admission.go`, `import_recovery_linux.go`, `identity_repair.go`) | Bootstrap fence precedes dispatch; import recovery validates retained source/destination identity; keyed name repair has a separate local journal | Reuse the offline lock/journal pattern. Maintenance recovery rejects unresolved provisioning; it cannot turn partial boot into initialized state. |
| Start / Stop (`managed_linux.go`, `docker_linux.go`, `startup_linux.go`) | Launch contracts bind exact containers; Stop saves terminal observation before removal; startup recovery requires its own evidence | Preserve these contracts. Stop remains resource cleanup, not proof of data integrity. Removed utility releases the sibling work gate. |
| Pack / meld (`managed_linux.go`, `workflow_linux.go`) | Intent and dispatch markers already survive lost acknowledgements; completed utility clears quarantine, dispatched failure has no supported acknowledgement | Add explicit review/acknowledgement with positive absence and exclusive pier evidence, retained stale lock, atomic receipt/fence release and idempotent retry. |
| Scheduled pack / meld (`routine_linux.go`, `store.finish`) | One operation spans stop/maintain/resume and never resumes after a failed step | Apply resource admission before Stop and at utility dispatch; accept the original failed routine receipt for the same typed recovery. Preserve its failed status; no automatic resume. |
| Admission failures (`store.finish`) | Generic failure previously set public recovery even when nothing was dispatched | Add a narrow typed maintenance-admission refusal. With unchanged safe observation and no private/prior uncertainty, retain stopped/running observability and failed receipt without inventing data quarantine. |
| Roll (`managed_linux.go`, `roll_managed_linux_test.go`) | Requires exact one-epoch growth; unexpected zero exit/no growth remains uncertain; `roll_requires_run` is separate | Keep fenced. A future resolution must inspect and bind before/after epoch lineage, not use pack/meld acknowledgement. |
| Prune / delete (`prefix_prune_linux.go`, `pierstore/removal_linux.go`) | Durable manifests and progress precede unlink; missing entries may mean authorized prior deletion | Preserve deletion-specific continuation. Recovery metadata comparison requires full equality, deliberately not the deletion manifest's subset semantics. |
| Move / handoff (`storage_linux.go`, `handoff_linux.go`, `managed/handoff.go`) | Path/mount identity and move intent precede rename; source/destination authority fenced during transfer | No generic reset. Add destination capability acknowledgement for RAM above16 GiB before source fencing. Pending transfers remain outside maintenance recovery. |
| Project members / anchor (`project_*recovery*.go`, `projectnetwork`) | Separate immutable review, stop observation, retirement, replacement and readiness generations | Keep typed generation-bound recovery. Their mount-only inventory pattern is reused for standalone maintenance, without adopting project authority. |
| Desk / app effects (`desk_*`, app runtime recovery) | Operation heads, baseline/digest binding, explicit re-observation and receipts distinguish replay from new effects | Preserve current journals and gates; no universal retry. Maintenance helper cannot mutate desk/app records. |

## Candidate and testing boundaries

Schema68 is an older-writer fence for the recovery journal and enlarged resource
contract. Upgrade adds no pier operations and does not rewrite historical rows.
Default RAM/CPU/swap, runtime pins, HTTP/Ames network settings and the opt-in Ames
work on the parent branch retain their meanings. The candidate is standalone
owner-managed Linux/amd64; rollout beyond this experiment requires coordinated
artifacts and the normal native installation/upgrade gates.

The deterministic pressure tests use a sparse checkpoint of exactly
12,805,505,024 bytes, abundant host RAM and varying cgroup ceilings. They cover
refusal before intent, a checkpoint growing between the two admission boundaries,
low host RAM and either filesystem filling. OOM137 is injected at the daemon
terminal-state boundary; actual Linux fcntl/OFD locking and lock retirement run on
temporary files. SQLite triggers inject journal and final-commit failures. These
check safety and continuation more directly than repeatedly allocating12 GiB to
rediscover the reporter's cgroup OOM. No full-size Vere peak-RSS benchmark or claim
of real-pier integrity is made. Future runtime qualification should separately
measure stock/patched Vere peak RSS and disk growth on disposable large piers.

## Bounded activity-aware waits (0.6.1-rc.3)

The owner subsequently reported a meld taking nearly13 minutes. The old fixed
10-minute wait canceled the Docker CLI, not Vere, then recorded failed maintenance
while the writer could remain alive. Scheduled workflows also had a separate
30-minute ceiling. A larger fixed limit helps that example but still cannot
separate slow work from silence. Historical-duration prediction is not selected:
there is no qualified comparable history across runtime versions, checkpoint sizes
and host contention, and a prior timeout is a censored duration, not a completion.

Selected: initial30 minutes, CPU/I/O activity observations at30-second intervals,
continuous inactivity window15 minutes after the initial allowance, absolute
maximum2 hours. The timer begins once, after acknowledged utility start, and
cannot renew on a counter reset or observation failure. The original exact
container, ownership/containment and StartedAt generation are rechecked. No guest
commands, log-content interpretation or automatic utility restart are involved.
The enclosing scheduled operation has45 additional minutes for bounded lifecycle
work; its admission deadline still determines when dispatch is permitted.

CPU increments accumulate against a100ms CPU threshold; positive read/write byte
increments also count as activity. Both CPU and I/O availability are required to
infer inactivity. Invalid, stale, repeated or incomplete stats and gaps larger
than two sampling intervals reset the continuous-evidence window. Unsupported
cgroup counters therefore permit waiting to the hard limit rather than fabricating
an idle diagnosis. OOM/nonzero exit, lost transport, generation changes and
persistence failures retain the original quarantine. Slice expiry alone is not an
operation failure and never creates or starts another container. Completion still
uses verified zero exit, no OOM, removal and existing final pier checks.

The optional version1 `maintenance.wait` observation is retained with the existing
runtime report and projected into snapshots during an active operation. It has no
continuation authority and does not alter recovery eligibility, journal format or
schema68. Older schema68 readers may omit/lose this optional telemetry; they still
preserve the existing maintenance fence. Earlier stable readers continue refusing
schema68. Updated matching artifacts are necessary for this wait behavior and UI.
No migration rewrites old operation bodies or replays an interrupted utility.

Tests advance the tracker through13-minute,45-minute and2-hour timelines without
waiting hours. Fake-engine tests expire several actual context deadlines against
one utility, and inject stalls, cancellation, transport loss, restart, OOM and
persistence failures. These establish control flow and retained state, not actual
Vere performance; no benchmark claim is made. Full affected-package and race
regressions plus offscreen Qt exercise live snapshot projection and stale display.
