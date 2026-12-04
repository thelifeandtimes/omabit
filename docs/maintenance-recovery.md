# Recovering interrupted offline maintenance

This experimental 0.6.1-rc.2 candidate adds a supported owner review for failed
`pack`/`meld`, including scheduled routines. It preserves the pier and original
failure receipts. It does not certify checkpoint integrity, claim maintenance
succeeded, restart a ship, retry the utility, or restore a backup.

## What changed

A container ceiling is independent of loom's virtual address space. The default
remains **4 GiB RAM, two CPU cores, no swap**. Explicit RAM ceilings now support
1–64 GiB; CPU remains 1–16. New clients require `container-resources-v2` before
sending more than 16 GiB or moving such a ship to another runner. Historical
unspecified resource values retain their original meaning.

Pack/meld checks the checkpoint before preparing utilities and again immediately
before dispatch. Container RAM must cover the checkpoint plus the greater of
1 GiB and 25% of checkpoint size. Available physical host RAM must cover that floor
plus 1 GiB (minimum 5 GiB); both the work and pier filesystems must have at least
checkpoint size plus 1 GiB free (minimum 8 GiB). Missing or unsafe checkpoints
refuse. Scheduled maintenance performs the first check before stopping a running
ship. A refusal before dispatch remains a failed operation receipt but does not
quarantine a cleanly stopped pier or block its resource configuration.

These are conservative admission floors, not measured upper bounds on Vere memory
or disk demand. The reported 12,805,505,024-byte checkpoint requires at least
15 GiB configured RAM under this policy. More headroom may be necessary. Changing
loom alone never changes RAM, and no automatic enlargement or swap is introduced.

## Owner review and acknowledgement

Use matching candidate runner/collector binaries. The runner must first have
opened/upgraded the managed database to schema68 through the normal management
upgrade procedure. Existing schema67 rows, identities and receipts are preserved.
An older schema67 manager must refuse the new database; do not force a downgrade.
This helper does not upgrade a database itself. Preserve a pre-upgrade database
backup through the normal upgrade workflow. No production installation is implied.

1. Read the failed operation and runtime logs. Record the runner ID, stable
   instance ID, configuration revision, and original failed pack/meld operation
   ID (not the later Stop ID). Consider restoring a separately verified backup
   if the pier's integrity is in doubt. Unchanged sizes/timestamps do not prove
   an interrupted utility made no writes.
2. Run normal **Stop**. It must resolve and remove owned containers. It intentionally
   leaves maintenance quarantine in place. Removing the failed utility releases
   its runner-wide expensive-work gate, so siblings can operate again.
3. On the runner, as its installed pier owner, stop **only the management service**
   (`urbit-runner.service` on a standard owner installation). Leave the dedicated
   Docker service running. Ensure nobody else uses this pier, including outside
   this engine. The helper takes the same exclusive management lock; it refuses
   while management holds it. Do not stop unrelated ships or Docker.
4. Review, replacing every placeholder with the recorded binding:

   ```sh
   urbit-runner recover-maintenance --review \
     --expected-runner-id RUNNER_ID --instance INSTANCE_ID \
     --revision REVISION --failed-operation ORIGINAL_OPERATION_ID
   ```

   Save the JSON review, including its `digest`. It reports the saved utility exit
   and OOM status, pier identity, metadata digest and any stale Vere lock. Review
   performs no filesystem or database mutation. “Integrity: unverified” is expected.
5. After reviewing those observations, explicitly accept continued use of that
   unverified pier and confirm exclusive use outside this engine:

   ```sh
   urbit-runner recover-maintenance \
     --expected-runner-id RUNNER_ID --instance INSTANCE_ID \
     --revision REVISION --failed-operation ORIGINAL_OPERATION_ID \
     --review-digest DIGEST_FROM_REVIEW --request-id UNIQUE_RECOVERY_REQUEST \
     --accept-unverified-pier
   ```

   The helper requires exact daemon 404 responses for each recorded container ID
   and name, rejects overlapping container mounts, checks the same pier and its
   bounded state-file metadata, and checks Vere's actual kernel lock. It never
   treats container PID1 as host PID1 or signals a process. An eligible stale
   `.vere.lock` is retained as `.vere.lock.recovered-<receipt-id>` with a durable
   journal. The acknowledgement and fence release commit atomically. Original
   pack/meld and Stop receipts, terminal container evidence and failed maintenance
   timestamps remain unchanged.
