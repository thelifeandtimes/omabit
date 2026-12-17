//go:build linux

package workspace

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"git.thechristophgroup.org/thelifeandtimes/omabit/internal/deskwork"
	"git.thechristophgroup.org/thelifeandtimes/omabit/internal/piercopy"
	"git.thechristophgroup.org/thelifeandtimes/omabit/internal/projectmanifest"
)

func (m *Manager) artifactAction(ctx context.Context, e Engine, s *State) error {
	r := s.Operation.Request
	switch r.Action {
	case "artifact-prune":
		return m.pruneArtifacts(s)
	case "checkpoint-save":
		return m.saveCheckpoint(ctx, e, s)
	case "checkpoint-restore":
		return m.restoreCheckpoint(ctx, e, s)
	case "checkpoint-delete":
		for i, cp := range s.Checkpoints {
			if cp.Name == r.Checkpoint {
				if err := m.phase(s, "deleting-checkpoint"); err != nil {
					return err
				}
				if err := m.purge(ctx, e, s, cp.Directory); err != nil {
					return err
				}
				s.Checkpoints = append(s.Checkpoints[:i], s.Checkpoints[i+1:]...)
				return m.save(s)
			}
		}
		return errors.New("checkpoint not found")
	case "dispose", "delete":
		if r.Stop {
			if err := m.stop(ctx, e, s, nil); err != nil {
				return err
			}
		}
		if err := m.removeContainers(ctx, e, s); err != nil {
			return err
		}
		if err := m.phase(s, "disposing-working-fleet"); err != nil {
			return err
		}
		if err := m.purge(ctx, e, s, filepath.Join(m.projectDir(r.Project), "working")); err != nil {
			return err
		}
		if err := privateDir(filepath.Join(m.projectDir(r.Project), "working")); err != nil {
			return err
		}
		s.WorkingDirectory = ""
		s.BasedOn = ""
		s.Members = []Member{}
		s.Publication = nil
		s.RecoveryRequired = false
		if r.Action == "delete" {
			for _, part := range []string{"checkpoints", "staging"} {
				if err := m.purge(ctx, e, s, filepath.Join(m.projectDir(r.Project), part)); err != nil {
					return err
				}
			}
			s.Checkpoints = []Checkpoint{}
			s.Pills = map[string]projectmanifest.Pill{}
			s.Deleted = true
		}
		return m.save(s)
	case "discard-staging":
		if !projectmanifest.Name.MatchString(r.Name) || r.Name == s.Operation.ID {
			return errors.New("select an earlier staging operation")
		}
		prior, err := m.Operation(r.Project, r.Name)
		if err != nil {
			return err
		}
		if prior.Status == "running" || prior.Status == "queued" {
			return errors.New("staging operation is still active")
		}
		return m.purge(ctx, e, s, filepath.Join(m.projectDir(r.Project), "staging", r.Name))
	case "member-import", "member-clone":
		return m.importMember(ctx, e, s)
	case "pill-register":
		if !projectmanifest.Name.MatchString(r.Name) || r.Pill == nil {
			return errors.New("pill registration requires a name and artifact")
		}
		if _, err := m.Blob(r.Pill.Artifact); err != nil {
			return err
		}
		return m.registerPill(s, r.Name, *r.Pill)
	case "pill-build":
		return m.buildPill(ctx, e, s)
	case "pill-delete":
		if _, ok := s.Pills[r.Name]; !ok {
			return errors.New("pill not found")
		}
		for _, member := range s.Members {
			if member.Config.Pill == r.Name {
				return errors.New("pill is selected by the working fleet")
			}
		}
		manifest := clone(s.Manifest)
		delete(manifest.Pills, r.Name)
		if _, err := manifest.Resolve(nil); err != nil {
			return err
		}
		delete(s.Pills, r.Name)
		s.Manifest = manifest
		return m.save(s)
	}
	return errors.New("unknown artifact operation")
}

func (m *Manager) purge(ctx context.Context, e Engine, s *State, path string) error {
	base := m.projectDir(s.Manifest.Project)
	rel, err := filepath.Rel(base, path)
	if err != nil || rel == "." || strings.HasPrefix(rel, "..") || filepath.IsAbs(rel) {
		return errors.New("cleanup path escapes project storage")
	}
	if err = assertNoWriter(ctx, e, path); err != nil {
		return err
	}
	release, err := holdTreeLocks(path)
	if err != nil {
		return err
	}
	defer release()
	root, err := os.OpenRoot(base)
	if err != nil {
		return err
	}
	defer root.Close()
	return root.RemoveAll(rel)
}

