package workspace

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"git.thechristophgroup.org/thelifeandtimes/omabit/internal/projectmanifest"
	"git.thechristophgroup.org/thelifeandtimes/omabit/internal/runtimeprofile"
)

const label = "org.omabit.workspace"

type dockerContainer struct {
	ID     string `json:"Id"`
	Name   string
	Image  string
	Config struct {
		Labels          map[string]string
		Entrypoint, Cmd []string
	}
	State struct {
		Running, Paused, Restarting, Dead, OOMKilled bool
		ExitCode                                     int
		Status, Error                                string
	}
	HostConfig struct {
		NetworkMode string
		Privileged  bool
		Binds       []string
		CapAdd      []string
	}
	Mounts []struct {
		Type, Source, Destination string
		RW                        bool
	}
	NetworkSettings struct {
		Ports map[string][]struct{ HostIP, HostPort string }
	}
}

func labels(s *State, role string) []string {
	return []string{"--label", label + "=" + s.ID, "--label", label + ".runner=" + s.RunnerID, "--label", label + ".generation=" + strconv.FormatUint(s.Generation, 10), "--label", label + ".role=" + role}
}
func resourceName(s *State, role string) string {
	return "omabit-ws-" + s.ID + "-g" + strconv.FormatUint(s.Generation, 10) + "-" + role
}

func ownedContainer(ctx context.Context, e Engine, s *State, name, id, role string) (*dockerContainer, error) {
	// A successful complete inventory distinguishes absence from an engine error.
	out, err := e.Run(ctx, "container", "ls", "--all", "--no-trunc", "--format", "{{.ID}}", "--filter", "name=^/"+name+"$")
	if err != nil {
		return nil, err
	}
	ids := strings.Fields(out)
	if len(ids) == 0 {
		return nil, nil
	}
	if len(ids) != 1 || len(ids[0]) != 64 {
		return nil, errors.New("ambiguous container inventory")
	}
	if id != "" && ids[0] != id {
		return nil, errors.New("container identity changed")
	}
	out, err = e.Run(ctx, "container", "inspect", ids[0])
	if err != nil {
		return nil, err
	}
	var all []dockerContainer
	if json.Unmarshal([]byte(out), &all) != nil || len(all) != 1 {
		return nil, errors.New("invalid container observation")
	}
	c := all[0]
	if c.ID != ids[0] || strings.TrimPrefix(c.Name, "/") != name || c.Config.Labels[label] != s.ID || c.Config.Labels[label+".runner"] != s.RunnerID || c.Config.Labels[label+".generation"] != strconv.FormatUint(s.Generation, 10) || c.Config.Labels[label+".role"] != role || c.HostConfig.Privileged || len(c.HostConfig.Binds) > 0 || len(c.HostConfig.CapAdd) > 0 {
		return nil, errors.New("container ownership or containment changed")
	}
	if err := validateMounts(s, &c, role); err != nil {
		return nil, err
	}
	return &c, nil
}

func validateMounts(s *State, c *dockerContainer, role string) error {
	if role == "anchor" && strings.TrimPrefix(c.Name, "/") == resourceName(s, "anchor") {
		if !slices.Equal(c.Config.Entrypoint, []string{"/bin/sleep"}) || !slices.Equal(c.Config.Cmd, []string{"infinity"}) || len(c.Mounts) != 1 || c.Mounts[0].Type != "tmpfs" || c.Mounts[0].Destination != "/urbit" {
			return errors.New("anchor containment changed")
		}
		return nil
	}
	var member *Member
	for i := range s.Members {
		if s.Members[i].Config.ID == role {
			member = &s.Members[i]
			break
		}
	}
	if member == nil || c.Image != member.ImageID || !slices.Equal(c.Config.Entrypoint, []string{"/bin/sh"}) {
		return errors.New("member runtime ownership changed")
	}
	seen := map[string]bool{}
	for _, mount := range c.Mounts {
		if mount.Type != "bind" || seen[mount.Destination] {
			return errors.New("unexpected project mount")
		}
		seen[mount.Destination] = true
		switch mount.Destination {
		case "/urbit":
			if mount.Source != filepath.Dir(member.Pier) || !mount.RW {
				return errors.New("member pier mount changed")
			}
		case "/artifacts/vere", "/artifacts/boot.pill":
			var digest string
			if mount.Destination == "/artifacts/vere" && member.Config.Runtime.Binary != nil {
				digest = member.Config.Runtime.Binary.SHA256
			}
			if mount.Destination == "/artifacts/boot.pill" {
				if member.BootArtifact != nil {
					digest = member.BootArtifact.SHA256
				}
			}
			// Working directory is root/projects/name/working/gN.
			root := filepath.Dir(filepath.Dir(filepath.Dir(filepath.Dir(s.WorkingDirectory))))
			if digest == "" || mount.RW || mount.Source != filepath.Join(root, "artifacts", digest) {
				return errors.New("member artifact mount changed")
			}
		default:
			return errors.New("unrecognized project mount")
		}
	}
	if !seen["/urbit"] || member.Config.Runtime.Binary != nil && !seen["/artifacts/vere"] {
		return errors.New("member mount missing")
	}
	return nil
}

