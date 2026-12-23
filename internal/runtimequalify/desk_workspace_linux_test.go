//go:build linux && amd64

package runtimequalify

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"git.thechristophgroup.org/thelifeandtimes/omabit/internal/projectmanifest"
	"git.thechristophgroup.org/thelifeandtimes/omabit/internal/workspace"
)

// workspaceDeskEngine answers only the two read-only ownership queries.
type workspaceDeskEngine struct{ container map[string]any }

func (e *workspaceDeskEngine) Run(_ context.Context, args ...string) (string, error) {
	switch strings.Join(args[:2], " ") {
	case "container ls":
		return e.container["Id"].(string), nil
	case "container inspect":
		body, err := json.Marshal([]any{e.container})
		return string(body), err
	}
	return "", errors.New("desk adapter attempted an engine effect")
}
func (*workspaceDeskEngine) ResolveRuntime(context.Context, projectmanifest.Runtime) (string, error) {
	return "", errors.New("unexpected")
}
func (*workspaceDeskEngine) DefaultPill(context.Context) (projectmanifest.Artifact, error) {
	return projectmanifest.Artifact{}, errors.New("unexpected")
}
func (*workspaceDeskEngine) Probe(context.Context, uint16, string) error {
	return errors.New("unexpected")
}

func TestWorkspaceDeskUsesOwnMemberPortAndLaunch(t *testing.T) {
	for _, variant := range []string{"ok", "wrong-ship", "wrong-container", "restarted", "port-changed", "missing-ports"} {
		t.Run(variant, func(t *testing.T) {
			f, _, _ := managedFixture(t)
			q := &qualifier{d: f.d, phase: "manifest-project"}
			q.base = filepath.Join(f.d.home, ".local/share/urbit-runner/managed")
			q.r.Directory = filepath.Join(q.base, "workspace-engine")
			q.config = filepath.Join(q.r.Directory, "docker-config")
			if err := os.MkdirAll(q.config, 0700); err != nil {
				t.Fatal(err)
			}
			id, project := strings.Repeat("b", 64), strings.Repeat("1", 32)
			pier := filepath.Join(t.TempDir(), "zod", "zod")
			if err := os.MkdirAll(pier, 0700); err != nil {
				t.Fatal(err)
			}
			ports := filepath.Join(pier, ".http.ports")
			if variant != "missing-ports" {
				if err := os.WriteFile(ports, []byte("8081 insecure public\n12329 insecure loopback\n"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			member := workspace.Member{ContainerName: "omabit-ws-" + project + "-g1-zod", ContainerID: id, ImageID: "sha256:fixture", Initialized: true, State: "running", Pier: pier, PublishedHTTPPort: 32768}
			member.Config.ID, member.Config.Ship, member.Config.InternalHTTPPort = "zod", "~zod", 8081
			state := workspace.State{ID: project, RunnerID: "runner", Generation: 1, Revision: 2, AnchorID: strings.Repeat("e", 64), WorkingDirectory: filepath.Dir(filepath.Dir(pier)), Members: []workspace.Member{member}}
			label := "org.omabit.workspace"
			running := map[string]any{"Running": true, "StartedAt": "2026-12-22T00:00:00Z"}
			engine := &workspaceDeskEngine{container: map[string]any{"Id": id, "Name": "/" + member.ContainerName, "Image": member.ImageID,
				"Config":     map[string]any{"Entrypoint": []string{"/bin/sh"}, "Labels": map[string]string{label: project, label + ".runner": "runner", label + ".generation": "1", label + ".role": "zod"}},
				"State":      running,
				"HostConfig": map[string]any{"NetworkMode": "container:" + state.AnchorID},
				"Mounts":     []any{map[string]any{"Type": "bind", "Source": filepath.Dir(pier), "Destination": "/urbit", "RW": true}}}}
			effects := 0
			q.d.executeInput = func(_ context.Context, args, _ []string, body []byte) (string, error) {
				joined := strings.Join(args, " ")
				if !strings.Contains(joined, "container exec --interactive "+id) || !strings.HasSuffix(joined, "http://127.0.0.1:12329") {
					t.Fatal("wrong member or port", joined)
				}
				if strings.Contains(string(body), `"dojo":"our"`) {
					if variant == "wrong-ship" {
						return `"~nec"`, nil
					}
					return `"~zod"`, nil
				}
				effects++
				switch variant {
				case "restarted":
					running["StartedAt"] = "2026-12-22T00:00:01Z"
				case "port-changed":
					if err := os.WriteFile(ports, []byte("8081 insecure public\n12330 insecure loopback\n"), 0600); err != nil {
						t.Fatal(err)
					}
				}
				return `">="`, nil
			}
			selected := workspace.DeskSelection{State: state, Member: member}
			if variant == "wrong-container" {
				selected.Member.ContainerID = strings.Repeat("f", 64)
			}
			runtime, err := openWorkspaceDesk(context.Background(), q, engine, selected)
			if err == nil {
				if origin, e := runtime.hostOrigin(context.Background()); e != nil || origin != "http://127.0.0.1:32768" {
					t.Fatal("wrong host route", origin, e)
				}
				if runtime.process != nil {
					t.Fatal("manifest runtime claimed release-pinned process evidence")
				}
				err = runtime.Commit(context.Background(), "omabit-test")
			}
			if variant == "ok" {
				if err != nil || effects != 1 {
					t.Fatal(err, effects)
				}
				return
			}
			if err == nil || effects > 1 {
				t.Fatal("changed member accepted", err, effects)
			}
			if (variant == "wrong-ship" || variant == "wrong-container" || variant == "missing-ports") && effects != 0 {
				t.Fatal("effect followed a failed binding")
			}
		})
	}
}