func (m *Manager) copyPier(ctx context.Context, e Engine, s *State, source, dest, method string) (string, error) {
	if err := assertNoWriter(ctx, e, source); err != nil {
		return "", err
	}
	if err := checkStoppedPier(source, true); err != nil {
		return "", err
	}
	if err := privateDir(filepath.Dir(dest)); err != nil {
		return "", err
	}
	if err := os.Mkdir(dest, 0700); err != nil {
		return "", err
	}
	src, err := os.OpenRoot(source)
	if err != nil {
		return "", err
	}
	defer src.Close()
	dst, err := os.OpenRoot(dest)
	if err != nil {
		return "", err
	}
	defer dst.Close()
	result, err := piercopy.CopyWithMethod(ctx, src, dst, method, func(int, int64) error { return ctx.Err() }, func() error { return assertNoWriter(ctx, e, source) })
	return result.Digest, err
}

func (m *Manager) saveCheckpoint(ctx context.Context, e Engine, s *State) error {
	r := s.Operation.Request
	if !projectmanifest.Name.MatchString(r.Checkpoint) {
		return errors.New("checkpoint requires a name")
	}
	if slices.ContainsFunc(s.Checkpoints, func(c Checkpoint) bool { return c.Name == r.Checkpoint }) {
		return errors.New("checkpoint names are immutable; choose a new name")
	}
	if r.Stop {
		if err := m.stop(ctx, e, s, nil); err != nil {
			return err
		}
	}
	if err := m.removeContainers(ctx, e, s); err != nil {
		return err
	}
	for _, member := range s.Members {
		if !member.Initialized {
			return errors.New("checkpoint requires initialized members")
		}
	}
	stage := filepath.Join(m.projectDir(r.Project), "staging", r.RequestID)
	if err := os.Mkdir(stage, 0700); err != nil {
		return err
	}
	if err := m.phase(s, "copying-checkpoint"); err != nil {
		return err
	}
	plan, err := s.Manifest.Resolve(nil)
	if err != nil {
		return err
	}
	final := filepath.Join(m.projectDir(r.Project), "checkpoints", r.Checkpoint)
	cp := clone(Checkpoint{Name: r.Checkpoint, CreatedAt: time.Now().UTC(), OperationID: r.RequestID, From: s.BasedOn, Manifest: s.Manifest, Members: s.Members, Hashes: map[string]string{}, Metadata: r.Metadata, Directory: final, Pills: s.Pills})
	// Checkpoints capture the settings actually used, including operation
	// overrides, rather than resolving them again against later defaults.
	for i := range cp.Manifest.Ships {
		for _, member := range cp.Members {
			if cp.Manifest.Ships[i].ID == member.Config.ID {
				cp.Manifest.Ships[i].Settings = member.Config.SettingsValue()
			}
		}
	}
	for i := range cp.Members {
		member := &cp.Members[i]
		relative := filepath.Join(member.Config.ID, strings.TrimPrefix(member.Config.Ship, "~"))
		digest, err := m.copyPier(ctx, e, s, member.Pier, filepath.Join(stage, relative), plan.Workflow.CopyMethod)
		if err != nil {
			return err
		}
		cp.Hashes[member.Config.ID] = digest
		member.Pier = filepath.Join(final, relative)
		member.ContainerID = ""
		member.ContainerName = ""
		member.NativeSocket = ""
		member.State = "stopped"
	}
	if err = atomicJSON(filepath.Join(stage, "checkpoint.json"), cp); err != nil {
		return err
	}
	return m.publish(s, Publication{Kind: "checkpoint", Source: stage, Destination: final, Checkpoint: &cp, Hashes: cp.Hashes})
}

