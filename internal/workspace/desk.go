package workspace

import (
	"context"
	"errors"

	"git.thechristophgroup.org/thelifeandtimes/omabit/internal/apppolicy"
)

// DeskFeature advertises managed desk work on manifest project members.
const DeskFeature = "project-workspace-desks-v1"

// deskCreator marks targets owned by this package. Registered networks use
// their creating operation here, so the two project families cannot match.
const deskCreator = "manifest-workspace"

// DeskTarget names one member for saved permissions and desk operations.
// Manifest member IDs are unique only within their project, while a runner's
// policy inventory needs one instance ID per ship. The project's random ID
// supplies the difference; the full ID and generation still bind the target.
// An initialized pier is never replaced within a generation, so a restored or
// recreated fleet cannot inherit an earlier fleet's grant.
func DeskTarget(s State, member Member) apppolicy.Target {
	if len(s.ID) != 32 {
		return apppolicy.Target{}
	}
	return apppolicy.Target{InstanceID: "ws-" + s.ID[:12] + "-" + member.Config.ID, ProjectID: s.ID, Generation: s.Generation, Creator: deskCreator}
}

func IsDeskTarget(t apppolicy.Target) bool { return t.ProjectID != "" && t.Creator == deskCreator }

// DeskReady reports a settled saved identity, not a running process. Stopping a
// member preserves its permissions, as it does for registered networks.
func DeskReady(s State, member Member) bool {
	return !s.Deleted && !s.RecoveryRequired && s.Publication == nil && s.WorkingDirectory != "" && s.Generation != 0 && member.Initialized
}

// DeskSelection is one member of an idle project whose saved state is running.
type DeskSelection struct {
	State  State
	Member Member
}

// SelectDesk resolves a target from saved states. Clients use it to choose a
// runtime; the runner repeats it under admission and then calls Inspect.
func SelectDesk(states []State, target apppolicy.Target) (DeskSelection, error) {
	if !IsDeskTarget(target) {
		return DeskSelection{}, errors.New("select a manifest project member")
	}
	for _, s := range states {
		for _, member := range s.Members {
			if DeskTarget(s, member) != target.Ship() {
				continue
			}
			if s.Operation != nil && (s.Operation.Status == "queued" || s.Operation.Status == "running") {
				return DeskSelection{}, errors.New("wait for the project operation to finish")
			}
			if !DeskReady(s, member) || member.State != "running" || member.ContainerName == "" || member.ContainerID == "" {
				return DeskSelection{}, errors.New("select a ready running project member")
			}
			return DeskSelection{State: s, Member: member}, nil
		}
	}
	return DeskSelection{}, errors.New("project member or generation changed")
}

// DeskProcess identifies one live launch of the selected container.
type DeskProcess struct{ ContainerID, StartedAt string }

// Inspect verifies ownership, mounts, containment and network of the selected
// container. Callers compare results to detect a restart around their work.
func (d DeskSelection) Inspect(ctx context.Context, e Engine) (DeskProcess, error) {
	c, err := ownedContainer(ctx, e, &d.State, d.Member.ContainerName, d.Member.ContainerID, d.Member.Config.ID)
	if err != nil {
		return DeskProcess{}, err
	}
	if c == nil || !c.State.Running || c.State.Paused || c.State.Restarting || c.State.Dead || c.State.StartedAt == "" || d.State.AnchorID == "" || c.HostConfig.NetworkMode != "container:"+d.State.AnchorID {
		return DeskProcess{}, errors.New("selected project member is not running")
	}
	return DeskProcess{ContainerID: c.ID, StartedAt: c.State.StartedAt}, nil
}
