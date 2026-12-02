# Offline Ames forwarding probe

Build the static probe (`CGO_ENABLED=0 go build -trimpath -o PROBE probe.go`).
Run `run.py` with explicit pristine `--portable`, pinned release-upgrade `--init`,
`--probe`, fresh `/tmp/omabit-ames-061-NN --output` and `--run`.

The host launcher admits one 1 GiB scratch allocation under the aggregate 40 GiB
cap, takes the shared experiment lock, verifies base/PID1 hashes and runs a new
no-NIC VM in a private namespace with no host sockets or home mounted. Memory is
capped at 5 GiB with no swap; CPU at one core; runtime at ten minutes. Only the new
VM's disk is writable. No existing engine or ship is consulted. Keep reports and
hashes; retire only that stopped run's generated disk/payload with a manifest.

The VM creates a fresh engine and static-probe image. Two bridges publish unique
UDP ports. A non-loopback observer in the VM's host namespace records outgoing
source tuples, and a separate client checks unsolicited delivery. It compares
builtin/slirp4netns, ordinary loopback Docker HTTP, direct bridge-IP project API
publication and removal. The direct project forward is expected to fail under
slirp4netns even though its API returns success. The overall passed field covers
the UDP/ordinary HTTP assertions, not project support or real ship behavior.

No WAN, router, STUN galaxy, real Vere, installed Omabit upgrade or native desktop
is qualified by this transport probe. Exact software versions are in result.json.