func (m *Manager) execute(s *State) {
	ctx := m.ctx
	var err error
	if err = m.phase(s, "preparing"); err == nil {
		var e Engine
		e, err = m.Engine(ctx)
		if err == nil {
			switch s.Operation.Request.Action {
			case "budget":
				err = m.budget(s)
			case "apply", "up":
				err = m.apply(ctx, e, s)
				if err == nil && s.Operation.Request.Action == "up" {
					err = m.up(ctx, e, s)
				}
			case "stop":
				err = m.stop(ctx, e, s, s.Operation.Request.Members)
			case "reconcile":
				err = m.reconcile(ctx, e, s)
			default:
				err = m.artifactAction(ctx, e, s)
			}
		}
	}
	now := time.Now().UTC()
	s.Operation.FinishedAt = &now
	if err != nil {
		if s.Operation.Phase != "preparing" {
			s.RecoveryRequired = true
		}
		s.Operation.Status = "failed"
		s.Operation.Error = err.Error()
		if ctx.Err() != nil {
			s.Operation.Status = "interrupted"
		}
	} else {
		s.Operation.Status = "succeeded"
		s.Operation.Phase = "complete"
	}
	if saveErr := m.save(s); saveErr != nil { /* Last durable intent remains inspectable after storage recovery. */
	}
}

func (m *Manager) budget(s *State) error {
	if s.Operation.Request.Budgets == nil {
		return errors.New("budget requires explicit advisory thresholds")
	}
	manifest := clone(s.Manifest)
	manifest.Budgets = *s.Operation.Request.Budgets
	settings := map[string]projectmanifest.Settings{}
	for _, member := range s.Members {
		settings[member.Config.ID] = member.Config.SettingsValue()
	}
	plan, err := manifest.Resolve(settings)
	if err != nil {
		return err
	}
	s.Manifest, s.PlanDigest = manifest, plan.Digest
	return m.save(s)
}

