//go:build linux && amd64

package managed

import (
	"context"

	"git.thechristophgroup.org/thelifeandtimes/omabit/internal/protocol"
	"git.thechristophgroup.org/thelifeandtimes/omabit/internal/runtimequalify"
	"git.thechristophgroup.org/thelifeandtimes/omabit/internal/workspace"
)

type workspaceDeskBackend interface {
	OpenWorkspaceDesk(context.Context, workspace.DeskSelection) (deskRuntime, error)
}

func (realBackend) OpenWorkspaceDesk(ctx context.Context, selected workspace.DeskSelection) (deskRuntime, error) {
	return runtimequalify.OpenWorkspaceDesk(ctx, selected)
}

// beginWorkspaceOperation admits one project operation. The project stays marked
// from before its queued receipt is saved until after its final state is saved.
// Desk work holds r.mu for its whole duration, so neither can overlap the other.
func (r *Server) beginWorkspaceOperation(project string) (func(), error) {
	if err := r.beginUpdateBulk(); err != nil {
		return nil, err
	}
	r.mu.Lock()
	if r.workspaceBusy == nil {
		r.workspaceBusy = map[string]int{}
	}
	r.workspaceBusy[project]++
	r.mu.Unlock()
	return func() {
		r.mu.Lock()
		if r.workspaceBusy[project]--; r.workspaceBusy[project] == 0 {
			delete(r.workspaceBusy, project)
		}
		r.mu.Unlock()
		r.endUpdateBulk()
	}, nil
}

// openWorkspaceDesk requires r.mu, like openDesk. It reads saved project state
// without the coordinator's lock: Submit waits for r.mu while holding that lock.
func (r *Server) openWorkspaceDesk(ctx context.Context, selection protocol.DeskSelection) (deskRuntime, error) {
	b, ok := r.b.(workspaceDeskBackend)
	if !ok || r.s.workspaceStates == nil {
		return nil, bad("manifest project desk adapter unavailable")
	}
	states, err := r.s.workspaceStates()
	if err != nil {
		return nil, err
	}
	selected, err := workspace.SelectDesk(states, selection.Target)
	if err != nil {
		return nil, conflict("runtime_changed", err.Error())
	}
	if r.workspaceBusy[selected.State.Manifest.Project] != 0 {
		return nil, conflict("runtime_changed", "wait for the project operation to finish")
	}
	if selected.State.Revision != selection.ConfigRevision || selected.Member.ContainerID != selection.RuntimeID {
		return nil, conflict("runtime_changed", "select the current project revision and container")
	}
	return b.OpenWorkspaceDesk(ctx, selected)
}
