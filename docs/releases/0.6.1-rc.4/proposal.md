# 0.6.1-rc.4 — repository-defined fake projects

This experimental candidate adds `omabit.manifest`, flexible fake-project and
ship settings, advisory budgets, parallel starts, stopped-fleet checkpoints,
brass pill collections, explicit cleanup and a project observability dashboard.
It retains the earlier0.6.1 maintenance-recovery, wait-policy and Ames changes.
Stable/latest remains0.6.0. Publication does not install or upgrade a service.

The [guide](../../manifest-projects.md) and packaged operator/developer skills
cover the complete workflow. A repository can keep its manifest and artifact
pins in Git. The starter hierarchy uses ~zod/~nec and editable descendants;
private Azimuth chains are outside this feature. Runtime choices belong to the
developer, including personally built binaries and images. Budget alerts do not
impose aggregate cgroups or automatic storage cleanup.

A project has one working fleet/network and any number of named immutable
checkpoints within the documented metadata bounds. Restore preserves prior
working copies until explicit disposal. Durable actor-bound receipts and explicit
reconciliation handle interrupted operations without automatic replay. HTTP is
runner-loopback only and native control is local to each pier.

Use the matching Linux/amd64 tools on a disposable owner-user runner for initial
experimentation. Schema69 preserves existing managed rows and fences old writers;
back up the workspace directory with the database and runtime-profile collection.
This candidate does not claim arbitrary-runtime compatibility, a large-pier
maintenance benchmark, or stable installed-service upgrade qualification.

Artifact identities and exact source, runtime, migration, race and QML results
are recorded alongside this proposal after the final frozen build.