func (m *Manager) apply(ctx context.Context, e Engine, s *State) error {
	req := s.Operation.Request
	manifest := s.Manifest
	if req.Manifest != nil {
		manifest = *req.Manifest
	} else if len(s.Members) > 0 {
		// A restart preserves the selected working fleet, including checkpoint
		// and previous operation overrides. Only an explicit manifest reapplies
		// repository defaults.
		manifest = clone(manifest)
		for i := range manifest.Ships {
			for _, member := range s.Members {
				if member.Config.ID == manifest.Ships[i].ID {
					manifest.Ships[i].Settings = member.Config.SettingsValue()
				}
			}
		}
	}
	plan, err := manifest.Resolve(req.Overrides)
	if err != nil {
		return err
	}
	for _, p := range manifest.Pills {
		if _, err = m.Blob(p.Artifact); err != nil {
			return err
		}
	}
	next := make([]Member, 0, len(plan.Members))
	for _, cfg := range plan.Members {
		if cfg.Runtime.Binary != nil {
			if _, err = m.Blob(*cfg.Runtime.Binary); err != nil {
				return err
			}
		}
		member := Member{Config: cfg, State: "uninitialized"}
		for _, old := range s.Members {
			if old.Config.ID == cfg.ID {
				if old.Config.Ship != cfg.Ship {
					return errors.New("changing a member identity requires disposing the working fleet first")
				}
				member = old
				member.Config = cfg
				break
			}
		}
		next = append(next, member)
	}
	changed := !sameFleet(s.Members, next)
	if changed && len(s.Members) > 0 {
		if err = m.requireStopped(ctx, e, s); err != nil {
			return fmt.Errorf("configuration changes require a stopped fleet: %w", err)
		}
		for _, old := range s.Members {
			if !slices.ContainsFunc(next, func(n Member) bool { return n.Config.ID == old.Config.ID }) {
				return errors.New("removing a member requires disposing the working fleet; save a checkpoint first if needed")
			}
		}
		if err = m.removeContainers(ctx, e, s); err != nil {
			return err
		}
		for i := range next {
			next[i].ContainerID = ""
			next[i].ContainerName = ""
			next[i].ImageID = ""
		}
	}
	if s.WorkingDirectory == "" {
		if err = m.phase(s, "configuring-fleet"); err != nil {
			return err
		}
		s.Generation++
		s.WorkingDirectory = filepath.Join(m.projectDir(req.Project), "working", fmt.Sprintf("g%d", s.Generation))
		if err = privateDir(s.WorkingDirectory); err != nil {
			return err
		}
	}
	for i := range next {
		next[i].Pier = filepath.Join(s.WorkingDirectory, next[i].Config.ID, strings.TrimPrefix(next[i].Config.Ship, "~"))
		if next[i].Config.NativeControl {
			next[i].NativeSocket = filepath.Join(next[i].Pier, ".urb", "conn.sock")
		} else {
			next[i].NativeSocket = ""
		}
	}
	s.Manifest = manifest
	s.PlanDigest = plan.Digest
	s.Members = next
	for name, p := range manifest.Pills {
		s.Pills[name] = p
	}
	return m.phase(s, "configured")
}

func commonContainer(name string) []string {
	return []string{"container", "create", "--name", name, "--platform", "linux/amd64", "--pull", "never", "--user", "0:0", "--cap-drop", "ALL", "--security-opt", "no-new-privileges=true", "--cgroupns", "private", "--ipc", "private", "--restart", "no", "--stop-signal", "SIGTERM", "--pids-limit", "256", "--log-driver", "local", "--log-opt", "max-size=10m", "--log-opt", "max-file=2", "--no-healthcheck"}
}

