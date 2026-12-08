//go:build linux && amd64

package managed

import (
	"context"
	"git.thechristophgroup.org/thelifeandtimes/omabit/internal/runtimequalify"
	"git.thechristophgroup.org/thelifeandtimes/omabit/internal/workspace"
)

func (realBackend) WorkspaceEngine(ctx context.Context) (workspace.Engine, error) {
	return runtimequalify.OpenWorkspaceEngine(ctx)
}
