# Omabit 0.6.1

Omabit 0.6.1 lets you start a fake fleet from a repository, save a stopped
fleet for the next test run and review interrupted maintenance without editing
the runner database.

## Projects and the desktop

- Keep an `omabit.manifest` in Git. Preview the plan, choose each ship's runtime,
  native control, loom, memory and CPU settings, and start ships in parallel.
  Project resource thresholds are advisory. Individual container limits still apply.
- Save multiple stopped-fleet checkpoints and restore one working fleet on the
  project network. Build brass pills or supply your own. Cleanup is explicit.
  These projects use fake ships and do not create a private Azimuth chain.
- Expand **Projects** under a runner to see its fleets, ships and status.
  The dashboard shows current use, budgets, checkpoints and pills. Technical
  identifiers are available in details and tooltips.
- Agent Help and project actions use the selected desktop's guidance. You can
  opt into updates of managed skill copies under **Setup → Agent Help and skills**.

## Maintenance and networking

- Before dispatching pack or meld, the runner checks container RAM against the
  checkpoint, host memory and free space on both filesystems. The default stays
  at 4 GiB RAM with no swap and two CPUs. Explicit RAM limits now go up to 64 GiB.
  Loom size and container RAM remain separate settings.
- Long pack and meld operations get 30 minutes initially. Activity or incomplete
  metrics can extend the wait to two hours. After the initial window, 15 minutes
  of confirmed inactivity can end the wait. Expiration leaves the utility for
  review. The owner can review interrupted maintenance after Stop reconciles
  containers. Acknowledgement preserves the failure record and does not restart
  the ship or establish the integrity of its pier.
- The default RootlessKit port driver remains `builtin`. An opt-in
  `slirp4netns` setting is available for standalone runners. Keep `builtin`
  for incremental project HTTP forwarding. The upgrade neither switches the
  driver nor restarts Docker. Routers may still need hairpin support.

## Upgrading

The direct stable path is **0.6.0 → 0.6.1** on Linux/amd64 local owner-user
installations. The local 0.6.1-rc.5 trial can also move to this build. From
0.4.0 or 0.5.0, upgrade to 0.6.0 first. Earlier versions follow their documented
intermediate releases.

1. Check for active work or unresolved recovery. Preserve the management
   database, runtime profiles, any `workspaces/` directory and existing pier
   backups. Project piers and checkpoints live outside the database.
2. Run `omarchy plugin update thelifeandtimes.omabit`. If you explicitly pinned
   a trial desktop, return its profile to following the installed release.
3. Once the desktop shows 0.6.1, use **Setup** to review and authorize the
   separate local service update. Keep the engine running. Check the runner
   identity, ship states and runtime selections afterward.

The manager migrates schema 67 to 69. RC5 already uses 69. Older writers refuse
the newer database. If an update is interrupted, retry the same verified target.
Do not reset enrollments, lower the schema or swap back an old runner alone.

## Tested scope and references

The installed upgrade checks use disposable ships. Remote service upgrades,
real livenet Ames traversal, arbitrary third-party runtimes and peak RAM for
large real-world piers are outside this qualification. The memory check is a
conservative floor. The UDP evidence comes from isolated packet probes.

- [Qualification record](https://github.com/thelifeandtimes/omabit/releases/download/v0.6.1/qualification.json)
- [Manifest projects](https://github.com/thelifeandtimes/omabit/blob/v0.6.1/docs/manifest-projects.md)
- [Recovery procedure and limits](https://github.com/thelifeandtimes/omabit/blob/v0.6.1/docs/maintenance-recovery.md)
- [Agent skill updates](https://github.com/thelifeandtimes/omabit/blob/v0.6.1/docs/agent-skills.md)
- [Ames tradeoffs and probe results](https://github.com/thelifeandtimes/omabit/blob/v0.6.1/docs/releases/0.6.1-rc.1/proposal.md)
