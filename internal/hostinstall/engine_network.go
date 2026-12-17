package hostinstall

import (
	"bytes"
	"context"
	"errors"
)

// EngineNetworkOptions configures the next engine start, never a live restart.
// The slirp4netns candidate preserves Ames UDP source ports and addresses, but
// cannot deliver the direct bridge-IP forwards used by incremental projects.
type EngineNetworkOptions struct {
	PortDriver                  string
	AcknowledgeProjectPortLimit bool
	Verification                VerifyOptions
}

type EngineNetworkResult struct {
	GuardRepairResult
	NextStartPortDriver string `json:"next_start_port_driver,omitempty"`
}

// ConfigureEngineNetwork is a local, OS-authorized opt-in for standalone-ship
// runners. Installation and ordinary upgrades retain the existing driver. The
// caller must arrange a separate clean ship stop and engine restart to activate
// a changed selection; this API never stops services, modifies piers, or edits
// host firewall rules. Generated-unit validation and override guards still apply.
func ConfigureEngineNetwork(ctx context.Context, options EngineNetworkOptions) (EngineNetworkResult, error) {
	i := newInstaller()
	return i.configureEngineNetwork(ctx, options)
}

func (i *installer) configureEngineNetwork(ctx context.Context, options EngineNetworkOptions) (result EngineNetworkResult, err error) {
	if options.PortDriver != "builtin" && options.PortDriver != "slirp4netns" {
		return result, errors.New("engine port driver must be builtin or slirp4netns")
	}
	if options.PortDriver == "slirp4netns" && !options.AcknowledgeProjectPortLimit {
		return result, errors.New("slirp4netns requires acknowledgement that incremental project HTTP ports are unsupported; use builtin for project runners")
	}
	i.enginePortDriver = options.PortDriver
	defer func() { i.enginePortDriver = "" }()
	result.GuardRepairResult, err = i.repairEngineGuardWithOptions(ctx, options.Verification)
	if err == nil {
		result.NextStartPortDriver = options.PortDriver
	}
	return result, err
}

// The input is a compiled-in template, never an arbitrary installed unit.
func enginePortDriverUnit(template []byte, driver string) []byte {
	return bytes.Replace(template,
		[]byte("Environment=DOCKERD_ROOTLESS_ROOTLESSKIT_PORT_DRIVER=builtin\n"),
		[]byte("Environment=DOCKERD_ROOTLESS_ROOTLESSKIT_PORT_DRIVER="+driver+"\n"), 1)
}
