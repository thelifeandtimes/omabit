//go:build linux && amd64

package managed

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"git.thechristophgroup.org/thelifeandtimes/omabit/internal/apppolicy"
	"git.thechristophgroup.org/thelifeandtimes/omabit/internal/deskwork"
	"git.thechristophgroup.org/thelifeandtimes/omabit/internal/projectmanifest"
	"git.thechristophgroup.org/thelifeandtimes/omabit/internal/protocol"
	"git.thechristophgroup.org/thelifeandtimes/omabit/internal/workspace"
)

type workspaceDeskBackendFixture struct {
	deskBackendFixture
	opened []workspace.DeskSelection
}

func (*workspaceDeskBackendFixture) WorkspaceEngine(context.Context) (workspace.Engine, error) {
	return nil, errors.New("no engine in this fixture")
}
func (b *workspaceDeskBackendFixture) OpenWorkspaceDesk(_ context.Context, s workspace.DeskSelection) (deskRuntime, error) {
	b.opened = append(b.opened, s)
	return deskRuntimeFixture{&b.deskBackendFixture}, nil
}

func workspaceDeskServer(t *testing.T) (*Server, *workspaceDeskBackendFixture) {
	t.Helper()
	dir := t.TempDir()
	g02Check(t, os.Chmod(dir, 0700))
	b := &workspaceDeskBackendFixture{}
	r, err := newServer(dir, b, time.Hour)
	g02Check(t, err)
	t.Cleanup(func() { g02Check(t, r.Close()) })
	return r, b
}

// workspaceDeskState publishes a saved working fleet without any engine. The
// coordinator's own reader still validates its paths, identity and format.
func workspaceDeskState(t *testing.T, m *workspace.Manager, project, id string) workspace.State {
	t.Helper()
	manifest := projectmanifest.Example(project)
	manifest.Ships = manifest.Ships[:2]
	plan, err := manifest.Resolve(nil)
	g02Check(t, err)
	base := filepath.Join(m.Root, "projects", project)
	for _, part := range []string{"", "operations", "working", "checkpoints", "staging", "working/g1"} {
		g02Check(t, os.MkdirAll(filepath.Join(base, part), 0700))
	}
	s := workspace.State{Format: workspace.Format, RunnerID: m.RunnerID, ID: id, Revision: 2, Generation: 1, Manifest: manifest, PlanDigest: plan.Digest, WorkingDirectory: filepath.Join(base, "working/g1"), AnchorID: strings.Repeat("e", 64), Members: []workspace.Member{}, Checkpoints: []workspace.Checkpoint{}, Pills: map[string]projectmanifest.Pill{}}
	for i, cfg := range plan.Members {
		s.Members = append(s.Members, workspace.Member{Config: cfg, ContainerName: "omabit-ws-" + id + "-g1-" + cfg.ID, ContainerID: strings.Repeat(string(rune('a'+i)), 64), Initialized: true, State: "running", Pier: filepath.Join(s.WorkingDirectory, cfg.ID, strings.TrimPrefix(cfg.Ship, "~")), PublishedHTTPPort: uint16(32768 + i)})
	}
	saveWorkspaceDeskState(t, m, s)
	return s
}
func saveWorkspaceDeskState(t *testing.T, m *workspace.Manager, s workspace.State) {
	t.Helper()
	body, err := json.Marshal(s)
	g02Check(t, err)
	g02Check(t, os.WriteFile(filepath.Join(m.Root, "projects", s.Manifest.Project, "state.json"), body, 0600))
	_, err = m.Read(s.Manifest.Project)
	g02Check(t, err)
}
func workspaceDeskIntent(s workspace.State, member int, policy uint64) deskwork.Intent {
	target := workspace.DeskTarget(s, s.Members[member])
	target.Desk = "example"
	return deskwork.Intent{Version: 1, ID: strings.Repeat("a", 64), Target: target, RuntimeID: s.Members[member].ContainerID, ConfigRevision: s.Revision, PolicyRevision: policy, Action: "create-desk"}
}
func allowWorkspaceDesk(t *testing.T, r *Server, target apppolicy.Target) uint64 {
	t.Helper()
	p, err := r.s.putAppPolicy("setup", apppolicy.Update{Scope: "ship", Target: target.Ship(), Gates: apppolicy.Gates{CreateDesk: apppolicy.Allow, Commit: apppolicy.Inherit, Publish: apppolicy.Inherit}})
	g02Check(t, err)
	return p.Revision
}

func TestWorkspaceMembersReachPolicyInventory(t *testing.T) {
	r, _ := workspaceDeskServer(t)
	alpha := workspaceDeskState(t, r.workspaces, "alpha", strings.Repeat("1", 32))
	workspaceDeskState(t, r.workspaces, "beta", strings.Repeat("2", 32))
	status, err := r.s.appPolicyStatus()
	g02Check(t, err)
	// Both projects define the same member names and fake identities.
	seen := map[string]bool{}
	for _, v := range status.Targets {
		if !v.Ready || !workspace.IsDeskTarget(v.Target) || seen[v.Target.InstanceID] {
			t.Fatalf("ambiguous or unready member: %+v", v)
		}
		seen[v.Target.InstanceID] = true
	}
	if len(seen) != 4 {
		t.Fatalf("manifest members missing from policy inventory: %+v", status.Targets)
	}

	target := workspace.DeskTarget(alpha, alpha.Members[0])
	if status.Policy.Effective(target).CreateDesk.Value != apppolicy.Block {
		t.Fatal("listing a member granted permission")
	}
	allowWorkspaceDesk(t, r, target)
	policy, err := loadAppPolicy(r.s.db)
	g02Check(t, err)
	if policy.Effective(target).CreateDesk.Value != apppolicy.Allow || policy.Effective(workspace.DeskTarget(alpha, alpha.Members[1])).CreateDesk.Value != apppolicy.Block {
		t.Fatal("grant did not stay with its member")
	}
	alpha.Generation = 2
	if policy.Effective(workspace.DeskTarget(alpha, alpha.Members[0])).CreateDesk.Value != apppolicy.Block {
		t.Fatal("replacement fleet inherited a grant")
	}
}