func (m *Manager) restoreCheckpoint(ctx context.Context, e Engine, s *State) error {
	r := s.Operation.Request
	var cp *Checkpoint
	for i := range s.Checkpoints {
		if s.Checkpoints[i].Name == r.Checkpoint {
			cp = &s.Checkpoints[i]
			break
		}
	}
	if cp == nil {
		return errors.New("checkpoint not found")
	}
	if r.Stop {
		if err := m.stop(ctx, e, s, nil); err != nil {
			return err
		}
	}
	if err := m.removeContainers(ctx, e, s); err != nil {
		return err
	}
	stage := filepath.Join(m.projectDir(r.Project), "staging", r.RequestID)
	if err := os.Mkdir(stage, 0700); err != nil {
		return err
	}
	if err := m.phase(s, "restoring-checkpoint"); err != nil {
		return err
	}
	plan, err := cp.Manifest.Resolve(r.Overrides)
	if err != nil {
		return err
	}
	generation := s.Generation + 1
	final := filepath.Join(m.projectDir(r.Project), "working", fmt.Sprintf("g%d", generation))
	members := clone(cp.Members)
	for i := range members {
		member := &members[i]
		relative := filepath.Join(member.Config.ID, strings.TrimPrefix(member.Config.Ship, "~"))
		digest, err := m.copyPier(ctx, e, s, member.Pier, filepath.Join(stage, relative), plan.Workflow.CopyMethod)
		if err != nil {
			return err
		}
		if digest != cp.Hashes[member.Config.ID] {
			return errors.New("checkpoint content changed")
		}
		member.Pier = filepath.Join(final, relative)
		member.State = "stopped"
		member.ContainerID = ""
		member.ContainerName = ""
		member.Error = ""
		member.OOMKilled = false
		member.ExitCode = nil
		member.PublishedHTTPPort = 0
		member.MemoryBytes = nil
		member.CPUCores = nil
		for _, cfg := range plan.Members {
			if cfg.ID == member.Config.ID {
				if hash(cfg.Runtime) != hash(member.Config.Runtime) {
					member.ImageID = ""
				}
				member.Config = cfg
			}
		}
		if member.Config.NativeControl {
			member.NativeSocket = filepath.Join(member.Pier, ".urb/conn.sock")
		}
	}
	// The old working directory remains retained until explicit disposal. A
	// failed copy never changes the active selection or saved checkpoint.
	fleet := PublishedFleet{Generation: generation, Members: members, Manifest: cp.Manifest, Pills: cp.Pills, BasedOn: cp.Name, PlanDigest: plan.Digest}
	return m.publish(s, Publication{Kind: "working-fleet", Source: stage, Destination: final, Fleet: &fleet, Hashes: cp.Hashes})
}

func (m *Manager) importMember(ctx context.Context, e Engine, s *State) error {
	r := s.Operation.Request
	if len(r.Members) != 1 || !r.Acknowledged {
		return errors.New("import requires one target member and acknowledgement that the stopped source is a fake pier")
	}
	indices, err := selectMembers(s, r.Members)
	if err != nil {
		return err
	}
	index := indices[0]
	member := &s.Members[index]
	if member.Initialized || member.ContainerName != "" {
		return errors.New("import target must be uninitialized with no container")
	}
	source := r.Source
	if r.SourceProject != "" {
		m.mu.Lock()
		if m.active[r.SourceProject] {
			m.mu.Unlock()
			return errors.New("source project has an active operation")
		}
		m.active[r.SourceProject] = true
		m.mu.Unlock()
		defer func() { m.mu.Lock(); delete(m.active, r.SourceProject); m.mu.Unlock() }()
		other, err := m.Read(r.SourceProject)
		if err != nil {
			return err
		}
		found := false
		for _, candidate := range other.Members {
			if candidate.Config.ID == r.SourceMember {
				if candidate.Config.Ship != member.Config.Ship {
					return errors.New("cloning preserves the fake identity; it does not rename the ship")
				}
				source = candidate.Pier
				found = true
			}
		}
		if !found {
			return errors.New("source member not found")
		}
	}
	if !filepath.IsAbs(source) || filepath.Clean(source) != source {
		return errors.New("source must be an absolute stopped fake-pier path on the runner")
	}
	if pathsOverlap(source, m.projectDir(r.Project)) {
		return errors.New("source overlaps the target project")
	}
	stage := filepath.Join(m.projectDir(r.Project), "staging", r.RequestID)
	if err = os.Mkdir(stage, 0700); err != nil {
		return err
	}
	plan, err := s.Manifest.Resolve(nil)
	if err != nil {
		return err
	}
	if err = m.phase(s, "copying-member"); err != nil {
		return err
	}
	target := filepath.Join(stage, member.Config.ID, strings.TrimPrefix(member.Config.Ship, "~"))
	digest, err := m.copyPier(ctx, e, s, source, target, plan.Workflow.CopyMethod)
	if err != nil {
		return err
	}
	if err = privateDir(filepath.Dir(member.Pier)); err != nil {
		return err
	}
	if _, err = os.Lstat(member.Pier); !errors.Is(err, os.ErrNotExist) {
		return errors.New("target pier path already exists")
	}
	prepared := clone(*member)
	prepared.Initialized = true
	prepared.State = "stopped"
	return m.publish(s, Publication{Kind: "member", Source: target, Destination: member.Pier, Member: &prepared, Hashes: map[string]string{member.Config.ID: digest}})
}

