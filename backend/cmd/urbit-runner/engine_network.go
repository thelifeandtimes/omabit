package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"time"

	"git.thechristophgroup.org/thelifeandtimes/omabit/internal/hostinstall"
	"git.thechristophgroup.org/thelifeandtimes/omabit/internal/protocol"
)

func runConfigureEngineNetworkWith(ctx context.Context, args []string, stdout, stderr io.Writer, euid func() int, configure func(context.Context, hostinstall.EngineNetworkOptions) (hostinstall.EngineNetworkResult, error)) int {
	f := flag.NewFlagSet("configure-engine-network", flag.ContinueOnError)
	f.SetOutput(io.Discard)
	driver := f.String("port-driver", "", "builtin or slirp4netns")
	ack := f.Bool("acknowledge-host-changes", false, "authorize changing the next engine start configuration")
	projects := f.Bool("acknowledge-project-port-limit", false, "acknowledge slirp4netns cannot serve incremental project HTTP ports")
	fetch := f.Bool("fetch-missing", false, "allow native package download-only verification")
	fail := func(message string, code int) int {
		_ = json.NewEncoder(stderr).Encode(protocol.ErrorResponse{Error: protocol.APIError{Code: "engine_network_error", Message: message}})
		return code
	}
	if err := f.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			fmt.Fprintln(stdout, `Usage: urbit-runner configure-engine-network --port-driver builtin|slirp4netns --acknowledge-host-changes [--acknowledge-project-port-limit] [--fetch-missing]

Local root only, for a registered owner-user installation. Changes only a
recognized generated unit and reloads the user manager. Never stops ships or
restarts Docker; next_start_port_driver is staged configuration, not live proof.
Ordinary repairs/upgrades preserve this selection. Custom units/drop-ins refuse.

slirp4netns is an opt-in Ames networking candidate for standalone ships. It
preserves IPv4 UDP source ports/addresses with distinct 1:1 published Ames ports.
It does not support incremental project HTTP forwards or IPv6 publication.
Use builtin on runners with projects. Selecting slirp4netns requires the explicit
--acknowledge-project-port-limit flag. Router/host hairpin routing may still be
needed; this command does not change firewall, routing or conntrack state.

To activate, separately stop ships cleanly and restart the engine during a
maintenance window, then verify the active driver and connectivity. Select
builtin with this same command to stage reversal. Do not downgrade binaries or
reset state. Default verification is offline; --fetch-missing permits native
package download-only verification. Time limit: 2 minutes offline, 10 with fetch.`)
			return 0
		}
		return fail("require --port-driver builtin|slirp4netns and --acknowledge-host-changes; see --help", 2)
	}
	if f.NArg() != 0 || !*ack || (*driver != "builtin" && *driver != "slirp4netns") || (*driver == "slirp4netns" && !*projects) {
		return fail("require an explicit driver and host acknowledgement; slirp4netns also requires --acknowledge-project-port-limit", 2)
	}
	if euid() != 0 {
		return fail("engine networking requires explicit local root authorization", 1)
	}
	timeout := 2 * time.Minute
	if *fetch {
		timeout = 10 * time.Minute
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	result, err := configure(ctx, hostinstall.EngineNetworkOptions{PortDriver: *driver, AcknowledgeProjectPortLimit: *projects, Verification: hostinstall.VerifyOptions{FetchMissing: *fetch}})
	if encodeErr := json.NewEncoder(stdout).Encode(result); encodeErr != nil {
		return fail("could not write network configuration result; review the unit before retrying", 1)
	}
	if err != nil {
		return fail("network configuration did not complete; review native package verification, owner identity and unit overrides before retrying", 1)
	}
	return 0
}