func (m *Manager) network(ctx context.Context, e Engine, s *State) error {
	name := resourceName(s, "net")
	out, err := e.Run(ctx, "network", "ls", "--no-trunc", "--format", "{{.ID}}", "--filter", "name=^"+name+"$")
	if err != nil {
		return err
	}
	ids := strings.Fields(out)
	if len(ids) > 1 {
		return errors.New("ambiguous project network")
	}
	if len(ids) == 0 {
		if s.NetworkID != "" {
			return errors.New("recorded network is missing; stop and reconcile the fleet")
		}
		if err = m.phase(s, "creating-network"); err != nil {
			return err
		}
		args := []string{"network", "create", "--driver", "bridge", "--ipv6=false", "--opt", "com.docker.network.bridge.host_binding_ipv4=127.0.0.1"}
		args = append(args, labels(s, "network")...)
		args = append(args, name)
		out, err = e.Run(ctx, args...)
		if err != nil {
			return err
		}
		ids = []string{strings.TrimSpace(out)}
	}
	if len(ids[0]) != 64 || s.NetworkID != "" && s.NetworkID != ids[0] {
		return errors.New("project network ID changed")
	}
	out, err = e.Run(ctx, "network", "inspect", ids[0])
	if err != nil {
		return err
	}
	var nets []struct {
		ID, Name, Driver string
		Labels           map[string]string
		Containers       map[string]any
	}
	if json.Unmarshal([]byte(out), &nets) != nil || len(nets) != 1 {
		return errors.New("invalid network observation")
	}
	n := nets[0]
	if n.ID != ids[0] || n.Name != name || n.Driver != "bridge" || n.Labels[label] != s.ID || n.Labels[label+".runner"] != s.RunnerID || n.Labels[label+".generation"] != strconv.FormatUint(s.Generation, 10) {
		return errors.New("network ownership changed")
	}
	// A lost create/start reply can precede the durable anchor ID. Recover it
	// only through the exact name, labels and containment before checking peers.
	s.AnchorName = resourceName(s, "anchor")
	c, err := ownedContainer(ctx, e, s, s.AnchorName, s.AnchorID, "anchor")
	if err != nil {
		return err
	}
	if c != nil {
		s.AnchorID = c.ID
	}
	for id := range n.Containers {
		if s.AnchorID == "" || id != s.AnchorID {
			return errors.New("project network contains an unrecognized attachment")
		}
	}
	s.NetworkID = n.ID
	if c == nil {
		if s.AnchorID != "" {
			return errors.New("recorded anchor is missing; stop and reconcile the fleet")
		}
		image, err := e.ResolveRuntime(ctx, projectmanifest.Runtime{Profile: runtimeprofile.OfficialProfile})
		if err != nil {
			return err
		}
		if err = m.phase(s, "creating-anchor"); err != nil {
			return err
		}
		args := commonContainer(s.AnchorName)
		args = append(args, labels(s, "anchor")...)
		args = append(args, "--network", s.NetworkID, "--read-only", "--entrypoint", "/bin/sleep", "--memory", "134217728", "--memory-swap", "134217728", "--cpus", "0.25", "--mount", "type=tmpfs,destination=/urbit,tmpfs-size=1048576,tmpfs-mode=0700")
		for _, member := range s.Members {
			port := ""
			if member.Config.HTTPPort != 0 {
				port = strconv.Itoa(int(member.Config.HTTPPort))
			}
			args = append(args, "--publish", fmt.Sprintf("127.0.0.1:%s:%d/tcp", port, member.Config.InternalHTTPPort))
		}
		args = append(args, image, "infinity")
		out, err = e.Run(ctx, args...)
		if err != nil {
			return err
		}
		s.AnchorID = strings.TrimSpace(out)
		if len(s.AnchorID) != 64 {
			return errors.New("invalid created anchor ID")
		}
		if err = m.save(s); err != nil {
			return err
		}
		c, err = ownedContainer(ctx, e, s, s.AnchorName, s.AnchorID, "anchor")
		if err != nil || c == nil {
			return errors.New("created anchor cannot be verified")
		}
	}
	s.AnchorID = c.ID
	if c.HostConfig.NetworkMode != s.NetworkID {
		return errors.New("anchor network differs from project")
	}
	if !c.State.Running {
		if _, err = e.Run(ctx, "container", "start", c.ID); err != nil {
			return err
		}
	}
	c, err = ownedContainer(ctx, e, s, s.AnchorName, s.AnchorID, "anchor")
	if err != nil || c == nil || !c.State.Running {
		return errors.New("anchor did not start")
	}
	for i := range s.Members {
		ports := c.NetworkSettings.Ports[fmt.Sprintf("%d/tcp", s.Members[i].Config.InternalHTTPPort)]
		if len(ports) != 1 || ports[0].HostIP != "127.0.0.1" {
			return errors.New("project HTTP publication is not runner-loopback only")
		}
		n, err := strconv.ParseUint(ports[0].HostPort, 10, 16)
		if err != nil || n < 1024 {
			return errors.New("invalid HTTP publication")
		}
		s.Members[i].PublishedHTTPPort = uint16(n)
	}
	return m.phase(s, "network-ready")
}

