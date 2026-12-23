package workspace

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"time"

	"git.thechristophgroup.org/thelifeandtimes/omabit/internal/projectmanifest"
	"golang.org/x/sys/unix"
)

type Manager struct {
	Root, RunnerID string
	Engine         func(context.Context) (Engine, error)
	OperationGate  func(project string) (func(), error)
	mu             sync.Mutex
	active         map[string]bool
	pruning        bool
	uploads        int
	wg             sync.WaitGroup
	ctx            context.Context
	cancel         context.CancelFunc
}

func Open(root, runner string, engine func(context.Context) (Engine, error)) (*Manager, error) {
	if !filepath.IsAbs(root) || runner == "" {
		return nil, errors.New("workspace requires absolute private storage and runner identity")
	}
	if err := privateDir(root); err != nil {
		return nil, err
	}
	for _, name := range []string{"projects", "artifacts"} {
		if err := privateDir(filepath.Join(root, name)); err != nil {
			return nil, err
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	m := &Manager{Root: root, RunnerID: runner, Engine: engine, active: map[string]bool{}, ctx: ctx, cancel: cancel}
	// Reopening records interruption but never replays runtime effects.
	states, err := m.List()
	if err != nil {
		cancel()
		return nil, err
	}
	for _, s := range states {
		if s.Operation != nil && (s.Operation.Status == "running" || s.Operation.Status == "queued") {
			s.RecoveryRequired = true
			s.Operation.Status = "interrupted"
			s.Operation.Error = "runner stopped; inspect and reconcile before retrying"
			now := time.Now().UTC()
			s.Operation.FinishedAt = &now
			if err = m.save(&s); err != nil {
				cancel()
				return nil, err
			}
		}
	}
	return m, nil
}

func (m *Manager) Close() { m.cancel(); m.wg.Wait() }

func privateDir(path string) error {
	if err := os.Mkdir(path, 0700); err != nil && !errors.Is(err, os.ErrExist) {
		return err
	}
	s, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !s.IsDir() || s.Mode().Perm()&0077 != 0 {
		return errors.New("workspace storage must be an owner-private physical directory")
	}
	return ownedFile(s)
}

func atomicJSON(path string, v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	if len(b)+1 > 16<<20 {
		return errors.New("workspace record exceeds limit; remove unneeded metadata or checkpoints explicitly")
	}
	b = append(b, '\n')
	f, err := os.CreateTemp(filepath.Dir(path), ".write-")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err = f.Write(b); err == nil {
		err = f.Sync()
	}
	err = errors.Join(err, f.Close())
	if err != nil {
		return err
	}
	if err = os.Rename(f.Name(), path); err != nil {
		return err
	}
	d, err := os.Open(filepath.Dir(path))
	if err != nil {
		return err
	}
	defer d.Close()
	return d.Sync()
}

func readJSON(path string, v any) error {
	f, err := openPrivateFile(path)
	if err != nil {
		return err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, 16<<20+1))
	if err != nil {
		return err
	}
	if len(b) > 16<<20 {
		return errors.New("workspace record exceeds limit")
	}
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	if err = d.Decode(v); err != nil {
		return err
	}
	if d.Decode(new(any)) != io.EOF {
		return errors.New("invalid trailing workspace data")
	}
	return nil
}

func (m *Manager) projectDir(name string) string { return filepath.Join(m.Root, "projects", name) }
func (m *Manager) Read(name string) (State, error) {
	var s State
	if !projectmanifest.Name.MatchString(name) {
		return s, errors.New("invalid project name")
	}
	if err := readJSON(filepath.Join(m.projectDir(name), "state.json"), &s); err != nil {
		return s, err
	}
	if s.Format != Format || s.RunnerID != m.RunnerID || s.Manifest.Project != name || len(s.ID) != 32 {
		return State{}, errors.New("incompatible or mismatched project state")
	}
	if err := m.validatePaths(s); err != nil {
		return State{}, err
	}
	return s, nil
}
func (m *Manager) List() ([]State, error) {
	out := []State{}
	entries, err := os.ReadDir(filepath.Join(m.Root, "projects"))
	if err != nil {
		return nil, err
	}
	for _, e := range entries {
		if e.IsDir() && strings.HasPrefix(e.Name(), ".create-") {
			continue
		}
		if !e.IsDir() || !projectmanifest.Name.MatchString(e.Name()) {
			return nil, errors.New("unexpected workspace storage entry")
		}
		s, err := m.Read(e.Name())
		if err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, nil
}
func (m *Manager) save(s *State) error {
	s.UpdatedAt = time.Now().UTC()
	if err := atomicJSON(filepath.Join(m.projectDir(s.Manifest.Project), "state.json"), s); err != nil {
		return err
	}
	if s.Operation != nil {
		return atomicJSON(filepath.Join(m.projectDir(s.Manifest.Project), "operations", s.Operation.ID+".json"), s.Operation)
	}
	return nil
}

func randomID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b[:])
}
func hash(v any) string { b, _ := json.Marshal(v); return fmt.Sprintf("%x", sha256.Sum256(b)) }

