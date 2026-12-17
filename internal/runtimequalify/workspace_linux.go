//go:build linux && amd64

package runtimequalify

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"git.thechristophgroup.org/thelifeandtimes/omabit/internal/bootpill"
	"git.thechristophgroup.org/thelifeandtimes/omabit/internal/projectmanifest"
	"git.thechristophgroup.org/thelifeandtimes/omabit/internal/runtimeprofile"
	"git.thechristophgroup.org/thelifeandtimes/omabit/internal/workspace"
)

type workspaceEngine struct {
	q  *qualifier
	mu sync.Mutex
}

// OpenWorkspaceEngine shares the installed owner's engine boundary, but neither
// registers fake workspace members as ordinary ships nor modifies old projects.
func OpenWorkspaceEngine(ctx context.Context) (workspace.Engine, error) {
	q := &qualifier{d: defaults(), phase: "manifest-project"}
	if err := q.accountBoundary(true); err != nil {
		return nil, err
	}
	q.base = filepath.Join(q.d.home, ".local/share/urbit-runner/managed")
	q.r.Directory = filepath.Join(q.base, "workspace-engine")
	q.config = filepath.Join(q.r.Directory, "docker-config")
	for _, path := range []string{q.r.Directory, q.config} {
		if err := os.Mkdir(path, 0700); err != nil && !errors.Is(err, os.ErrExist) {
			return nil, err
		}
		if err := q.owned(path, os.ModeDir, true); err != nil {
			return nil, err
		}
	}
	if err := q.verifyEngineAccess(ctx, true); err != nil {
		return nil, err
	}
	return &workspaceEngine{q: q}, nil
}

func (e *workspaceEngine) Run(ctx context.Context, args ...string) (string, error) {
	// Runtime/pill builds may take longer than ordinary metadata operations;
	// the caller owns the operation deadline. Cancellation never kills a ship.
	timeout := 30 * time.Second
	if len(args) > 1 && args[0] == "image" && args[1] == "pull" {
		timeout = 20 * time.Minute
	}
	if len(args) > 1 && args[0] == "container" && args[1] == "exec" {
		timeout = 2*time.Hour + time.Minute
	}
	// Boundary verification updates identity fields. Give every concurrent
	// command its own qualifier while preserving the original identity pin.
	q := *e.q
	return q.docker(ctx, timeout, args...)
}

func (e *workspaceEngine) ResolveRuntime(ctx context.Context, r projectmanifest.Runtime) (string, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	image := r.Image
	if r.Profile != "" {
		p, err := runtimeprofile.Resolve(r.Profile)
		if err != nil {
			return "", err
		}
		image = p.Image
		// Local profiles may carry an offline archive; reuse the existing exact
		// profile loader rather than requiring a registry publication.
		q := *e.q
		q.d.runtimeProfile = r.Profile
		if err = q.managedImage(ctx); err != nil {
			return "", err
		}
	}
	inspect := func() (string, error) {
		out, err := e.Run(ctx, "image", "inspect", image)
		if err != nil {
			return "", err
		}
		var images []struct {
			ID               string `json:"Id"`
			Architecture, Os string
			Config           struct{ Volumes map[string]any }
		}
		if json.Unmarshal([]byte(out), &images) != nil || len(images) != 1 || images[0].Os != "linux" || images[0].Architecture != "amd64" || !strings.HasPrefix(images[0].ID, "sha256:") || len(images[0].ID) != 71 {
			return "", errors.New("selected runtime image must be linux/amd64 with an immutable image ID")
		}
		for path := range images[0].Config.Volumes {
			if path != "/urbit" {
				return "", errors.New("runtime image declares an unsupported implicit volume")
			}
		}
		return images[0].ID, nil
	}
	if id, err := inspect(); err == nil {
		return id, nil
	}
	if r.Profile != "" {
		return "", errors.New("installed runtime profile image unavailable")
	}
	if _, err := e.Run(ctx, "image", "pull", "--platform", "linux/amd64", image); err != nil {
		return "", err
	}
	return inspect()
}

func (e *workspaceEngine) DefaultPill(ctx context.Context) (projectmanifest.Artifact, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	pin := bootpill.RecommendedDescriptor()
	path := filepath.Join(e.q.r.Directory, "recommended-"+pin.SHA256+".pill")
	if err := bootpill.Verify(ctx, path, pin); err != nil {
		temp, err := os.MkdirTemp(e.q.r.Directory, ".recommended-")
		if err != nil {
			return projectmanifest.Artifact{}, err
		}
		defer os.RemoveAll(temp)
		staged, _, err := bootpill.ResolveExpected(ctx, bootpill.RecommendedURL, temp, &pin)
		if err != nil {
			return projectmanifest.Artifact{}, err
		}
		if err = os.Rename(staged, path); err != nil {
			return projectmanifest.Artifact{}, err
		}
	}
	return projectmanifest.Artifact{Source: path, SHA256: pin.SHA256, Bytes: pin.Bytes}, nil
}

func (e *workspaceEngine) Probe(ctx context.Context, port uint16, ship string) error {
	actual, err := readHostIdentity(ctx, "http://127.0.0.1:"+strconv.Itoa(int(port))+"/~/host")
	if err != nil {
		return err
	}
	if actual != ship {
		return errors.New("project HTTP identity differs from the selected fake")
	}
	return nil
}
