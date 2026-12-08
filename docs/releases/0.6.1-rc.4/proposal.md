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

Frozen source is `1bb582c89bb7f5d164e54c52b53525ead7fc0b95`.
[Artifact identities](artifacts.json) and the [qualification record](qualification.json)
bind the matching bundle, three binaries, skills and optional reviewed runtime.
The distribution commit changes only documentation and native release pins.

The exact packaged binaries passed all17 checks in a fresh offline owner-user
VM: shared networking and real bidirectional Ames acknowledgements, native socket
connectivity, hard ship limits, advisory budget alerts, runner restart, brass
production/export, complete checkpoint/restore, booting the conventional
descendants from brass, all eight fake codes, and explicit disposal/deletion.
The [runtime receipt](runtime-vm.json) records the input hashes and assertions.
Single-run timing observations are not a controlled benchmark.

The complete packaged UI and helpers passed stable0.6.0→rc.4 activation, rescan,
preference preservation and cold restart in an isolated stock-Omarchy shell on
headless Sway. The [desktop receipt](desktop.json) covers this desktop-only path,
not an installed-runner upgrade. Six Qt invalid-context warnings occurred during
reload; the [same comparison using rc.3](desktop-warnings.json) produced the same
warnings. Neither cold restart emitted them; their root cause remains unassigned.
Separate dashboard tests covered budget editing, Agent Help context and stale
selection/drain handling.

Full Go source tests, targeted race/fault tests, historical migration/older-writer
tests, QML, bootstrap, packaging and skill checks passed. The source receipt
distinguishes the full run from targeted checks after the final changes.
The native socket was connected, but no application-level native-control exchange
was exercised. Arbitrary runtime combinations remain the developer's choice.

The runtime lab peaked at50.87GiB aggregate charged storage, below the authorized
80GiB cap. [Classified generated disks and caches were retired](retirement.json),
leaving38.45GiB at the final measurement. Compact evidence, immutable release
assets, shared prerequisites and all manual DEV/production state were preserved.

Candidate: [v0.6.1-rc.4](https://github.com/thelifeandtimes/omabit/releases/tag/v0.6.1-rc.4).
Start with the [disposable-runner and desktop-profile guide](../../release-install.md).
