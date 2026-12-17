# 0.6.1-rc.1 — opt-in Ames source-preserving networking

Status: proposed review candidate, not published or qualified stable. Stable/latest
remains 0.6.0. No installed plugin, engine, service, ship or firewall was changed.

Michael (~dinnyt-divsud) reported that the builtin RootlessKit port driver gives
outbound Ames UDP an ephemeral host source port and rewrites incoming UDP sources.
The report was supplied by the owner on 2026-12-02 from
`urb://~dinnyt-divsud/omabit/omabit-ames-nat-report`; connector access to that page
was unavailable. Its production observations are reporter evidence, not independent
measurements of that runner.

## Review and independent evidence

The proposed slirp4netns mechanism is supported by
[RootlessKit 3.3.0's driver](https://github.com/rootless-containers/rootlesskit/blob/v3.3.0/pkg/port/slirp4netns/slirp4netns.go),
which translates publication into `add_hostfwd` and disallows loopback child IPs.
[libslirp 4.9.7 UDP](https://gitlab.freedesktop.org/slirp/libslirp/-/blob/v4.9.7/src/udp.c)
binds a persistent forwarded socket and looks up outbound UDP by its guest source
tuple. The matching guest address and port are essential: distinct 1:1 Ames ports
and Docker's retained masquerade source port are prerequisites. The upstream
[driver table](https://github.com/rootless-containers/rootlesskit/blob/v3.3.0/docs/port.md)
documents UDP source-IP loss for builtin and propagation for slirp4netns. Those
published throughput figures are benchmark results, not an Omabit measurement.

The claim that routers cannot hairpin dynamic mappings is too broad.
[RFC 4787 section 6](https://www.rfc-editor.org/rfc/rfc4787.html#section-6)
describes that behavior and requires hairpin support. The reporter's router failed
its observed route. Fixed ports make explicit forwards and a narrowly scoped host
hairpin practical; they do not guarantee every router preserves ports or hairpins.
The galaxy symptom and how Vere learned each polluted lane remain unproved.

[The independent offline VM result](../../diagnostics/2026-12-02-ames-network-probe.json)
uses Docker 29.9.1, RootlessKit 3.2.0, slirp4netns 1.3.6/libslirp 4.9.5 and the
pinned 29.7.2 launcher. Two static UDP probes use separate bridges and published
ports 34601/34602. An observer outside RootlessKit sees builtin sources 57460/52683,
then exactly 34601/34602 with slirp4netns. Unsolicited source addresses survive and
both probes exchange replies via the VM's non-loopback address. Ordinary Docker
HTTP publication succeeds with both drivers; removing a RootlessKit API mapping
is verified. This is an isolated host-address test, not public WAN/STUN evidence.

**A global driver switch fails an existing Omabit feature.** The exact incremental
project request (`tcp4`, parent `127.0.0.1`, private bridge child IP, port 8080)
returns a valid API receipt under both drivers. HTTP succeeds with builtin and
times out with slirp4netns. Accepting the driver name or API receipt would hide a
broken project. The existing builtin gate is retained with an explicit explanation.
A future general default needs a separately qualified project forwarding design.

## Candidate behavior and support window

This RC proposes an explicit local command for **owner-user runners containing
standalone ships**, using IPv4 and distinct 1:1 published Ames ports:

```sh
sudo /path/to/rc/urbit-runner-linux-amd64 configure-engine-network \
  --port-driver slirp4netns \
  --acknowledge-host-changes \
  --acknowledge-project-port-limit
```

The command authenticates native packages and the registered owner, validates exact
generated unit bytes and stages the driver for the next engine start. Custom units
and drop-ins are preserved and refused for review. `--fetch-missing` explicitly
allows the existing native download-only verification path if cached evidence is
missing. The result's `next_start_port_driver` describes the unit, not the active
process. Errors retain `partial` and require inspecting the installed unit.

It performs no engine restart, ship stop, pier operation, routing change, conntrack
flush or public-address discovery. Activate during a separate maintenance window:
stop ships cleanly through Omabit, stop/restart the engine using the owner's normal
service controls, inspect the active RootlessKit driver, restart selected ships and
verify UDP source ports, HTTP reachability and Ames. A router or narrowly scoped
host hairpin may still be needed. Do not silently install a guessed WAN DNAT rule.

Ordinary repairs and upgrades preserve the exact opted-in unit. Fresh installs
retain builtin. Select `--port-driver builtin --acknowledge-host-changes` with the
same candidate to stage reversal; then use another clean maintenance window.
Do not downgrade installed binaries or database markers to reverse networking.
The command refuses dedicated-account installs; they are outside this RC window.

Do not opt in on runners with incremental fake projects. IPv6 forwarding, projects,
remote service upgrades and automatic hairpin configuration are outside this
candidate's supported configuration. The proposed direct upgrade starting point
is published 0.6.0/schema67, with matching RC runner/collector/CLI artifacts. Stored
formats and schema67 are unchanged. Earlier stable users first follow their
existing supported upgrade path to 0.6.0. The installed final-artifact upgrade
rehearsal remains a gate, not a claim inferred from schema compatibility.

## Qualification and promotion gates

- Completed: upstream mechanism review; independent two-bridge packet probe;
  ordinary Docker HTTP and exact project-port comparison; source regression tests
  for explicit selection, repair/upgrade preservation, reversal, local edits,
  interrupted unit publication and unauthorized requests.
- Required before wider release: exact frozen artifacts, actual local 0.6.0 upgrade
  with preserved identities/history and running/stopped intent, native plugin
  qualification and required source/race/QML CI.
- Required before claiming real Ames resolution: disposable livenet ships showing
  galaxy STUN at the published port, bidirectional `|hi`, and moon-to-star delivery;
  qualify router or host hairpin independently. No existing protected identity is
  an eligible fixture.
- The source is proposed as `0.6.1-rc.1`; do not mark it stable, repoint latest,
  change protected master or deploy it to an installed runner on this evidence.

The owner kept the 40 GiB experiment cap and authorized removing obsolete evidence.
[The removal manifest](../../diagnostics/2026-12-02-ames-evidence-retirement.json)
records seven old generated disk/payload files and 6.80 GiB reclaimed. Both portable
human-review sessions and bases, native DEV roots, original migration fixtures,
immutable release inputs and compact failure records were preserved.