6. If apply is interrupted, **retry the identical apply command before restarting
   management**. Reuse its request ID, revision and digest. A retained renamed lock
   is recognized; the helper does not adopt a new checkpoint or new lock. If it
   reports changed evidence or an incompatible journal, retain the journal and
   files for further review; do not edit SQLite or remove additional locks.
7. After successful acknowledgement, restart management, refresh the ship and its
   new revision, raise RAM as appropriate with normal configure, then explicitly
   **Start**. The helper does not dispatch either of those operations.

## Refusals and remaining limits

The initial resolution applies only to initialized standalone ships with completed
identity/provisioning evidence and an unfinished pack/meld report tied to a unique
removed, dispatched utility with saved terminal state. Completed historical
pruning, routine, and inbound handoff evidence stays historical; unresolved
provisioning, pruning, moves, handoffs, or another active operation still refuse.

A missing utility outcome, unknown create result, inaccessible daemon, changed
pier/checkpoint, another container mounting the pier, held/unsafe/replaced lock,
unsupported lock name, or changed review retains quarantine. Failed roll, partial
pruning/deletion, bootstrap and handoff need their own operation-specific recovery;
this command cannot clear them. No generic force-clear is provided.

The all-container mount inventory checks configured sources; it cannot prove that
another engine or privileged operator will not start a writer after inspection.
The explicit exclusive-use acknowledgement remains necessary. The metadata review
is a change detector, not a cryptographic audit of a 49 GB pier or a Vere replay.

For implementation choices and the cross-operation audit, see
[the design and audit](maintenance-recovery-design.md).

## Long pack and meld operations (0.6.1-rc.3)

The former ten-minute Docker wait could expire while Vere was still working.
Manual and scheduled standalone pack/meld now use the same bounded activity-aware
wait. There is no new operator setting:

- Allow an initial **30 minutes** regardless of activity metrics. A thirteen-minute
  meld can complete normally within this window.
- Sample the exact utility's CPU and disk-I/O counters between **30-second** wait
  intervals. After the initial window, continue unless fresh complete observations
  establish **15 minutes** without measurable activity.
- Missing/incomplete/stale metrics mean **unknown**, not idle. Counter resets,
  changed devices and observation gaps break the inactivity evidence window.
- Stop waiting at **two hours** even if counters keep increasing. CPU activity can
  be a busy loop, so this is not a completion percentage or a guarantee of progress.

The panel's Maintenance page shows the last saved observation, elapsed time, last
activity when known, and the wait limits. Old samples are marked stale; polling the
panel does not refresh the underlying observation. The utility's clean exit still
requires normal final pier checks before the operation succeeds.

Expiration cancels only the Docker wait client. It does **not** kill the utility,
rerun maintenance, clear quarantine, or resume a scheduled ship. A manager restart,
identity/generation change, daemon failure or durable-report failure also requires
review; the runner never resumes a lost wait automatically. Use normal observation
and explicit Stop followed by the recovery procedure above after reviewing the
outcome. Do not launch a second maintenance utility over a retained writer.

Scheduled maintenance retains its admission/dispatch-window rules and consent to
resume. Its enclosing workflow now allows two hours plus45 minutes for preparation,
Stop and optional resume, so it cannot silently truncate the utility at30 minutes.
Other utility types, runtime startup, and disposable qualification retain their
existing deadlines. These defaults are experimental; real large-pier timing and
peak-resource qualification remain pending.