func (m *Manager) up(ctx context.Context, e Engine, s *State) error {
	if s.WorkingDirectory == "" {
		return errors.New("working fleet is disposed; apply the manifest or restore a checkpoint")
	}
	if err := m.network(ctx, e, s); err != nil {
		return err
	}
	plan, err := s.Manifest.Resolve(nil)
	if err != nil {
		return err
	}
	parallel := plan.Workflow.Parallel
	if s.Operation.Request.Parallel > 0 {
		parallel = s.Operation.Request.Parallel
	}
	selected, err := selectMembers(s, s.Operation.Request.Members)
	if err != nil {
		return err
	}
	// Resolve/download inputs and persist every intended name before parallel
	// dispatch. Workers return updates through one journal writer.
	for _, i := range selected {
		member := &s.Members[i]
		fresh := member.ContainerName == ""
		if member.ContainerName == "" {
			member.ContainerName = resourceName(s, "member-"+member.Config.ID)
		}
		if member.ImageID == "" {
			member.ImageID, err = e.ResolveRuntime(ctx, member.Config.Runtime)
			if err != nil {
				return err
			}
		}
		if err = privateDir(filepath.Dir(member.Pier)); err != nil {
			return err
		}
		if _, ok := s.Pills[member.Config.Pill]; !ok && member.Config.Pill == "recommended" {
			a, err := e.DefaultPill(ctx)
			if err != nil {
				return err
			}
			source := a.Source
			a.Source = ""
			f, err := openPrivateFile(source)
			if err != nil {
				return err
			}
			err = m.PutArtifact(ctx, a, f)
			f.Close()
			if err != nil {
				return err
			}
			s.Pills["recommended"] = projectmanifest.Pill{Artifact: a, Kind: "custom", Description: "Omabit Recommended Apps (release-pinned bootstrap)"}
		}
		if _, ok := s.Pills[member.Config.Pill]; !ok {
			return errors.New("selected pill is absent from collection")
		}
		if fresh {
			member.BootArtifact = nil
			if !member.Initialized {
				a := s.Pills[member.Config.Pill].Artifact
				member.BootArtifact = &a
			}
		}
	}
	if err = m.phase(s, "starting-members"); err != nil {
		return err
	}
	type result struct {
		i      int
		member Member
		err    error
	}
	results := make(chan result, len(selected))
	gate := make(chan struct{}, parallel)
	var wg sync.WaitGroup
	launch := clone(*s)
	for _, i := range selected {
		wg.Add(1)
		go func(i int, member Member) {
			defer wg.Done()
			select {
			case gate <- struct{}{}:
				defer func() { <-gate }()
			case <-ctx.Done():
				results <- result{i, member, ctx.Err()}
				return
			}
			updated, err := m.startMember(ctx, e, &launch, member, plan.Workflow.ReadySeconds)
			results <- result{i, updated, err}
		}(i, launch.Members[i])
	}
	go func() { wg.Wait(); close(results) }()
	var failures []error
	for result := range results {
		s.Members[result.i] = result.member
		if result.err != nil {
			failures = append(failures, fmt.Errorf("%s: %w", result.member.Config.ID, result.err))
		}
		if err = m.save(s); err != nil {
			failures = append(failures, err)
		}
	}
	return errors.Join(failures...)
}

