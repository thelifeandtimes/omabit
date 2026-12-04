# 0.6.1-rc.3 — wait for long maintenance safely

Experimental local Linux/amd64 candidate on `fix/maintenance-recovery-061`.
Stable/latest remains0.6.0. Builds on rc.2's container-aware admission and explicit
failed-maintenance recovery, and retains the Ames proposal's default builtin driver
and limited slirp4netns opt-in. This candidate is not deployed or published.

A nearly13-minute meld outlasted the old10-minute Docker wait, which left its
utility running but its operation failed. Pack/meld now have an initial30 minutes,
then extend while activity remains recent or unknown, with a2-hour maximum.
After the initial allowance,15 minutes of continuous fresh complete CPU/I/O
observations without measurable activity ends the wait. Missing metrics do not
mean idle; activity is not proof of useful progress. Scheduled workflows reserve
the full utility budget plus lifecycle time.

One exact utility is launched. Wait-client expiration never kills, retries or
replaces it. OOM, interrupted observation and maximum/idle expiry preserve evidence
and quarantine for explicit review. The Maintenance pane exposes elapsed time,
limits and the last saved observation, aging it honestly when updates stop.

[The guide](../../maintenance-recovery.md) explains timing and retained-writer
recovery. [The design](../../maintenance-recovery-design.md) documents alternatives
and the cross-operation audit. Optional wait telemetry needs no migration beyond
schema68; matching runner/collector/UI artifacts provide the new behavior.

Use a disposable owner-user runner, preserve its database before upgrading, and
rehearse manual and scheduled pack/meld. Test an operation lasting over10 minutes,
then interruption and explicit Stop/review/acknowledgement. Retained rc.2 artifacts
remain separate; never overwrite an immutable version or lower schema markers.

Source tests model long timelines and inject daemon/counter/persistence failures;
offscreen Qt checks visible and stale status. They are not a real large-pier Vere
benchmark or installed stable-upgrade qualification. Published/native stable
release gates remain open. Exact source, artifact checksums and test receipts are
recorded alongside this proposal after the clean build.
