# Omabit 0.6.1-rc.4 experimental bundle

This Linux/amd64 candidate contains matching `omabit`, `urbit-collector` and
`urbit-runner` binaries, the project dashboard and three agent skills. It adds
repository-defined fake fleets, advisory budgets, parallel starts, checkpoints,
brass pill collections and explicit cleanup. It also includes the earlier0.6.1
maintenance recovery/wait-policy changes. Stable/latest remains0.6.0.

## Experiment with a disposable runner

Verify the archive against the published release checksums, extract it, then
verify its contents with `sha256sum --check SHA256SUMS`. The tools are under
`build/`; the complete workflow is in `docs/manifest-projects.md` and
`skills/omabit-operator/references/manifest-projects.md`.

Use a fresh disposable owner-user runner for the first experiment. This candidate
uses schema69 and is not a qualified stable installed-service upgrade. Back up
any existing test runner's database, managed workspace directory and runtime
profile collection together before a deliberate test upgrade. Older writers
refuse schema69; returning the desktop to stable does not downgrade runner data.
Do not lower schema markers or clear operation journals.

With the matching tools and an enrolled disposable runner:

```sh
./build/omabit project init --project example
./build/omabit project plan
./build/omabit project up --runner TEST_RUNNER
./build/omabit project observe --runner TEST_RUNNER --project example
./build/omabit project checkpoint save ready --runner TEST_RUNNER --project example --stop
./build/omabit project checkpoint restore ready --runner TEST_RUNNER --project example
./build/omabit project up --runner TEST_RUNNER --project example
```

Review the generated eight-ship manifest before startup. Its32GiB/6CPU/40GiB
aggregate thresholds are advisory. Each ship defaults to a4GiB/no-swap ceiling,
two CPUs and loom31; two boot concurrently. Trim the fleet or set project/ship
limits for the available host. The starter explicitly enables local native control.
HTTP binds runner loopback. Private Azimuth chains are outside this workflow.

`up --project NAME` preserves the saved fleet's effective settings; include
`--manifest FILE` when intentionally reapplying repository configuration.
`pill build NAME --member ID` produces brass by default. Developers can supply
other pills, recipes, runtime images or binaries. Arbitrary combinations are not
claimed compatible. Cleanup requires explicit commands; no expiry or automatic
pruning is enabled.

## Desktop and agent experimentation

Use a separate named desktop profile for this candidate. From an Omabit source
checkout, `scripts/omabit-dev.py import-release RELEASE_JSON BUNDLE_TAR_GZ`
verifies/imports the bundle; `profile-create manifest-rc4` creates an isolated
profile; `select manifest-rc4 --release DIGEST` selects the returned release
digest. Follow `docs/desktop-development.md` for the activation and rollback
procedure. Profile selection does not change an installed runner. Enroll the test
runner in that profile. Do not use the bundle's general `install.sh --replace`
path to overwrite a production desktop for this experiment.

The Projects pane provides observations, advisory-budget controls and Agent Help
for explaining or working on a project. Project lifecycle and artifact operations
are exposed through CLI/MCP and documented in the packaged skills. The recommended
pill remains the frozen59,351,751-byte bootstrap artifact with SHA256
`85635c0b17a138a6473580ca362475faadf281e09cc9fa3746cfc698cc054f62`.
The optional reviewed Vere archive is a convenient runtime selection, not a
required whitelist for personal project runtimes.

Exact frozen source, artifact identities, test results and limits accompany the
GitHub prerelease and `docs/releases/0.6.1-rc.4/` in the repository. No installed
service or protected pier was changed to publish this candidate.
