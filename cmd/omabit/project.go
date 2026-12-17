package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"git.thechristophgroup.org/thelifeandtimes/omabit/internal/client"
	"git.thechristophgroup.org/thelifeandtimes/omabit/internal/collection"
	"git.thechristophgroup.org/thelifeandtimes/omabit/internal/projectmanifest"
	"git.thechristophgroup.org/thelifeandtimes/omabit/internal/workspace"
)

const projectHelp = `Usage: omabit project COMMAND [options]

Repository workflow:
  init --project NAME                   Write a starter omabit.manifest (JSON).
  plan [--manifest FILE]                Resolve settings and advisory warnings offline.
  apply|up --runner NAME                Apply the manifest; up also starts the fleet.
  up --project NAME                    Restart the saved fleet with its settings.
  status|observe|export --runner NAME   Read configuration, usage or a manifest.
  list --runner NAME                    List manifest-backed projects.
  budget --budget-memory-gib N --budget-cpu-cores N --budget-disk-gib N
                                       Edit advisory thresholds; zero means unset.
  stop --runner NAME [--member ID]      Graceful stop; no forced kill on timeout.
  reconcile --acknowledge               Inspect a stopped failed/interrupted fleet.
  operation --request-id ID             Read the original operation receipt.
  dispose [--stop=true]                 Remove working piers, retain checkpoints/pills.
  delete --acknowledge [--stop=true]    Remove the whole project's owned resources.

Checkpoints: checkpoint save|restore|delete NAME [--stop]
Pills: pill register|build|delete NAME [--source FILE] [--member ID]
       build defaults to brass from --desks base; --recipe overrides the generator.
Reuse: member import --member ID --source /RUNNER/STOPPED/FAKE --acknowledge
       member clone --member ID --source-project NAME --source-member ID --acknowledge
Cleanup: discard-staging --name ORIGINAL_REQUEST_ID
         artifacts --runner NAME
         artifact-export --artifact SHA256 --output FILE
         artifact-prune --project NAME --artifact SHA256 --acknowledge
         (repeat --artifact; referenced content is retained)

Common: --runner NAME [--expected-runner-id ID] [--project NAME]
        [--manifest omabit.manifest] [--request-id ID] [--revision N]
        [--wait=true] [--resume] [--parallel N]
Ship overrides: --member ID (repeat), --loom 30..34, --native-control=true|false,
        --memory-gib N, --cpu-cores N, --runtime-profile ID, --runtime-image REF,
        --runtime-binary REPO_RELATIVE_FILE, --pill COLLECTION_NAME.

The project budget is advisory; it never kills ships or prunes storage.
Local manifest artifacts stay inside the repository. Installed runtime profiles
and explicit HTTPS artifacts support personal collections. Image tags resolve to
an exact image ID for each working fleet. Opening/reading a manifest executes no code.
An interrupted wait leaves its operation and containers intact. Use --resume with
the original request ID to wait for that receipt without resubmitting effects.
`