func (m *Manager) startMember(ctx context.Context, e Engine, s *State, member Member, readySeconds int) (Member, error) {
	fail := func(err error) (Member, error) { member.Error = err.Error(); return member, err }
	c, err := ownedContainer(ctx, e, s, member.ContainerName, member.ContainerID, member.Config.ID)
	if err != nil {
		return fail(err)
	}
	if c == nil {
		if member.ContainerID != "" {
			return fail(errors.New("recorded container is missing; reconcile before a new launch"))
		}
		if err = checkStoppedPier(member.Pier, member.Initialized); err != nil {
			return fail(err)
		}
		args := commonContainer(member.ContainerName)
		args = append(args, labels(s, member.Config.ID)...)
		memory := strconv.FormatUint(member.Config.MemoryGiB<<30, 10)
		args = append(args, "--network", "container:"+s.AnchorID, "--workdir", "/urbit", "--memory", memory, "--memory-swap", memory, "--cpus", strconv.FormatFloat(member.Config.CPUCores, 'f', -1, 64), "--entrypoint", "/bin/sh", "--mount", "type=bind,src="+filepath.Dir(member.Pier)+",dst=/urbit,bind-propagation=rprivate")
		bin := "/bin/urbit"
		if member.Config.Runtime.Binary != nil {
			path, err := m.Blob(*member.Config.Runtime.Binary)
			if err != nil {
				return fail(err)
			}
			args = append(args, "--mount", "type=bind,src="+path+",dst=/artifacts/vere,readonly")
			bin = "/artifacts/vere"
		}
		vere := []string{"-t", "-L", "--no-dock", "--loom", strconv.Itoa(int(member.Config.Loom)), "--snap-time", strconv.Itoa(int(member.Config.SnapshotMinutes)), "-b", "0.0.0.0", "--http-port", strconv.Itoa(int(member.Config.InternalHTTPPort))}
		if !member.Config.NativeControl {
			vere = append(vere, "--no-conn")
		}
		if !member.Initialized {
			if member.BootArtifact == nil {
				return fail(errors.New("boot artifact binding missing"))
			}
			pill, err := m.Blob(*member.BootArtifact)
			if err != nil {
				return fail(err)
			}
			args = append(args, "--mount", "type=bind,src="+pill+",dst=/artifacts/boot.pill,readonly")
			vere = append(vere, "-F", strings.TrimPrefix(member.Config.Ship, "~"), "-B", "/artifacts/boot.pill", "-c")
		}
		vere = append(vere, "/urbit/"+strings.TrimPrefix(member.Config.Ship, "~"))
		args = append(args, member.ImageID, "-c", "umask 077; exec \"$@\"", "omabit-vere", bin)
		args = append(args, vere...)
		out, err := e.Run(ctx, args...)
		if err != nil {
			return fail(err)
		}
		member.ContainerID = strings.TrimSpace(out)
		if len(member.ContainerID) != 64 {
			return fail(errors.New("invalid created member ID"))
		}
		c, err = ownedContainer(ctx, e, s, member.ContainerName, member.ContainerID, member.Config.ID)
		if err != nil || c == nil {
			return fail(errors.New("created member cannot be verified"))
		}
	}
	member.ContainerID = c.ID
	if c.Image != member.ImageID || c.HostConfig.NetworkMode != "container:"+s.AnchorID {
		return fail(errors.New("member runtime or network differs from recorded launch"))
	}
	if !c.State.Running {
		if c.State.Status != "created" {
			return fail(errors.New("exited container requires Stop or reconcile before another Start"))
		}
		if _, err = e.Run(ctx, "container", "start", c.ID); err != nil {
			return fail(err)
		}
	}
	member.State = "starting"
	deadline, cancel := context.WithTimeout(ctx, time.Duration(readySeconds)*time.Second)
	defer cancel()
	for {
		if err = deadline.Err(); err != nil {
			return fail(fmt.Errorf("readiness wait ended; container is retained: %w", err))
		}
		c, err = ownedContainer(deadline, e, s, member.ContainerName, member.ContainerID, member.Config.ID)
		if err != nil || c == nil {
			return fail(errors.New("member observation unavailable; inspect before retrying"))
		}
		member.State = c.State.Status
		member.OOMKilled = c.State.OOMKilled
		exit := c.State.ExitCode
		member.ExitCode = &exit
		if !c.State.Running {
			return fail(fmt.Errorf("member exited with %d (OOM: %t)", exit, c.State.OOMKilled))
		}
		if e.Probe(deadline, member.PublishedHTTPPort, member.Config.Ship) == nil {
			member.Initialized = true
			member.State = "running"
			member.Error = ""
			return member, nil
		}
		select {
		case <-deadline.Done():
		case <-time.After(time.Second):
		}
	}
}

func selectMembers(s *State, names []string) ([]int, error) {
	out := []int{}
	found := map[string]bool{}
	for i, member := range s.Members {
		if len(names) == 0 || slices.Contains(names, member.Config.ID) {
			out = append(out, i)
			found[member.Config.ID] = true
		}
	}
	for _, name := range names {
		if !found[name] {
			return nil, errors.New("unknown member: " + name)
		}
	}
	return out, nil
}

func (m *Manager) requireStopped(ctx context.Context, e Engine, s *State) error {
	for _, member := range s.Members {
		if member.ContainerName == "" {
			continue
		}
		c, err := ownedContainer(ctx, e, s, member.ContainerName, member.ContainerID, member.Config.ID)
		if err != nil {
			return err
		}
		if c != nil && (c.State.Running || c.State.Paused || c.State.Restarting) {
			return errors.New("member " + member.Config.ID + " still has a running writer")
		}
	}
	return nil
}

