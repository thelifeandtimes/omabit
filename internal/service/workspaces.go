package service

import (
	"context"
	"errors"
	"io"
	"os"
	"syscall"

	"git.thechristophgroup.org/thelifeandtimes/omabit/internal/client"
	"git.thechristophgroup.org/thelifeandtimes/omabit/internal/collection"
	"git.thechristophgroup.org/thelifeandtimes/omabit/internal/projectmanifest"
	"git.thechristophgroup.org/thelifeandtimes/omabit/internal/workspace"
)

type WorkspaceInput struct {
	Target
	Project string `json:"project"`
}

func (in WorkspaceInput) Validate() error {
	if in.Target.Validate() != nil || !projectmanifest.Name.MatchString(in.Project) {
		return invalid()
	}
	return nil
}

type WorkspaceSubmitInput struct {
	Target
	Request workspace.Request `json:"request"`
}

func (in WorkspaceSubmitInput) Validate() error {
	if in.Target.Validate() != nil || !projectmanifest.Name.MatchString(in.Request.Project) || !projectmanifest.Name.MatchString(in.Request.RequestID) {
		return invalid()
	}
	return nil
}

type WorkspaceOperationInput struct {
	WorkspaceInput
	RequestID string `json:"request_id"`
}
type WorkspaceManifestInput struct {
	Manifest  projectmanifest.Manifest            `json:"manifest"`
	Overrides map[string]projectmanifest.Settings `json:"overrides,omitempty"`
}
type WorkspaceSourceInput struct {
	Source SourceSelection `json:"source"`
}
type WorkspaceStageInput struct {
	Target
	Source   SourceSelection          `json:"source"`
	Manifest projectmanifest.Manifest `json:"manifest"`
}