func projectCommand(ctx context.Context, args []string, config string) int {
	fail := func(err error) int { fmt.Fprintln(os.Stderr, err); return 1 }
	output := func(v any) int {
		if err := json.NewEncoder(os.Stdout).Encode(v); err != nil {
			return fail(err)
		}
		return 0
	}
	if len(args) == 0 || args[0] == "--help" || args[0] == "-h" {
		fmt.Fprint(os.Stdout, projectHelp)
		return 0
	}
	action := args[0]
	args = args[1:]
	selectedName := ""
	if action == "checkpoint" || action == "pill" || action == "member" {
		if len(args) == 0 {
			return fail(errors.New("select a subcommand; use project --help"))
		}
		action += "-" + args[0]
		args = args[1:]
		if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
			selectedName = args[0]
			args = args[1:]
		}
	}
	f := flag.NewFlagSet("omabit project "+action, flag.ContinueOnError)
	manifestPath := f.String("manifest", projectmanifest.Filename, "repository manifest")
	project := f.String("project", "", "project name (defaults to manifest project)")
	runner := f.String("runner", "", "enrolled runner")
	expected := f.String("expected-runner-id", "", "optional additional runner identity assertion")
	request := f.String("request-id", "", "stable operation request ID")
	revision := f.Uint64("revision", 0, "expected saved revision (otherwise read immediately before submission)")
	wait := f.Bool("wait", true, "wait for the accepted operation")
	resume := f.Bool("resume", false, "look up and wait for the original receipt only")
	stop := f.Bool("stop", action == "dispose" || action == "delete", "stop selected working ships first")
	ack := f.Bool("acknowledge", false, "acknowledge explicit recovery, fake import or whole-project deletion")
	parallel := f.Int("parallel", 0, "start concurrency override")
	name := f.String("name", selectedName, "artifact or earlier staging operation name")
	checkpoint := f.String("checkpoint", selectedName, "checkpoint name")
	source := f.String("source", "", "pill file/HTTPS source, or stopped pier path on runner for import")
	sourceProject := f.String("source-project", "", "clone source project")
	sourceMember := f.String("source-member", "", "clone source member")
	desks := f.String("desks", "base", "comma-separated brass pill desks")
	recipe := f.String("recipe", "", "custom pill generator expression")
	metadata := f.String("metadata", "", "JSON object of developer annotations")
	exportPath := f.String("output", "", "new local artifact output file")
	loom := f.Uint("loom", 31, "loom exponent")
	native := f.Bool("native-control", false, "enable local conn.sock")
	memory := f.Uint64("memory-gib", 4, "per-ship RAM ceiling")
	cpu := f.Float64("cpu-cores", 2, "per-ship CPU limit")
	snapshot := f.Uint("snapshot-minutes", 2, "snapshot interval")
	budgetMemory := f.Float64("budget-memory-gib", 0, "project RAM advisory threshold")
	budgetCPU := f.Float64("budget-cpu-cores", 0, "project CPU advisory threshold")
	budgetDisk := f.Float64("budget-disk-gib", 0, "project disk advisory threshold")
	profile := f.String("runtime-profile", "", "installed immutable runtime profile")
	image := f.String("runtime-image", "", "personal runtime image reference")
	binary := f.String("runtime-binary", "", "personal binary relative to repository")
	pill := f.String("pill", "", "pill collection selection")
	pillKind := f.String("pill-kind", "custom", "imported pill format annotation: brass, solid or custom")
	var members []string
	f.Func("member", "repeat for a subset", func(s string) error { members = append(members, s); return nil })
	var artifacts []string
	f.Func("artifact", "exact unreferenced artifact hash to remove", func(s string) error { artifacts = append(artifacts, s); return nil })
	f.Usage = func() { fmt.Fprint(os.Stdout, projectHelp) }
	if err := f.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if f.NArg() != 0 {
		return fail(errors.New("unexpected arguments; use project --help"))
	}
	seen := map[string]bool{}
	f.Visit(func(v *flag.Flag) { seen[v.Name] = true })
	absolute, err := filepath.Abs(*manifestPath)
	if err != nil {
		return fail(err)
	}
	if action == "init" {
		if !projectmanifest.Name.MatchString(*project) {
			return fail(errors.New("init requires --project NAME"))
		}
		file, err := os.OpenFile(absolute, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
		if err != nil {
			return fail(err)
		}
		enc := json.NewEncoder(file)
		enc.SetIndent("", "  ")
		err = enc.Encode(projectmanifest.Example(*project))
		err = errors.Join(err, file.Close())
		if err != nil {
			return fail(err)
		}
		return output(map[string]string{"manifest": absolute})
	}
	var manifest projectmanifest.Manifest
	loadManifest := func() error {
		file, err := os.Open(absolute)
		if err != nil {
			return err
		}
		defer file.Close()
		b, err := io.ReadAll(io.LimitReader(file, projectmanifest.MaxBytes+1))
		if err != nil {
			return err
		}
		manifest, err = projectmanifest.Parse(b)
		return err
	}
	useManifest := action == "plan" || action == "apply" || action == "up" && (*project == "" || seen["manifest"])
	if !*resume && useManifest || *project == "" && action != "list" && action != "artifacts" && action != "artifact-export" {
		if err = loadManifest(); err != nil {
			return fail(err)
		}
		if *project == "" {
			*project = manifest.Project
		} else if *project != manifest.Project {
			return fail(errors.New("--project differs from manifest project"))
		}
	}
	var settings projectmanifest.Settings
	if seen["loom"] {
		if *loom > 255 {
			return fail(errors.New("invalid loom"))
		}
		v := uint8(*loom)
		settings.Loom = &v
	}
	if seen["native-control"] {
		settings.NativeControl = native
	}
	if seen["memory-gib"] {
		settings.MemoryGiB = memory
	}
	if seen["cpu-cores"] {
		settings.CPUCores = cpu
	}
	if seen["snapshot-minutes"] {
		if *snapshot > 1440 {
			return fail(errors.New("invalid snapshot interval"))
		}
		v := uint32(*snapshot)
		settings.SnapshotMinutes = &v
	}
	settings.Pill = *pill
	if *profile != "" || *image != "" || *binary != "" {
		settings.Runtime = &projectmanifest.Runtime{Profile: *profile, Image: *image}
		if *binary != "" {
			settings.Runtime.Binary = &projectmanifest.Artifact{Source: *binary}
		}
	}
	overrides := map[string]projectmanifest.Settings{}
	hasOverrides := settings.Loom != nil || settings.NativeControl != nil || settings.MemoryGiB != nil || settings.CPUCores != nil || settings.Runtime != nil || settings.Pill != "" || settings.SnapshotMinutes != nil
	if hasOverrides && !slices.Contains([]string{"plan", "apply", "up", "checkpoint-restore"}, action) {
		return fail(errors.New("ship overrides require plan, apply, up or checkpoint restore"))
	}
	if hasOverrides {
		for _, ship := range manifest.Ships {
			if len(members) == 0 || slices.Contains(members, ship.ID) {
				overrides[ship.ID] = settings
			}
		}
	}
	if action == "plan" {
		plan, err := manifest.Resolve(overrides)
		if err != nil {
			return fail(err)
		}
		return output(plan)
	}
	if *runner == "" {
		return fail(errors.New("select --runner NAME"))
	}
	if config == "" {
		config, err = collection.DefaultDir()
		if err != nil {
			return fail(err)
		}
	}
	registry, err := collection.Open(config)
	if err != nil {
		return fail(err)
	}
	entry, err := registry.Get(ctx, *runner)
	if err != nil {
		return fail(err)
	}
	if *expected != "" && *expected != entry.RunnerID {
		return fail(client.ErrIdentityMismatch)
	}
	c := entry.Client(true)
	defer c.Close()
	hello, err := c.Hello(ctx)
	if err != nil {
		return fail(err)
	}
	if err = entry.Identity().Check(hello.RunnerID, hello.Mode); err != nil {
		return fail(err)
	}
	if !slices.Contains(hello.Features, workspace.Feature) || hello.AccessRole != "operator" {
		return fail(errors.New("selected runner requires manifest-project support and operator access"))
	}
	if action == "list" {
		out, err := c.Workspaces(ctx)
		if err != nil {
			return fail(err)
		}
		return output(out)
	}
	if action == "artifacts" {
		out, err := c.WorkspaceArtifacts(ctx)
		if err != nil {
			return fail(err)
		}
		return output(out)
	}
	if action == "artifact-export" {
		if len(artifacts) != 1 || *exportPath == "" {
			return fail(errors.New("artifact-export requires one --artifact and a new --output file"))
		}
		f, err := os.OpenFile(*exportPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if err != nil {
			return fail(err)
		}
		n, err := c.WorkspaceExportArtifact(ctx, artifacts[0], f)
		if err == nil {
			err = f.Sync()
		}
		err = errors.Join(err, f.Close())
		if err != nil {
			_ = os.Remove(*exportPath)
			return fail(err)
		}
		return output(map[string]any{"output": *exportPath, "sha256": artifacts[0], "bytes": n})
	}
	if action == "observe" {
		out, err := c.WorkspaceObserve(ctx, *project)
		if err != nil {
			return fail(err)
		}
		return output(out)
	}
	if action == "status" || action == "export" {
		out, err := c.Workspace(ctx, *project)
		if err != nil {
			return fail(err)
		}
		if action == "export" {
			return output(out.Manifest)
		}
		return output(out)
	}
	if action == "operation" {
		out, err := c.WorkspaceOperation(ctx, *project, *request)
		if err != nil {
			return fail(err)
		}
		return output(out)
	}
	waitFor := func(id string) int {
		for {
			op, err := c.WorkspaceOperation(ctx, *project, id)
			if err != nil {
				return fail(err)
			}
			if op.Status != "queued" && op.Status != "running" {
				code := output(op)
				if code != 0 {
					return code
				}
				if op.Status != "succeeded" {
					return 1
				}
				return 0
			}
			select {
			case <-ctx.Done():
				return fail(fmt.Errorf("wait ended; operation %s is retained: %w", id, ctx.Err()))
			case <-time.After(time.Second):
			}
		}
	}
	if *resume {
		if *request == "" {
			return fail(errors.New("--resume requires the original --request-id"))
		}
		return waitFor(*request)
	}
	if action == "up" && !useManifest && hasOverrides {
		state, err := c.Workspace(ctx, *project)
		if err != nil {
			return fail(err)
		}
		for _, member := range state.Members {
			if len(members) == 0 || slices.Contains(members, member.Config.ID) {
				overrides[member.Config.ID] = settings
			}
		}
	}
	if *request == "" {
		var b [16]byte
		if _, err = rand.Read(b[:]); err != nil {
			return fail(err)
		}
		*request = "op-" + hex.EncodeToString(b[:])
	}
	if !seen["revision"] {
		state, err := c.Workspace(ctx, *project)
		if err == nil {
			*revision = state.Revision
		} else {
			var remote *client.RemoteError
			if !errors.As(err, &remote) || remote.Status != 404 {
				return fail(err)
			}
		}
	}
	if action == "checkpoint-restore" && hasOverrides {
		state, err := c.Workspace(ctx, *project)
		if err != nil {
			return fail(err)
		}
		found := false
		for _, cp := range state.Checkpoints {
			if cp.Name == *checkpoint {
				manifest = cp.Manifest
				found = true
				break
			}
		}
		if !found {
			return fail(errors.New("checkpoint not found"))
		}
		for _, member := range manifest.Ships {
			if len(members) == 0 || slices.Contains(members, member.ID) {
				overrides[member.ID] = settings
			}
		}
	}
	in := workspace.Request{Project: *project, Action: action, RequestID: *request, ExpectedRevision: *revision, Overrides: overrides, Members: members, Parallel: *parallel, Checkpoint: *checkpoint, Name: *name, Source: *source, SourceProject: *sourceProject, SourceMember: *sourceMember, Stop: *stop, Acknowledged: *ack, Desks: strings.Split(*desks, ","), Recipe: *recipe}
	in.Artifacts = artifacts
	if action == "budget" {
		state, err := c.Workspace(ctx, *project)
		if err != nil {
			return fail(err)
		}
		b := state.Manifest.Budgets
		if seen["budget-memory-gib"] {
			b.MemoryGiB = *budgetMemory
		}
		if seen["budget-cpu-cores"] {
			b.CPUCores = *budgetCPU
		}
		if seen["budget-disk-gib"] {
			b.DiskGiB = *budgetDisk
		}
		if !seen["budget-memory-gib"] && !seen["budget-cpu-cores"] && !seen["budget-disk-gib"] {
			return fail(errors.New("budget requires at least one threshold setting"))
		}
		in.Budgets = &b
	}
	if *metadata != "" {
		if err = json.Unmarshal([]byte(*metadata), &in.Metadata); err != nil {
			return fail(err)
		}
	}
	if useManifest {
		root, err := os.OpenRoot(filepath.Dir(absolute))
		if err != nil {
			return fail(err)
		}
		defer root.Close()
		// Operation overrides are staged with the manifest, then kept separate
		// so the recorded precedence is unchanged.
		staged, err := projectmanifest.Stage(ctx, manifest, root, c.WorkspaceStage)
		if err != nil {
			return fail(err)
		}
		in.Manifest = &staged
	}
	if len(in.Overrides) > 0 {
		root, err := os.OpenRoot(filepath.Dir(absolute))
		if err != nil {
			return fail(err)
		}
		defer root.Close()
		for id, setting := range in.Overrides {
			if setting.Runtime != nil && setting.Runtime.Binary != nil {
				a, err := projectmanifest.StageArtifact(ctx, *setting.Runtime.Binary, root, c.WorkspaceStage)
				if err != nil {
					return fail(err)
				}
				r := *setting.Runtime
				r.Binary = &a
				setting.Runtime = &r
				in.Overrides[id] = setting
			}
		}
	}
	if action == "pill-register" {
		a := projectmanifest.Artifact{Source: *source}
		directory := filepath.Dir(absolute)
		if filepath.IsAbs(*source) {
			directory = filepath.Dir(*source)
			a.Source = filepath.Base(*source)
		}
		root, err := os.OpenRoot(directory)
		if err != nil {
			return fail(err)
		}
		defer root.Close()
		a, err = projectmanifest.StageArtifact(ctx, a, root, c.WorkspaceStage)
		if err != nil {
			return fail(err)
		}
		in.Pill = &projectmanifest.Pill{Artifact: a, Kind: *pillKind, Provenance: in.Metadata}
		in.Source = ""
	}
	// Emit the lookup binding before dispatch, including when the POST reply
	// is lost. The caller can always use --resume with this request ID.
	if code := output(map[string]any{"project": in.Project, "request_id": in.RequestID, "expected_revision": in.ExpectedRevision, "status": "submitting"}); code != 0 {
		return code
	}
	accepted, err := c.WorkspaceSubmit(ctx, in)
	if err != nil {
		return fail(err)
	}
	if code := output(accepted); code != 0 {
		return code
	}
	if !*wait {
		return 0
	}
	return waitFor(in.RequestID)
}