func (m *Manager) stop(ctx context.Context, e Engine, s *State, names []string) error {
	selected, err := selectMembers(s, names)
	if err != nil {
		return err
	}
	plan, err := s.Manifest.Resolve(nil)
	if err != nil {
		return err
	}
	if err = m.phase(s, "stopping-members"); err != nil {
		return err
	}
	// Signal all selected writers first, then wait; no forced kill on timeout.
	for _, i := range selected {
		member := &s.Members[i]
		if member.ContainerName == "" {
			continue
		}
		c, err := ownedContainer(ctx, e, s, member.ContainerName, member.ContainerID, member.Config.ID)
		if err != nil {
			return err
		}
		if c != nil && c.State.Running {
			if !member.Initialized && e.Probe(ctx, member.PublishedHTTPPort, member.Config.Ship) == nil {
				member.Initialized = true
			}
			if _, err = e.Run(ctx, "container", "kill", "--signal", "SIGTERM", c.ID); err != nil {
				return err
			}
		}
	}
	wait, cancel := context.WithTimeout(ctx, time.Duration(plan.Workflow.StopSeconds)*time.Second)
	defer cancel()
	for _, i := range selected {
		member := &s.Members[i]
		if member.ContainerName == "" {
			member.State = "stopped"
			continue
		}
		for {
			c, err := ownedContainer(wait, e, s, member.ContainerName, member.ContainerID, member.Config.ID)
			if err != nil {
				return err
			}
			if c == nil {
				if member.ContainerID != "" {
					return errors.New("recorded writer disappeared; use reconcile")
				}
				break
			}
			if c.State.Running {
				select {
				case <-wait.Done():
					return errors.New("graceful Stop timed out; writer retained, no forced kill")
				case <-time.After(time.Second):
				}
				continue
			}
			member.State = "stopped"
			exit := c.State.ExitCode
			member.ExitCode = &exit
			member.OOMKilled = c.State.OOMKilled
			if _, err = e.Run(wait, "container", "rm", c.ID); err != nil {
				return err
			}
			member.ContainerID = ""
			member.ContainerName = ""
			if err = m.save(s); err != nil {
				return err
			}
			break
		}
	}
	return m.save(s)
}

func (m *Manager) removeContainers(ctx context.Context, e Engine, s *State) error {
	if err := m.requireStopped(ctx, e, s); err != nil {
		return err
	}
	if err := m.phase(s, "removing-runtime"); err != nil {
		return err
	}
	for i := range s.Members {
		member := &s.Members[i]
		if member.ContainerName == "" {
			continue
		}
		c, err := ownedContainer(ctx, e, s, member.ContainerName, member.ContainerID, member.Config.ID)
		if err != nil {
			return err
		}
		if c != nil {
			if _, err = e.Run(ctx, "container", "rm", c.ID); err != nil {
				return err
			}
		}
		member.ContainerName = ""
		member.ContainerID = ""
		if err = m.save(s); err != nil {
			return err
		}
	}
	if s.Generation != 0 {
		if s.AnchorName == "" {
			s.AnchorName = resourceName(s, "anchor")
		}
		c, err := ownedContainer(ctx, e, s, s.AnchorName, s.AnchorID, "anchor")
		if err != nil {
			return err
		}
		if c != nil {
			if c.State.Running {
				if _, err = e.Run(ctx, "container", "stop", "--time", "10", c.ID); err != nil {
					return err
				}
			}
			if _, err = e.Run(ctx, "container", "rm", c.ID); err != nil {
				return err
			}
		}
		s.AnchorID = ""
		s.AnchorName = ""
		if err = m.save(s); err != nil {
			return err
		}
	}
	if s.Generation != 0 {
		out, err := e.Run(ctx, "network", "ls", "--no-trunc", "--format", "{{.ID}}", "--filter", "name=^"+resourceName(s, "net")+"$")
		if err != nil {
			return err
		}
		ids := strings.Fields(out)
		if len(ids) == 0 {
			s.NetworkID = ""
			return m.save(s)
		}
		if len(ids) != 1 || len(ids[0]) != 64 || s.NetworkID != "" && ids[0] != s.NetworkID {
			return errors.New("network cleanup identity changed")
		}
		s.NetworkID = ids[0]
		out, err = e.Run(ctx, "network", "inspect", s.NetworkID)
		if err != nil {
			return err
		}
		var ns []struct {
			ID         string
			Labels     map[string]string
			Containers map[string]any
		}
		if json.Unmarshal([]byte(out), &ns) != nil || len(ns) != 1 || ns[0].ID != s.NetworkID || ns[0].Labels[label] != s.ID || ns[0].Labels[label+".runner"] != s.RunnerID || ns[0].Labels[label+".generation"] != strconv.FormatUint(s.Generation, 10) || len(ns[0].Containers) > 0 {
			return errors.New("network cleanup ownership/attachment check failed")
		}
		if _, err = e.Run(ctx, "network", "rm", s.NetworkID); err != nil {
			return err
		}
		s.NetworkID = ""
	}
	return m.save(s)
}