func TestUnreadableWorkspaceDoesNotBlockOtherShips(t *testing.T) {
	r, _ := workspaceDeskServer(t)
	_, _, err := r.s.register("fixture", registration("alpha", "desk-fixture", 18080))
	g02Check(t, err)
	s := workspaceDeskState(t, r.workspaces, "alpha", strings.Repeat("1", 32))
	g02Check(t, os.WriteFile(filepath.Join(r.workspaces.Root, "projects/alpha/state.json"), []byte("{"), 0600))
	status, err := r.s.appPolicyStatus()
	g02Check(t, err)
	if len(status.Targets) != 1 || status.Targets[0].Target.InstanceID != "alpha" {
		t.Fatalf("ordinary ship lost: %+v", status.Targets)
	}
	if r.s.appPolicyTarget(r.s.db, workspace.DeskTarget(s, s.Members[0])) == nil {
		t.Fatal("unreadable project accepted")
	}
}

func TestWorkspaceDeskCreationUsesExactMember(t *testing.T) {
	for _, scenario := range []string{"ok", "default-block", "stale-revision", "wrong-container", "stopped", "busy"} {
		t.Run(scenario, func(t *testing.T) {
			r, b := workspaceDeskServer(t)
			s := workspaceDeskState(t, r.workspaces, "alpha", strings.Repeat("1", 32))
			intent := workspaceDeskIntent(s, 1, 0)
			if scenario != "default-block" {
				intent.PolicyRevision = allowWorkspaceDesk(t, r, intent.Target)
			}
			switch scenario {
			case "stale-revision":
				s.Revision++
				saveWorkspaceDeskState(t, r.workspaces, s)
			case "wrong-container":
				intent.RuntimeID = s.Members[0].ContainerID
			case "stopped":
				s.Members[1].State = "stopped"
				saveWorkspaceDeskState(t, r.workspaces, s)
			case "busy":
				release, err := r.beginWorkspaceOperation("alpha")
				g02Check(t, err)
				defer release()
			}
			out := deskHTTPRequest(t, r, http.MethodPost, protocol.DeskOperationsPath, intent)
			if out.Code != 202 {
				t.Fatal(out.Code, out.Body.String())
			}
			receipt := deskWait(t, r, intent.ID)
			state := receipt.Steps[len(receipt.Steps)-1].State
			if scenario == "ok" {
				if state != "observed" || b.calls.Load() != 1 || len(b.opened) == 0 || b.opened[0].Member.Config.ID != s.Members[1].Config.ID {
					t.Fatal("member desk was not created once on the selected ship", state, b.calls.Load())
				}
			} else if state != "blocked" || b.calls.Load() != 0 {
				t.Fatal("unsafe desk effect", state, b.calls.Load())
			}
		})
	}
}

func TestWorkspaceOperationAdmissionIsPerProjectAndReleased(t *testing.T) {
	r, _ := workspaceDeskServer(t)
	alpha := workspaceDeskState(t, r.workspaces, "alpha", strings.Repeat("1", 32))
	beta := workspaceDeskState(t, r.workspaces, "beta", strings.Repeat("2", 32))
	open := func(s workspace.State) error {
		r.mu.Lock()
		defer r.mu.Unlock()
		_, err := r.openDesk(t.Context(), deskSelection(workspaceDeskIntent(s, 0, 0)))
		return err
	}
	release, err := r.workspaces.OperationGate("alpha")
	g02Check(t, err)
	if open(alpha) == nil {
		t.Fatal("desk opened during its project's operation")
	}
	g02Check(t, open(beta))
	release()
	g02Check(t, open(alpha))
	if len(r.workspaceBusy) != 0 {
		t.Fatal("admission leaked")
	}
}

func TestWorkspaceDeskDoesNotEnableShipRoutes(t *testing.T) {
	r, b := workspaceDeskServer(t)
	s := workspaceDeskState(t, r.workspaces, "alpha", strings.Repeat("1", 32))
	i := workspaceDeskIntent(s, 0, 0)
	selection := protocol.ShipRouteSelection{Target: i.Target.Ship(), RuntimeID: i.RuntimeID, ConfigRevision: i.ConfigRevision}
	out := deskHTTPRequest(t, r, http.MethodPost, protocol.ShipRoutesPath, selection)
	if out.Code != http.StatusBadRequest || len(b.opened) != 0 {
		t.Fatalf("unexpected workspace route admission: HTTP %d, opened %d", out.Code, len(b.opened))
	}
}

func TestWorkspaceDeskFeatureRequiresAdapter(t *testing.T) {
	r, _ := workspaceDeskServer(t)
	out := deskHTTPRequest(t, r, http.MethodGet, "/hello", nil)
	var hello protocol.Hello
	g02Check(t, json.Unmarshal(out.Body.Bytes(), &hello))
	if !slices.Contains(hello.Features, workspace.DeskFeature) {
		t.Fatal("desk support not advertised", hello.Features)
	}
}