func (s *Service) registerWorkspaces() error {
	read := []string{"local-metadata-read", "live-probe", "private-runtime-read"}
	caps := []string{workspace.Feature}
	target := "explicit enrolled runner identity and fake-only project name"
	return errors.Join(
		selected(s, description("project.artifacts.v1", "List personal pill/runtime content and the projects/checkpoints that retain it. Explicit hash-selected artifact-prune is separate; no automatic expiry.", []string{"omabit project artifacts"}, read, caps, "operator", target, "read only"), func(ctx context.Context, _ *collection.Registry, e collection.Connection, in Target) ([]workspace.ArtifactInfo, error) {
			c := e.Client(true)
			defer c.Close()
			return c.WorkspaceArtifacts(ctx)
		}),
		bind(s, description("project.manifest.plan.v1", "Resolve a version-1 omabit.manifest, overrides and advisory warnings without filesystem or runtime effects.", []string{"omabit project plan"}, []string{"offline-read"}, nil, "local-user", "versioned fake-only manifest", "pure read"), func(_ context.Context, _ *Service, in WorkspaceManifestInput) (projectmanifest.Plan, error) {
			return in.Manifest.Resolve(in.Overrides)
		}),
		bind(s, description("project.manifest.read.v1", "Read omabit.manifest from an explicitly approved source directory. Does not execute repository code or start the project.", nil, []string{"local-source-read"}, nil, "local-user", "approved source directory handle", "read only"), func(_ context.Context, _ *Service, in WorkspaceSourceInput) (projectmanifest.Manifest, error) {
			root, err := s.source(in.Source)
			if err != nil {
				return projectmanifest.Manifest{}, err
			}
			defer root.Close()
			f, err := root.OpenFile(projectmanifest.Filename, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
			if err != nil {
				return projectmanifest.Manifest{}, err
			}
			defer f.Close()
			info, err := f.Stat()
			if err != nil || !info.Mode().IsRegular() {
				return projectmanifest.Manifest{}, errors.New("manifest must be an ordinary bounded file")
			}
			b, err := io.ReadAll(io.LimitReader(f, projectmanifest.MaxBytes+1))
			if err != nil {
				return projectmanifest.Manifest{}, err
			}
			return projectmanifest.Parse(b)
		}),
		selected(s, description("project.workspace.list.v1", "List manifest-backed fake projects, saved checkpoints, configured resources and operations.", []string{"omabit project list"}, read, caps, "operator", target, "read only"), func(ctx context.Context, _ *collection.Registry, e collection.Connection, in Target) ([]workspace.State, error) {
			c := e.Client(true)
			defer c.Close()
			out, err := c.Workspaces(ctx)
			if err == nil {
				for _, state := range out {
					if state.RunnerID != in.RunnerID {
						return nil, client.ErrIdentityMismatch
					}
				}
			}
			return out, err
		}),
		selected(s, description("project.workspace.read.v1", "Read a project's durable configuration, working generation, checkpoints, pills and operation receipt.", []string{"omabit project status"}, read, caps, "operator", target, "read only"), func(ctx context.Context, _ *collection.Registry, e collection.Connection, in WorkspaceInput) (workspace.State, error) {
			c := e.Client(true)
			defer c.Close()
			out, err := c.Workspace(ctx, in.Project)
			if err == nil && out.RunnerID != in.RunnerID {
				return workspace.State{}, client.ErrIdentityMismatch
			}
			return out, err
		}),
		selected(s, description("project.workspace.observe.v1", "Observe ship states and current resource usage, disk scope and advisory budget alerts. Unknown readings are not zero and exceeding a budget does not stop or prune anything.", []string{"omabit project observe"}, read, caps, "operator", target, "read only; refresh if project changes"), func(ctx context.Context, _ *collection.Registry, e collection.Connection, in WorkspaceInput) (workspace.Observation, error) {
			c := e.Client(true)
			defer c.Close()
			out, err := c.WorkspaceObserve(ctx, in.Project)
			if err == nil && out.State.RunnerID != in.RunnerID {
				return workspace.Observation{}, client.ErrIdentityMismatch
			}
			return out, err
		}),
		selected(s, description("project.workspace.operation.v1", "Look up the original manifest-project operation after a lost reply, timeout or runner restart.", []string{"omabit project operation"}, read, caps, "operator", target, "lookup never resumes effects"), func(ctx context.Context, _ *collection.Registry, e collection.Connection, in WorkspaceOperationInput) (workspace.Operation, error) {
			c := e.Client(true)
			defer c.Close()
			return c.WorkspaceOperation(ctx, in.Project, in.RequestID)
		}),
		selected(s, description("project.workspace.submit.v1", "Submit an explicit manifest-project action: apply/up/budget/stop/reconcile, checkpoint save/restore/delete, member import/clone, pill build/register/delete, dispose/delete, staging cleanup or selected artifact-prune. Request IDs are idempotent and expected_revision is required. Runtime choice is user policy; project budgets are advisory. Whole-project delete and interrupted-operation acknowledgement are explicit.", []string{"omabit project"}, []string{"local-metadata-read", "journal-write", "runtime-mutation"}, caps, "operator", target+"; exact revision and actor-bound request ID", "lost replies: look up the original request ID; no replacement IDs or automatic cleanup"), func(ctx context.Context, _ *collection.Registry, e collection.Connection, in WorkspaceSubmitInput) (workspace.State, error) {
			c := e.Client(true)
			defer c.Close()
			out, err := c.WorkspaceSubmit(ctx, in.Request)
			if err == nil && out.RunnerID != in.RunnerID {
				return workspace.State{}, client.ErrIdentityMismatch
			}
			return out, err
		}),
		selected(s, description("project.manifest.stage.v1", "Resolve and upload pills and personal binaries from an approved repository or explicit HTTPS sources; return a content-bound manifest. This does not launch the project.", nil, []string{"local-source-read", "runner-cache-write", "journal-write", "network-download", "live-probe"}, caps, "operator", target+" and approved repository directory", "content-addressed uploads can be retried"), func(ctx context.Context, _ *collection.Registry, e collection.Connection, in WorkspaceStageInput) (projectmanifest.Manifest, error) {
			root, err := s.source(in.Source)
			if err != nil {
				return projectmanifest.Manifest{}, err
			}
			defer root.Close()
			c := e.Client(true)
			defer c.Close()
			return projectmanifest.Stage(ctx, in.Manifest, root, c.WorkspaceStage)
		}),
	)
}
