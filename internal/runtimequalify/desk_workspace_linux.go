//go:build linux && amd64

package runtimequalify

import (
	"context"
	"errors"
	"fmt"

	"git.thechristophgroup.org/thelifeandtimes/omabit/internal/protocol"
	"git.thechristophgroup.org/thelifeandtimes/omabit/internal/workspace"
)

// OpenWorkspaceDesk binds ordinary desk calls to one manifest project member.
// The runner has already matched its saved revision, generation and container.
func OpenWorkspaceDesk(ctx context.Context, selected workspace.DeskSelection) (*DeskRuntime, error) {
	engine, err := OpenWorkspaceEngine(ctx)
	if err != nil {
		return nil, err
	}
	e, ok := engine.(*workspaceEngine)
	if !ok {
		return nil, errors.New("project engine unavailable")
	}
	return openWorkspaceDesk(ctx, e.q, e, selected)
}

func openWorkspaceDesk(ctx context.Context, q *qualifier, engine workspace.Engine, selected workspace.DeskSelection) (*DeskRuntime, error) {
	member := selected.Member
	if !protocol.ValidFakeShip(member.Config.Ship) {
		return nil, errors.New("project desk ship identity is invalid")
	}
	if err := q.verifyEngine(ctx); err != nil {
		return nil, err
	}
	process, err := selected.Inspect(ctx, engine)
	if err != nil {
		return nil, err
	}
	// Members share one network namespace. Each pier records its own Lens port,
	// and every call also verifies the ship that answers on it.
	ports, err := readHTTPPortsAt(member.Pier)
	if err != nil {
		return nil, err
	}
	port, err := privateHTTPPort(ports, member.Config.InternalHTTPPort)
	if err != nil {
		return nil, err
	}
	s := &DeskRuntime{ship: member.Config.Ship, pier: member.Pier, endpoint: fmt.Sprintf("http://127.0.0.1:%d", port), httpEndpoint: fmt.Sprintf("http://127.0.0.1:%d", member.Config.InternalHTTPPort), containerID: process.ContainerID, q: q}
	s.check = func(ctx context.Context) error {
		current, err := selected.Inspect(ctx, engine)
		if err != nil {
			return err
		}
		if current != process {
			return errors.New("project member restarted during desk operation")
		}
		if now, err := readHTTPPortsAt(member.Pier); err != nil || now != ports {
			return errHTTPPorts
		}
		return nil
	}
	s.hostOrigin = func(ctx context.Context) (string, error) {
		if err := s.check(ctx); err != nil {
			return "", err
		}
		if member.PublishedHTTPPort < 1024 {
			return "", errors.New("project host route unavailable")
		}
		return fmt.Sprintf("http://127.0.0.1:%d", member.PublishedHTTPPort), nil
	}
	// s.process stays unset: it proves a release-pinned runtime for Grubbery
	// restart recovery, and manifest runtimes are the developer's choice.
	return s, s.check(ctx)
}
