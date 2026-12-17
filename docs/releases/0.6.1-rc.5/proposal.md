# Omabit 0.6.1-rc.5

This local candidate carries the [rc.4 project and maintenance changes](../0.6.1-rc.4/proposal.md)
with a project tree, consistent agent help and a quieter desktop. Long technical
identifiers move into details and tooltips. The desktop, CLI, collector, runner
and agent guidance are packaged from one commit. Published native pins stay
on the previous candidate during the trial.

## Upgrade trial

Rehearse from the published 0.6.0 bundle with a running fake ship and a
stopped one. Verify that a declined update leaves the fleet intact, the
authorized manager update preserves the engine and running containers, and
the desktop can resume observation. Check service identity, history and
runtime settings after reconnecting.

The owner runner advances its database from schema 67 to 69. Once migrated,
keep a compatible manager in place. Changing the desktop selection alone
cannot reverse a migration. Preserve the engine, existing piers and runtime
selections, and use the same verified installer if an update needs a retry.

The local trial precedes stable packaging. A stable build needs its own
artifact checks, upgrade evidence and reviewed release pull request.