func checkStoppedPier(path string, initialized bool) error {
	st, err := os.Lstat(path)
	if !initialized && errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if !st.IsDir() || ownedFile(st) != nil {
		return errors.New("pier is not an owned physical directory")
	}
	if !initialized {
		return errors.New("first boot already wrote pier data; inspect/reconcile or explicitly dispose it")
	}
	if _, err = os.Lstat(filepath.Join(path, ".vere.lock")); !errors.Is(err, os.ErrNotExist) {
		return errors.New("Vere lock remains; reconcile after confirming all writers stopped")
	}
	for _, part := range []string{".urb", ".urb/chk", ".urb/log"} {
		st, err := os.Lstat(filepath.Join(path, part))
		if err != nil || !st.IsDir() {
			return errors.New("initialized pier state is incomplete")
		}
	}
	image, err := openPrivateFile(filepath.Join(path, ".urb/chk/image.bin"))
	if err != nil {
		return errors.New("pier checkpoint image is missing; restore/import a complete stopped pier or explicitly dispose this partial boot")
	}
	st, err = image.Stat()
	image.Close()
	if err != nil || st.Size() == 0 {
		return errors.New("pier checkpoint image is empty")
	}
	return nil
}

func (m *Manager) reconcile(ctx context.Context, e Engine, s *State) error {
	if err := m.requireStopped(ctx, e, s); err != nil {
		return err
	}
	if !s.Operation.Request.Acknowledged {
		return errors.New("reconcile requires acknowledgement of the interrupted/failed operation; it never repairs pier data")
	}
	if err := m.removeContainers(ctx, e, s); err != nil {
		return err
	}
	if err := m.recoverPublication(ctx, e, s); err != nil {
		return err
	}
	for i := range s.Members {
		member := &s.Members[i]
		if err := assertNoWriter(ctx, e, member.Pier); err != nil {
			return err
		}
		lock := filepath.Join(member.Pier, ".vere.lock")
		if _, err := os.Lstat(lock); err == nil {
			if err = retireVereLock(lock, s.Operation.ID); err != nil {
				return err
			}
		} else if !errors.Is(err, os.ErrNotExist) {
			return err
		}
		if err := checkStoppedPier(member.Pier, true); err == nil {
			member.Initialized = true
			member.State = "stopped"
			member.Error = ""
		} else if _, statErr := os.Lstat(member.Pier); !member.Initialized && errors.Is(statErr, os.ErrNotExist) {
			member.State = "uninitialized"
			member.Error = ""
		} else {
			return fmt.Errorf("%s cannot be resumed: %w", member.Config.ID, err)
		}
	}
	s.RecoveryRequired = false
	return m.save(s)
}

// assertNoWriter checks all containers, including stopped mounts which could be
// restarted outside this project. Unknown inventory is never proof of absence.
func assertNoWriter(ctx context.Context, e Engine, path string) error {
	out, err := e.Run(ctx, "container", "ls", "--all", "--quiet", "--no-trunc")
	if err != nil {
		return err
	}
	ids := strings.Fields(out)
	if len(ids) == 0 {
		return nil
	}
	if len(ids) > 4096 {
		return errors.New("container inventory exceeds bounded inspection")
	}
	out, err = e.Run(ctx, append([]string{"container", "inspect"}, ids...)...)
	if err != nil {
		return err
	}
	var all []dockerContainer
	if json.Unmarshal([]byte(out), &all) != nil || len(all) != len(ids) {
		return errors.New("incomplete container mount inventory")
	}
	for _, c := range all {
		for _, mount := range c.Mounts {
			if mount.Type == "bind" && mount.RW && pathsOverlap(path, mount.Source) {
				return errors.New("pier is still mounted by a container; remove that exact writer first")
			}
		}
	}
	return nil
}
func pathsOverlap(a, b string) bool {
	return a == b || strings.HasPrefix(a, b+string(os.PathSeparator)) || strings.HasPrefix(b, a+string(os.PathSeparator))
}