func (m *Manager) registerPill(s *State, name string, p projectmanifest.Pill) error {
	if p.Kind == "" {
		p.Kind = "custom"
	}
	manifest := clone(s.Manifest)
	if manifest.Pills == nil {
		manifest.Pills = map[string]projectmanifest.Pill{}
	}
	manifest.Pills[name] = p
	plan, err := manifest.Resolve(nil)
	if err != nil {
		return err
	}
	s.Manifest = manifest
	if s.Pills == nil {
		s.Pills = map[string]projectmanifest.Pill{}
	}
	s.Pills[name] = p
	s.PlanDigest = plan.Digest
	return m.save(s)
}

func privatePort(pier string, public uint16) (uint16, error) {
	f, err := openPrivateFile(filepath.Join(pier, ".http.ports"))
	if err != nil {
		return 0, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, 4097))
	if err != nil || len(b) > 4096 {
		return 0, errors.New("invalid HTTP port inventory")
	}
	var private uint16
	publicSeen := false
	ports, kinds := map[uint64]bool{}, map[string]bool{}
	lines := strings.Split(strings.TrimSuffix(string(b), "\n"), "\n")
	if len(lines) > 4 {
		return 0, errors.New("invalid HTTP port inventory")
	}
	for _, line := range lines {
		fields := strings.Fields(line)
		if len(fields) != 3 {
			return 0, errors.New("invalid HTTP port inventory")
		}
		n, err := strconv.ParseUint(fields[0], 10, 16)
		kind := fields[1] + " " + fields[2]
		if err != nil || n == 0 || strconv.FormatUint(n, 10) != fields[0] || ports[n] || kinds[kind] || (fields[1] != "insecure" && fields[1] != "secure") || (fields[2] != "public" && fields[2] != "loopback") {
			return 0, errors.New("invalid HTTP port inventory")
		}
		ports[n], kinds[kind] = true, true
		if kind == "insecure public" {
			publicSeen = uint16(n) == public
		}
		if kind == "insecure loopback" && n >= 1024 {
			private = uint16(n)
		}
	}
	if publicSeen && private != 0 {
		return private, nil
	}
	return 0, errors.New("private Lens port unavailable")
}

func lens(ctx context.Context, e Engine, s *State, member Member, body []byte, seconds int) (string, error) {
	return lensRequest(ctx, e, s, member, body, seconds, "")
}

func lensRequest(ctx context.Context, e Engine, s *State, member Member, body []byte, seconds int, outputName string) (string, error) {
	c, err := ownedContainer(ctx, e, s, member.ContainerName, member.ContainerID, member.Config.ID)
	if err != nil || c == nil || !c.State.Running {
		return "", errors.New("selected fake is not running")
	}
	port, err := privatePort(member.Pier, member.Config.InternalHTTPPort)
	if err != nil {
		return "", err
	}
	args := []string{"container", "exec", c.ID, "/usr/bin/curl", "--disable", "--noproxy", "*", "--proxy", "", "--silent", "--fail", "--max-time", strconv.Itoa(seconds)}
	if outputName == "" {
		args = append(args, "--max-filesize", "1048576")
	} else {
		if s.Operation == nil || outputName != "omabit-"+s.Operation.ID {
			return "", errors.New("invalid pill output name")
		}
		// Lens's output-pill sink is an HTTP attachment, not a Unix file write.
		// Stream it inside the existing owned pier mount; stdout stays bounded.
		args = append(args, "--max-filesize", "4000000000", "--output", "/urbit/"+strings.TrimPrefix(member.Config.Ship, "~")+"/.urb/put/"+outputName+".pill", "--write-out", "%{http_code}\n%{content_type}\n%{size_download}\n")
	}
	args = append(args, "--header", "Content-Type: application/json", "--data-binary", string(body), fmt.Sprintf("http://127.0.0.1:%d", port))
	out, err := e.Run(ctx, args...)
	if err != nil {
		return "", err
	}
	if outputName != "" {
		fields := strings.Fields(out)
		if len(fields) != 3 || fields[0] != "200" || fields[1] != "application/octet-stream" {
			return "", errors.New("Lens did not return a pill attachment; output retained for review")
		}
	}
	after, err := ownedContainer(ctx, e, s, member.ContainerName, member.ContainerID, member.Config.ID)
	if err != nil || after == nil || !after.State.Running {
		return "", errors.New("selected runtime changed during Lens operation")
	}
	return out, nil
}

