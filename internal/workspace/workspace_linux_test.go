//go:build linux

package workspace

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"golang.org/x/sys/unix"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"git.thechristophgroup.org/thelifeandtimes/omabit/internal/projectmanifest"
)

// This engine exercises the coordinator at the Docker boundary, including
// effects with lost replies. It never launches a real runtime or touches Docker.
type testEngine struct {
	mu                                         sync.Mutex
	containers                                 map[string]dockerContainer
	networkID, networkName                     string
	networkLabels                              map[string]string
	sequence, creates, activeProbes, maxProbes int
	lostCreate, oom                            string
	pill                                       projectmanifest.Artifact
}

func encoded(v any) string { b, _ := json.Marshal(v); return string(b) }
func flagValue(args []string, key string) string {
	for i, v := range args {
		if v == key && i+1 < len(args) {
			return args[i+1]
		}
	}
	return ""
}
func (e *testEngine) Run(ctx context.Context, args ...string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if len(args) < 2 {
		return "", errors.New("short command")
	}
	nextID := func() string { e.sequence++; return fmt.Sprintf("%064x", e.sequence) }
	switch args[0] + " " + args[1] {
	case "network ls":
		return e.networkID, nil
	case "network create":
		e.networkID, e.networkName = nextID(), args[len(args)-1]
		e.networkLabels = map[string]string{}
		for i, a := range args {
			if a == "--label" {
				k, v, _ := strings.Cut(args[i+1], "=")
				e.networkLabels[k] = v
			}
		}
		return e.networkID, nil
	case "network inspect":
		attachments := map[string]any{}
		for id, c := range e.containers {
			if c.HostConfig.NetworkMode == e.networkID && c.State.Running {
				attachments[id] = map[string]any{}
			}
		}
		return encoded([]any{map[string]any{"Id": e.networkID, "Name": e.networkName, "Driver": "bridge", "Labels": e.networkLabels, "Containers": attachments}}), nil
	case "network rm":
		e.networkID = ""
		return "", nil
	case "container ls":
		ids := []string{}
		filter := flagValue(args, "--filter")
		for id, c := range e.containers {
			if filter == "" || filter == "name=^"+c.Name+"$" {
				ids = append(ids, id)
			}
		}
		slices.Sort(ids)
		return strings.Join(ids, "\n"), nil
	case "container inspect":
		out := []dockerContainer{}
		for _, id := range args[2:] {
			c, ok := e.containers[id]
			if !ok {
				return "", os.ErrNotExist
			}
			out = append(out, c)
		}
		return encoded(out), nil
	case "container create":
		e.creates++
		c := dockerContainer{ID: nextID(), Name: "/" + flagValue(args, "--name")}
		c.Config.Labels = map[string]string{}
		c.Config.Entrypoint = []string{flagValue(args, "--entrypoint")}
		c.HostConfig.NetworkMode = flagValue(args, "--network")
		c.State.Status = "created"
		c.NetworkSettings.Ports = map[string][]struct{ HostIP, HostPort string }{}
		for i, a := range args {
			if a == "--label" {
				k, v, _ := strings.Cut(args[i+1], "=")
				c.Config.Labels[k] = v
			}
			if a == "--mount" {
				var mount struct {
					Type, Source, Destination string
					RW                        bool
				}
				mount.RW = true
				for _, part := range strings.Split(args[i+1], ",") {
					k, v, _ := strings.Cut(part, "=")
					switch k {
					case "type":
						mount.Type = v
					case "src":
						mount.Source = v
					case "dst", "destination":
						mount.Destination = v
					case "readonly":
						mount.RW = false
					}
				}
				c.Mounts = append(c.Mounts, mount)
			}
			if a == "--publish" {
				fields := strings.Split(args[i+1], ":")
				host := fields[1]
				if host == "" {
					n, _ := strconv.Atoi(strings.TrimSuffix(fields[2], "/tcp"))
					host = strconv.Itoa(n + 10000)
				}
				c.NetworkSettings.Ports[fields[2]] = []struct{ HostIP, HostPort string }{{"127.0.0.1", host}}
			}
			if strings.HasPrefix(a, "sha256:") {
				c.Image = a
				c.Config.Cmd = slices.Clone(args[i+1:])
				break
			}
		}
		e.containers[c.ID] = c
		if c.Config.Labels[label+".role"] == e.lostCreate {
			e.lostCreate = ""
			return "", errors.New("create response lost after effect")
		}
		return c.ID, nil
	case "container start":
		c, ok := e.containers[args[2]]
		if !ok {
			return "", os.ErrNotExist
		}
		c.State.Running = true
		c.State.Status = "running"
		if !strings.HasSuffix(c.Name, "-anchor") || strings.HasSuffix(c.Name, "-member-anchor") {
			for _, mount := range c.Mounts {
				if mount.Destination == "/urbit" {
					pier := filepath.Join(mount.Source, filepath.Base(c.Config.Cmd[len(c.Config.Cmd)-1]))
					if err := fakePier(pier); err != nil {
						return "", err
					}
					if c.Config.Labels[label+".role"] == e.oom {
						c.State.Running = false
						c.State.Status = "exited"
						c.State.ExitCode = 137
						c.State.OOMKilled = true
						if err := os.WriteFile(filepath.Join(pier, ".vere.lock"), []byte("1\n"), 0600); err != nil {
							return "", err
						}
					}
				}
			}
		}
		e.containers[c.ID] = c
		return c.ID, nil
	case "container kill", "container stop":
		id := args[len(args)-1]
		c, ok := e.containers[id]
		if !ok {
			return "", os.ErrNotExist
		}
		c.State.Running = false
		c.State.Status = "exited"
		e.containers[id] = c
		return id, nil
	case "container rm":
		id := args[len(args)-1]
		if e.containers[id].State.Running {
			return "", errors.New("still running")
		}
		delete(e.containers, id)
		return id, nil
	case "container stats":
		var out []string
		for _, id := range args[6:] {
			if _, ok := e.containers[id]; ok {
				out = append(out, encoded(map[string]string{"ID": id, "MemUsage": "1GiB / 4GiB", "CPUPerc": "125%"}))
			}
		}
		return strings.Join(out, "\n"), nil
	}
	return "", fmt.Errorf("unexpected test command: %v", args)
}
func (e *testEngine) ResolveRuntime(context.Context, projectmanifest.Runtime) (string, error) {
	return "sha256:" + strings.Repeat("a", 64), nil
}
func (e *testEngine) DefaultPill(context.Context) (projectmanifest.Artifact, error) {
	return e.pill, nil
}
func (e *testEngine) Probe(ctx context.Context, _ uint16, _ string) error {
	e.mu.Lock()
	e.activeProbes++
	e.maxProbes = max(e.maxProbes, e.activeProbes)
	e.mu.Unlock()
	defer func() { e.mu.Lock(); e.activeProbes--; e.mu.Unlock() }()
	select {
	case <-time.After(15 * time.Millisecond):
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
func fakePier(path string) error {
	for _, part := range []string{".urb/chk", ".urb/log"} {
		if err := os.MkdirAll(filepath.Join(path, part), 0700); err != nil {
			return err
		}
	}
	return os.WriteFile(filepath.Join(path, ".urb/chk/image.bin"), []byte("test stopped snapshot"), 0600)
}

func fixture(t *testing.T) (*Manager, *testEngine, projectmanifest.Manifest) {
	t.Helper()
	root := t.TempDir()
	e := &testEngine{containers: map[string]dockerContainer{}}
	path := filepath.Join(root, "recommended.pill")
	if err := os.WriteFile(path, []byte("pill"), 0600); err != nil {
		t.Fatal(err)
	}
	e.pill = projectmanifest.Artifact{Source: path, SHA256: "797dfe33c84f4f20e069caf188ad77d7a4943a0b316ba2382ffb003e646d91a1d", Bytes: 4}
	// Compute the fixture hash through the same ordinary SHA256 primitive.
	e.pill.SHA256 = fmt.Sprintf("%x", sha256.Sum256([]byte("pill")))
	m, err := Open(filepath.Join(root, "workspaces"), "runner-fixture", func(context.Context) (Engine, error) { return e, nil })
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(m.Close)
	manifest := projectmanifest.Example("sample")
	manifest.Ships = manifest.Ships[:3]
	for i := range manifest.Ships {
		manifest.Ships[i].HTTPPort = 0
	}
	return m, e, manifest
}

func submit(t *testing.T, m *Manager, r Request) State {
	t.Helper()
	if s, err := m.Read(r.Project); err == nil {
		r.ExpectedRevision = s.Revision
	}
	if r.RequestID == "" {
		r.RequestID = "op-" + randomID()
	}
	if _, err := m.Submit("operator", r); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		m.mu.Lock()
		active := m.active[r.Project]
		m.mu.Unlock()
		if !active {
			s, err := m.Read(r.Project)
			if err != nil {
				t.Fatal(err)
			}
			return s
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("operation did not settle")
	return State{}
}
func success(t *testing.T, s State) {
	t.Helper()
	if s.Operation.Status != "succeeded" {
		t.Fatalf("%s: %s", s.Operation.Phase, s.Operation.Error)
	}
}

func TestWorkspaceParallelLifecycleCheckpointAndExplicitCleanup(t *testing.T) {
	m, e, manifest := fixture(t)
	s := submit(t, m, Request{Project: manifest.Project, Action: "up", Manifest: &manifest})
	success(t, s)
	if e.maxProbes < 2 {
		t.Fatal("starts were serialized")
	}
	o, err := m.Observe(context.Background(), manifest.Project)
	if err != nil {
		t.Fatal(err)
	}
	if o.Usage.MemoryBytes == nil {
		t.Fatalf("unknown usage: %+v", o)
	}
	s = submit(t, m, Request{Project: manifest.Project, Action: "checkpoint-save", Checkpoint: "ready", Stop: true, Metadata: map[string]string{"commit": "fixture"}})
	success(t, s)
	old := s.WorkingDirectory
	cp := s.Checkpoints[0]
	if len(cp.Hashes) != 3 {
		t.Fatal("incomplete checkpoint")
	}
	s = submit(t, m, Request{Project: manifest.Project, Action: "checkpoint-restore", Checkpoint: "ready"})
	success(t, s)
	if s.WorkingDirectory == old || s.BasedOn != "ready" {
		t.Fatal("restore did not select a new working copy")
	}
	if _, err := os.Stat(old); err != nil {
		t.Fatal("old working copy was destroyed")
	}
	s = submit(t, m, Request{Project: manifest.Project, Action: "up"})
	success(t, s)
	s = submit(t, m, Request{Project: manifest.Project, Action: "dispose", Stop: true})
	success(t, s)
	if len(s.Checkpoints) != 1 || s.WorkingDirectory != "" {
		t.Fatal("dispose removed saved checkpoint or retained working selection")
	}
	s = submit(t, m, Request{Project: manifest.Project, Action: "checkpoint-restore", Checkpoint: "ready"})
	success(t, s)
	s = submit(t, m, Request{Project: manifest.Project, Action: "delete", Stop: true, Acknowledged: true})
	success(t, s)
	if !s.Deleted || len(e.containers) != 0 || e.networkID != "" {
		t.Fatal("cleanup incomplete")
	}
}

func TestWorkspaceLostCreateAndOOMHaveExplicitRecovery(t *testing.T) {
	for _, fault := range []string{"lost-create", "oom"} {
		t.Run(fault, func(t *testing.T) {
			m, e, manifest := fixture(t)
			if fault == "lost-create" {
				e.lostCreate = "zod"
			} else {
				e.oom = "zod"
			}
			s := submit(t, m, Request{Project: manifest.Project, Action: "up", Manifest: &manifest})
			if s.Operation.Status != "failed" || !s.RecoveryRequired {
				t.Fatal("failed start not retained")
			}
			if _, err := m.Submit("operator", Request{Project: manifest.Project, Action: "up", RequestID: "retry", ExpectedRevision: s.Revision}); err == nil {
				t.Fatal("replayed an uncertain launch")
			}
			s = submit(t, m, Request{Project: manifest.Project, Action: "stop"})
			success(t, s)
			if !s.RecoveryRequired {
				t.Fatal("stop implicitly cleared recovery")
			}
			s = submit(t, m, Request{Project: manifest.Project, Action: "reconcile", Acknowledged: true})
			success(t, s)
			if s.RecoveryRequired {
				t.Fatal("explicit recovery did not clear")
			}
			e.oom = ""
			s = submit(t, m, Request{Project: manifest.Project, Action: "up"})
			success(t, s)
		})
	}
}

func TestWorkspaceReceiptCommitPointAndRevision(t *testing.T) {
	m, e, manifest := fixture(t)
	req := Request{Project: manifest.Project, Action: "apply", RequestID: "apply-once", Manifest: &manifest}
	s := submit(t, m, req)
	success(t, s)
	if err := os.Remove(filepath.Join(m.projectDir(manifest.Project), "operations", req.RequestID+".json")); err != nil {
		t.Fatal(err)
	}
	before := e.creates
	replayed, err := m.Submit("operator", req)
	if err != nil || replayed.Operation.Status != "succeeded" || e.creates != before {
		t.Fatalf("lost receipt replay: %v %+v", err, replayed.Operation)
	}
	if _, err = m.Submit("other-actor", req); err == nil {
		t.Fatal("actor mismatch accepted")
	}
	if _, err = m.Submit("operator", Request{Project: manifest.Project, Action: "stop", RequestID: "stale", ExpectedRevision: 0}); err == nil {
		t.Fatal("stale revision accepted")
	}
}

func TestWorkspacePublicationRecoveredWithoutReplayingOperation(t *testing.T) {
	m, e, manifest := fixture(t)
	s := submit(t, m, Request{Project: manifest.Project, Action: "up", Manifest: &manifest})
	success(t, s)
	s = submit(t, m, Request{Project: manifest.Project, Action: "checkpoint-save", Checkpoint: "ready", Stop: true})
	success(t, s)
	cp := clone(s.Checkpoints[0])
	s.Checkpoints = nil
	stage := filepath.Join(m.projectDir(manifest.Project), "staging", "interrupted-save")
	s.Publication = &Publication{Kind: "checkpoint", Source: stage, Destination: cp.Directory, Checkpoint: &cp, Hashes: cp.Hashes}
	s.Operation.Status = "running"
	s.Operation.Phase = "publishing-checkpoint"
	if err := m.save(&s); err != nil {
		t.Fatal(err)
	}
	m.Close()
	reopened, err := Open(m.Root, m.RunnerID, m.Engine)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	s, err = reopened.Read(manifest.Project)
	if err != nil {
		t.Fatal(err)
	}
	if s.Operation.Status != "interrupted" || !s.RecoveryRequired {
		t.Fatal("restart lost interrupted intent")
	}
	creates := e.creates
	s = submit(t, reopened, Request{Project: manifest.Project, Action: "reconcile", Acknowledged: true})
	success(t, s)
	if len(s.Checkpoints) != 1 || s.Publication != nil || e.creates != creates {
		t.Fatal("recovery repeated effects or lost completed checkpoint")
	}
}

func TestWorkspacePrivatePortRejectsForeignOrDuplicateInventory(t *testing.T) {
	pier := t.TempDir()
	for _, tc := range []struct {
		data string
		ok   bool
	}{{"8080 insecure public\n12322 insecure loopback\n", true}, {"8081 insecure public\n12322 insecure loopback\n", false}, {"8080 insecure public\n12322 insecure loopback\n12323 insecure loopback\n", false}, {"12322 loopback private\n", false}} {
		if err := os.WriteFile(filepath.Join(pier, ".http.ports"), []byte(tc.data), 0600); err != nil {
			t.Fatal(err)
		}
		port, err := privatePort(pier, 8080)
		if (err == nil) != tc.ok || tc.ok && port != 12322 {
			t.Fatalf("%q: %d %v", tc.data, port, err)
		}
	}
}

func TestWorkspaceBudgetsAreAdvisoryAndCleanupPreservesReferencedArtifacts(t *testing.T) {
	m, e, manifest := fixture(t)
	s := submit(t, m, Request{Project: manifest.Project, Action: "up", Manifest: &manifest})
	success(t, s)
	ids := []string{}
	for _, member := range s.Members {
		ids = append(ids, member.ContainerID)
	}
	s = submit(t, m, Request{Project: manifest.Project, Action: "budget", Budgets: &projectmanifest.Budget{MemoryGiB: .1, CPUCores: .1, DiskGiB: .000001}})
	success(t, s)
	observed, err := m.Observe(context.Background(), manifest.Project)
	if err != nil {
		t.Fatal(err)
	}
	if len(observed.Alerts) < 3 {
		t.Fatalf("missing advisory alerts: %+v", observed.Alerts)
	}
	for i, member := range s.Members {
		if member.ContainerID != ids[i] || !e.containers[ids[i]].State.Running {
			t.Fatal("budget edited/killed a runtime")
		}
	}
	rows, err := m.Artifacts()
	if err != nil || len(rows) != 1 || len(rows[0].Projects) != 1 {
		t.Fatalf("artifact references: %+v %v", rows, err)
	}
	sha := rows[0].SHA256
	s = submit(t, m, Request{Project: manifest.Project, Action: "artifact-prune", Artifacts: []string{sha}, Acknowledged: true})
	if s.Operation.Status != "failed" || s.RecoveryRequired {
		t.Fatal("pre-effect refusal quarantined a running project")
	}
	s = submit(t, m, Request{Project: manifest.Project, Action: "delete", Stop: true, Acknowledged: true})
	success(t, s)
	rows, err = m.Artifacts()
	if err != nil || len(rows) != 1 || len(rows[0].Projects) != 0 {
		t.Fatalf("deleted project pinned content: %+v %v", rows, err)
	}
	s = submit(t, m, Request{Project: manifest.Project, Action: "artifact-prune", Artifacts: []string{sha}, Acknowledged: true})
	success(t, s)
	rows, err = m.Artifacts()
	if err != nil || len(rows) != 0 {
		t.Fatal("explicit artifact cleanup incomplete", err)
	}
}

func TestWorkspaceRejectedPillRegistrationCannotCorruptManifest(t *testing.T) {
	m, _, manifest := fixture(t)
	s := submit(t, m, Request{Project: manifest.Project, Action: "up", Manifest: &manifest})
	success(t, s)
	before := clone(s.Manifest)
	pill := s.Pills["recommended"]
	pill.Kind = "not-a-pill-format"
	s = submit(t, m, Request{Project: manifest.Project, Action: "pill-register", Name: "broken", Pill: &pill})
	if s.Operation.Status != "failed" || s.RecoveryRequired || hash(s.Manifest) != hash(before) {
		t.Fatal("invalid registration changed the durable configuration")
	}
	if _, err := s.Manifest.Resolve(nil); err != nil {
		t.Fatal(err)
	}
	s = submit(t, m, Request{Project: manifest.Project, Action: "stop"})
	success(t, s)
}

func TestWorkspaceRestartPreservesOverridesAndAnchorMemberName(t *testing.T) {
	m, _, manifest := fixture(t)
	manifest.Ships[0].ID = "anchor"
	loom := uint8(34)
	s := submit(t, m, Request{Project: manifest.Project, Action: "up", Manifest: &manifest, Overrides: map[string]projectmanifest.Settings{"anchor": {Loom: &loom}}})
	success(t, s)
	success(t, submit(t, m, Request{Project: manifest.Project, Action: "stop"}))
	s = submit(t, m, Request{Project: manifest.Project, Action: "up"})
	success(t, s)
	if s.Members[0].Config.Loom != 34 {
		t.Fatal("restart discarded the working override")
	}
}

func TestWorkspaceCleanupRefusesNativeWriter(t *testing.T) {
	m, e, manifest := fixture(t)
	s := submit(t, m, Request{Project: manifest.Project, Action: "apply", Manifest: &manifest})
	success(t, s)
	path := s.Members[0].Pier
	if err := fakePier(path); err != nil {
		t.Fatal(err)
	}
	f, err := os.OpenFile(filepath.Join(path, ".vere.lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := unix.FcntlFlock(f.Fd(), unix.F_OFD_SETLK, &unix.Flock_t{Type: unix.F_WRLCK, Len: 1}); err != nil {
		t.Fatal(err)
	}
	if err := m.purge(context.Background(), e, &s, s.WorkingDirectory); err == nil {
		t.Fatal("deleted a native writer's pier")
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatal("pier changed after refusal")
	}
}

func TestWorkspaceCloneCopiesStoppedSameIdentityAndPreservesSource(t *testing.T) {
	m, _, manifest := fixture(t)
	s := submit(t, m, Request{Project: manifest.Project, Action: "up", Manifest: &manifest})
	success(t, s)
	success(t, submit(t, m, Request{Project: manifest.Project, Action: "stop"}))
	source := s.Members[0].Pier
	copyManifest := projectmanifest.Example("copy")
	copyManifest.Ships = copyManifest.Ships[:1]
	copyManifest.Ships[0].ID = "copied-zod"
	target := submit(t, m, Request{Project: "copy", Action: "apply", Manifest: &copyManifest})
	success(t, target)
	copied := submit(t, m, Request{Project: "copy", Action: "member-clone", Members: []string{"copied-zod"}, SourceProject: manifest.Project, SourceMember: s.Members[0].Config.ID, Acknowledged: true})
	success(t, copied)
	if !copied.Members[0].Initialized || copied.Members[0].Pier == source {
		t.Fatal("clone did not publish a separate initialized copy")
	}
	before, err := os.ReadFile(filepath.Join(source, ".urb/chk/image.bin"))
	if err != nil {
		t.Fatal(err)
	}
	after, err := os.ReadFile(filepath.Join(copied.Members[0].Pier, ".urb/chk/image.bin"))
	if err != nil || string(before) != string(after) {
		t.Fatal("clone changed source contents", err)
	}
}

// The Lens sink returns an attachment, not a file written by Urbit. Exercise
// its streamed-content boundary, including an unexpected response after output.
type pillEngine struct {
	*testEngine
	badResponse bool
}

func (e *pillEngine) Run(ctx context.Context, args ...string) (string, error) {
	if len(args) < 2 || args[0] != "container" || args[1] != "exec" {
		return e.testEngine.Run(ctx, args...)
	}
	output := flagValue(args, "--output")
	if output == "" {
		raw := []byte(`{"exists":true,"revision":7,"clay_hash":"fixture-hash"}`)
		slices.Reverse(raw)
		return encoded(fmt.Sprintf("0x%x", raw)), nil
	}
	e.mu.Lock()
	c := e.containers[args[2]]
	e.mu.Unlock()
	for _, mount := range c.Mounts {
		if mount.Destination != "/urbit" {
			continue
		}
		path := filepath.Join(mount.Source, strings.TrimPrefix(output, "/urbit/"))
		st, err := os.Stat(path)
		if err != nil || st.Mode().Perm() != 0600 {
			return "", errors.New("download must have an exclusively reserved private output")
		}
		if err = os.WriteFile(path, []byte("generated pill attachment"), 0664); err != nil {
			return "", err
		}
		if e.badResponse {
			return "200\napplication/json\n25\n", nil
		}
		return "200\napplication/octet-stream\n25\n", nil
	}
	return "", errors.New("missing producer mount")
}

func TestWorkspacePillAttachmentPrivacyAndValidation(t *testing.T) {
	for _, bad := range []bool{false, true} {
		t.Run(fmt.Sprint(bad), func(t *testing.T) {
			m, e, manifest := fixture(t)
			m.Engine = func(context.Context) (Engine, error) { return &pillEngine{e, bad}, nil }
			s := submit(t, m, Request{Project: manifest.Project, Action: "up", Manifest: &manifest})
			success(t, s)
			member := s.Members[0]
			if err := os.WriteFile(filepath.Join(member.Pier, ".http.ports"), []byte(fmt.Sprintf("%d insecure public\n12321 insecure loopback\n", member.Config.InternalHTTPPort)), 0600); err != nil {
				t.Fatal(err)
			}
			s = submit(t, m, Request{Project: manifest.Project, Action: "pill-build", Members: []string{member.Config.ID}, Name: "prepared"})
			if bad {
				if s.Operation.Status != "failed" || s.Pills["prepared"].SHA256 != "" {
					t.Fatal("unexpected response published as a pill")
				}
				return
			}
			success(t, s)
			pill := s.Pills["prepared"]
			if pill.Kind != "brass" || pill.Provenance["desk.base.revision"] != "7" || pill.SHA256 != fmt.Sprintf("%x", sha256.Sum256([]byte("generated pill attachment"))) {
				t.Fatalf("incorrect pill provenance: %+v", pill)
			}
			f, _, err := m.OpenArtifact(pill.SHA256)
			if err != nil {
				t.Fatal(err)
			}
			f.Close()
		})
	}
}

func TestWorkspaceUncommittedCompletionRequiresRecoveryWithoutRestart(t *testing.T) {
	m, _, manifest := fixture(t)
	s := submit(t, m, Request{Project: manifest.Project, Action: "up", Manifest: &manifest})
	success(t, s)
	// Recreate the last durable intent after a worker's final state write fails.
	s.Operation.Status = "running"
	s.Operation.Phase = "starting-members"
	s.Operation.FinishedAt = nil
	if err := m.save(&s); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Submit("operator", Request{Project: manifest.Project, Action: "up", RequestID: "unsafe-retry", ExpectedRevision: s.Revision}); err == nil {
		t.Fatal("uncommitted effects admitted a new start")
	}
	saved, err := m.Read(manifest.Project)
	if err != nil || !saved.RecoveryRequired || saved.Operation.Status != "interrupted" {
		t.Fatalf("uncertainty was not retained: %+v %v", saved, err)
	}
	s = submit(t, m, Request{Project: manifest.Project, Action: "stop"})
	success(t, s)
	if !s.RecoveryRequired {
		t.Fatal("Stop erased uncertainty")
	}
	s = submit(t, m, Request{Project: manifest.Project, Action: "reconcile", Acknowledged: true})
	success(t, s)
	if s.RecoveryRequired {
		t.Fatal("explicit reconciliation did not settle")
	}
}