func (m *Manager) Operation(project, id string) (Operation, error) {
	var op Operation
	if !projectmanifest.Name.MatchString(project) || !projectmanifest.Name.MatchString(id) {
		return op, errors.New("invalid operation selection")
	}
	// state.json is the commit point. Its receipt wins if the process stopped
	// before publishing the separate historical receipt file.
	s, err := m.Read(project)
	if err != nil {
		return op, err
	}
	if s.Operation != nil && s.Operation.ID == id {
		return *s.Operation, nil
	}
	err = readJSON(filepath.Join(m.projectDir(project), "operations", id+".json"), &op)
	return op, err
}

func (m *Manager) Submit(actor string, req Request) (State, error) {
	if actor == "" || !projectmanifest.Name.MatchString(req.Project) || !projectmanifest.Name.MatchString(req.RequestID) || !slices.Contains([]string{"apply", "up", "budget", "stop", "reconcile", "checkpoint-save", "checkpoint-restore", "checkpoint-delete", "dispose", "delete", "member-import", "member-clone", "pill-register", "pill-build", "pill-delete", "discard-staging", "artifact-prune"}, req.Action) {
		return State{}, errors.New("invalid workspace action, project or request ID")
	}
	if req.Parallel < 0 || req.Parallel > 256 {
		return State{}, errors.New("parallel must be 1–256 or omitted")
	}
	if req.Manifest != nil {
		if req.Manifest.Project != req.Project {
			return State{}, errors.New("manifest project does not match target")
		}
		if _, err := req.Manifest.Resolve(req.Overrides); err != nil {
			return State{}, err
		}
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.ctx.Err() != nil {
		return State{}, errors.New("workspace manager is closing")
	}
	if m.pruning {
		return State{}, errors.New("explicit artifact cleanup is running")
	}
	if req.Action == "artifact-prune" && (len(m.active) > 0 || m.uploads > 0) {
		return State{}, errors.New("artifact cleanup requires idle project operations and uploads")
	}
	release := func() {}
	handedOff := false
	if m.OperationGate != nil {
		var err error
		release, err = m.OperationGate(req.Project)
		if err != nil {
			return State{}, err
		}
	}
	defer func() {
		if !handedOff {
			release()
		}
	}()
	s, err := m.Read(req.Project)
	if errors.Is(err, os.ErrNotExist) && (req.Action == "apply" || req.Action == "up") && req.Manifest != nil && req.ExpectedRevision == 0 {
		dir := m.projectDir(req.Project)
		// Publish the initial metadata directory atomically. A process crash
		// cannot leave a named project with no readable state record.
		stage, createErr := os.MkdirTemp(filepath.Join(m.Root, "projects"), ".create-")
		if createErr != nil {
			return s, createErr
		}
		defer os.RemoveAll(stage)
		for _, part := range []string{"operations", "working", "checkpoints", "staging"} {
			if err = privateDir(filepath.Join(stage, part)); err != nil {
				return s, err
			}
		}
		s = State{Format: Format, RunnerID: m.RunnerID, ID: randomID(), Manifest: *req.Manifest, Pills: map[string]projectmanifest.Pill{}, Members: []Member{}, Checkpoints: []Checkpoint{}}
		s.UpdatedAt = time.Now().UTC()
		if err = atomicJSON(filepath.Join(stage, "state.json"), s); err == nil {
			err = unix.Renameat2(unix.AT_FDCWD, stage, unix.AT_FDCWD, dir, unix.RENAME_NOREPLACE)
		}
		if err == nil {
			err = syncDir(filepath.Dir(dir))
		}
	}
	if err != nil {
		return s, err
	}
	if prior, e := m.Operation(req.Project, req.RequestID); e == nil {
		if prior.Actor != actor || prior.Digest != hash(req) {
			return s, errors.New("request ID already belongs to different inputs or actor")
		}
		s.Operation = &prior
		return s, nil
	} else if !errors.Is(e, os.ErrNotExist) {
		return s, e
	}
	if m.active[req.Project] {
		return s, errors.New("another project operation is running; inspect its receipt")
	}
	// A worker can finish its effects but fail to publish its final receipt
	// (for example, ENOSPC). Absence from active is not evidence of success.
	// Fence that project even before a runner restart discovers the old intent.
	if s.Operation != nil && (s.Operation.Status == "queued" || s.Operation.Status == "running") {
		s.RecoveryRequired = true
		s.Operation.Status = "interrupted"
		s.Operation.Error = "operation's final result was not committed; inspect and reconcile before retrying"
		now := time.Now().UTC()
		s.Operation.FinishedAt = &now
		if err = m.save(&s); err != nil {
			return s, err
		}
	}
	if s.Revision != req.ExpectedRevision {
		return s, errors.New("project revision changed; read current state")
	}
	if s.Deleted && req.Action != "artifact-prune" {
		return s, errors.New("project was deleted; use a new project name")
	}
	if (s.RecoveryRequired || s.Operation != nil && s.Operation.Status == "interrupted") && !slices.Contains([]string{"reconcile", "stop", "dispose", "delete", "discard-staging", "artifact-prune"}, req.Action) {
		return s, errors.New("interrupted operation requires observation/reconcile or Stop")
	}
	if req.Action == "delete" && !req.Acknowledged {
		return s, errors.New("project deletion includes saved checkpoints and pills; acknowledge explicitly")
	}
	// Flush the old commit-point receipt before a new state record supersedes
	// it, including recovery from a previously interrupted history-file write.
	if s.Operation != nil {
		if err = atomicJSON(filepath.Join(m.projectDir(req.Project), "operations", s.Operation.ID+".json"), s.Operation); err != nil {
			return s, err
		}
	}
	s.Revision++
	s.Operation = &Operation{ID: req.RequestID, Actor: actor, Request: req, Digest: hash(req), Status: "queued", Phase: "accepted", StartedAt: time.Now().UTC()}
	if err = m.save(&s); err != nil {
		return s, err
	}
	// The response and worker must not share mutable maps/pointers: callers may
	// serialize the accepted receipt while the worker persists its next phase.
	raw, _ := json.Marshal(s)
	var worker State
	if err = json.Unmarshal(raw, &worker); err != nil {
		return s, err
	}
	m.active[req.Project] = true
	if req.Action == "artifact-prune" {
		m.pruning = true
	}
	m.wg.Add(1)
	go func(s State) {
		defer m.wg.Done()
		defer release()
		defer func() {
			m.mu.Lock()
			delete(m.active, req.Project)
			if req.Action == "artifact-prune" {
				m.pruning = false
			}
			m.mu.Unlock()
		}()
		m.execute(&s)
	}(worker)
	handedOff = true
	return s, nil
}

func (m *Manager) phase(s *State, phase string) error {
	s.Operation.Status = "running"
	s.Operation.Phase = phase
	return m.save(s)
}

func (m *Manager) Blob(a projectmanifest.Artifact) (string, error) {
	if err := a.Validate(true); err != nil {
		return "", err
	}
	p := filepath.Join(m.Root, "artifacts", a.SHA256)
	f, err := openPrivateFile(p)
	if err != nil {
		return "", err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || st.Size() != a.Bytes {
		return "", errors.New("artifact byte count changed")
	}
	h := sha256.New()
	if _, err = io.Copy(h, f); err != nil || hex.EncodeToString(h.Sum(nil)) != a.SHA256 {
		return "", errors.New("artifact content changed")
	}
	return p, nil
}

func (m *Manager) PutArtifact(ctx context.Context, a projectmanifest.Artifact, reader io.Reader) error {
	m.mu.Lock()
	if m.pruning {
		m.mu.Unlock()
		return errors.New("explicit artifact cleanup is running")
	}
	m.uploads++
	m.mu.Unlock()
	defer func() { m.mu.Lock(); m.uploads--; m.mu.Unlock() }()
	if err := a.Validate(true); err != nil {
		return err
	}
	dir := filepath.Join(m.Root, "artifacts")
	f, err := os.CreateTemp(dir, ".upload-")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(f, h), io.LimitReader(&contextReader{ctx, reader}, a.Bytes+1))
	if err == nil && (n != a.Bytes || hex.EncodeToString(h.Sum(nil)) != a.SHA256) {
		err = errors.New("artifact hash or size mismatch")
	}
	if err == nil {
		err = f.Chmod(0500)
	}
	if err == nil {
		err = f.Sync()
	}
	err = errors.Join(err, f.Close())
	if err != nil {
		return err
	}
	destination := filepath.Join(dir, a.SHA256)
	if err = os.Link(f.Name(), destination); err != nil && !errors.Is(err, os.ErrExist) {
		return err
	}
	// Revalidate an existing same-hash object instead of silently trusting it.
	stored, err := openPrivateFile(destination)
	if err != nil {
		return err
	}
	defer stored.Close()
	h.Reset()
	n, err = io.Copy(h, &contextReader{ctx, stored})
	if err != nil || n != a.Bytes || hex.EncodeToString(h.Sum(nil)) != a.SHA256 {
		return errors.New("stored artifact verification failed")
	}
	d, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer d.Close()
	return d.Sync()
}

type contextReader struct {
	ctx context.Context
	r   io.Reader
}

func (r *contextReader) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.r.Read(p)
}

func sameFleet(a, b []Member) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if !reflect.DeepEqual(a[i].Config, b[i].Config) {
			return false
		}
	}
	return true
}