func (m *Manager) buildPill(ctx context.Context, e Engine, s *State) error {
	r := s.Operation.Request
	if len(r.Members) != 1 || !projectmanifest.Name.MatchString(r.Name) {
		return errors.New("pill build requires one producer member and a collection name")
	}
	indices, err := selectMembers(s, r.Members)
	if err != nil {
		return err
	}
	member := s.Members[indices[0]]
	desks := r.Desks
	if len(desks) == 0 {
		desks = []string{"base"}
	}
	if len(desks) > 64 {
		return errors.New("too many pill desks")
	}
	for _, desk := range desks {
		if !projectmanifest.Name.MatchString(desk) {
			return errors.New("invalid desk name")
		}
	}
	recipe := r.Recipe
	kind := "custom"
	if recipe == "" {
		kind = "brass"
		recipe = "+pill/brass"
		for _, desk := range desks {
			recipe += " %" + desk
		}
	}
	if len(recipe) > 8192 {
		return errors.New("pill recipe exceeds limit")
	}
	provenance := map[string]string{"producer_ship": member.Config.Ship, "project": s.Manifest.Project, "generation": strconv.FormatUint(s.Generation, 10), "manifest_digest": s.PlanDigest, "runtime_image": member.ImageID, "source_checkpoint": s.BasedOn, "recipe": recipe, "desks": strings.Join(desks, ",")}
	resolved, err := json.Marshal(member.Config.SettingsValue())
	if err != nil {
		return err
	}
	provenance["producer_settings"] = string(resolved)
	readDesk := func(desk string) (string, string, error) {
		query, err := deskwork.Inventory(member.Config.Ship, desk)
		if err != nil {
			return "", "", err
		}
		body, err := query.Body()
		if err != nil {
			return "", "", err
		}
		out, err := lens(ctx, e, s, member, body, 30)
		if err != nil {
			return "", "", err
		}
		var info struct {
			Exists      bool   `json:"exists"`
			Revision    uint64 `json:"revision"`
			ClayHash    string `json:"clay_hash"`
			Publication string `json:"publication"`
		}
		if err = deskwork.DecodeJSONOutput([]byte(out), &info); err != nil {
			return "", "", err
		}
		if !info.Exists {
			return "", "", errors.New("pill desk does not exist: " + desk)
		}
		return strconv.FormatUint(info.Revision, 10), info.ClayHash, nil
	}
	for _, desk := range desks {
		revision, hash, err := readDesk(desk)
		if err != nil {
			return err
		}
		provenance["desk."+desk+".revision"] = revision
		provenance["desk."+desk+".hash"] = hash
	}
	name := "omabit-" + r.RequestID
	path := filepath.Join(member.Pier, ".urb/put", name+".pill")
	if err = privateDir(filepath.Dir(path)); err != nil {
		return err
	}
	if _, err = os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
		return errors.New("pill output already exists; register its verified artifact instead of rebuilding")
	}
	body, _ := json.Marshal(map[string]any{"source": map[string]string{"dojo": recipe}, "sink": map[string]string{"output-pill": name + "/pill"}})
	if err = m.phase(s, "building-brass-pill"); err != nil {
		return err
	}
	// The container may use a group-writable umask. Reserve the operation's
	// output with owner-only permissions before curl opens it for writing.
	output, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL|syscall.O_NOFOLLOW, 0600)
	if err != nil {
		return err
	}
	if err = output.Close(); err != nil {
		return err
	}
	if _, err = lensRequest(ctx, e, s, member, body, 7200, name); err != nil {
		return fmt.Errorf("pill build reply unavailable; inspect output before retrying: %w", err)
	}
	for _, desk := range desks {
		revision, hash, err := readDesk(desk)
		if err != nil {
			return err
		}
		if revision != provenance["desk."+desk+".revision"] || hash != provenance["desk."+desk+".hash"] {
			return errors.New("pill source desk changed during compilation; output retained for explicit review")
		}
	}
	f, err := openPrivateFile(path)
	if err != nil {
		return err
	}
	defer f.Close()
	h := sha256.New()
	n, err := io.Copy(h, io.LimitReader(&contextReader{ctx, f}, 4_000_000_001))
	if err != nil || n <= 0 || n > 4_000_000_000 {
		return errors.New("pill output is unavailable or exceeds 4 GB")
	}
	a := projectmanifest.Artifact{SHA256: hex.EncodeToString(h.Sum(nil)), Bytes: n}
	if _, err = f.Seek(0, 0); err != nil {
		return err
	}
	if err = m.PutArtifact(ctx, a, f); err != nil {
		return err
	}
	for k, v := range r.Metadata {
		provenance["user."+k] = v
	}
	return m.registerPill(s, r.Name, projectmanifest.Pill{Artifact: a, Kind: kind, Description: "Built from " + member.Config.Ship, Provenance: provenance})
}
