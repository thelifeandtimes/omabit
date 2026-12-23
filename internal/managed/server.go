package managed

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"git.thechristophgroup.org/thelifeandtimes/omabit/internal/access"
	"git.thechristophgroup.org/thelifeandtimes/omabit/internal/buildmeta"
	"git.thechristophgroup.org/thelifeandtimes/omabit/internal/ownerhost"
	"git.thechristophgroup.org/thelifeandtimes/omabit/internal/pierstore"
	"git.thechristophgroup.org/thelifeandtimes/omabit/internal/protocol"
	"git.thechristophgroup.org/thelifeandtimes/omabit/internal/recording"
	candidate "git.thechristophgroup.org/thelifeandtimes/omabit/internal/runtimecandidate"
	"git.thechristophgroup.org/thelifeandtimes/omabit/internal/runtimequalify"
	"git.thechristophgroup.org/thelifeandtimes/omabit/internal/workspace"
)

type backend interface {
	Apply(context.Context, string, runtimequalify.ManagedState, func(runtimequalify.ManagedState) error) (runtimequalify.ManagedState, runtimequalify.ManagedObservation, error)
	Observe(context.Context, runtimequalify.ManagedState) (runtimequalify.ManagedState, runtimequalify.ManagedObservation, error)
}

type recordingBackend interface {
	ApplyWithRecording(context.Context, string, runtimequalify.ManagedState, func(runtimequalify.ManagedState) error, runtimequalify.ManagedRecordingLifecycle) (runtimequalify.ManagedState, runtimequalify.ManagedObservation, error)
}

type realBackend struct{}

func (realBackend) Apply(ctx context.Context, action string, state runtimequalify.ManagedState, persist func(runtimequalify.ManagedState) error) (runtimequalify.ManagedState, runtimequalify.ManagedObservation, error) {
	return runtimequalify.ApplyManaged(ctx, action, state, persist)
}
func (realBackend) Observe(ctx context.Context, state runtimequalify.ManagedState) (runtimequalify.ManagedState, runtimequalify.ManagedObservation, error) {
	return runtimequalify.ObserveManaged(ctx, state)
}

func (realBackend) ApplyWithRecording(ctx context.Context, action string, state runtimequalify.ManagedState, persist func(runtimequalify.ManagedState) error, lifecycle runtimequalify.ManagedRecordingLifecycle) (runtimequalify.ManagedState, runtimequalify.ManagedObservation, error) {
	return runtimequalify.ApplyManagedWithRecording(ctx, action, state, persist, lifecycle)
}

// Server serves only the private local management API. Its host/state lock must
// outlive it. Close stops management workers, not the independently running ships.
type Server struct {
	s                         *store
	b                         backend
	ctx                       context.Context
	cancel                    context.CancelFunc
	wg                        sync.WaitGroup
	mu                        sync.Mutex
	deskStageMu               sync.Mutex
	closing                   bool
	workGate                  chan struct{}
	failed                    atomic.Bool
	uid                       uint32
	keys                      string
	bootID                    string
	updateFence               managementFence
	updateBulk, updateWorkers int
	executableSHA256          string
	hostCompatibility         hostCompatibilityCache
	recording                 func(protocol.Operation) runtimequalify.ManagedRecordingLifecycle
	recordingPreflight        func(context.Context, protocol.Operation) error
	recordingCapacity         func(context.Context, string) (recording.Capacity, error)
	projectAllocations        map[string]projectAllocationSample
	projectAllocationActive   bool
	workspaces                *workspace.Manager
	workspaceBusy             map[string]int // guarded by mu
}

func New(dir string) (*Server, error) { return newServer(dir, realBackend{}, 10*time.Second) }

// NewWithAccess enables authentication-derived SSH grants on the private socket.
func NewWithAccess(dir, keys string) (*Server, error) {
	r, err := New(dir)
	if err == nil {
		r.keys = keys
	}
	return r, err
}

func newServer(dir string, b backend, interval time.Duration) (*Server, error) {
	return newServerMode(dir, b, interval, false)
}

func NewDevelopmentWithAccess(dir, keys string) (*Server, error) {
	r, err := newServerMode(dir, realBackend{}, 10*time.Second, true)
	if err == nil {
		r.keys = keys
	}
	return r, err
}

func newServerMode(dir string, b backend, interval time.Duration, comets bool) (*Server, error) {
	return newServerWithStartup(dir, b, interval, comets, "")
}

func newServerWithStartup(dir string, b backend, interval time.Duration, comets bool, bootID string) (*Server, error) {
	return newServerConfigured(dir, b, interval, comets, bootID, nil)
}

// Configuration finishes before any observation, startup or schedule goroutine.
// The nil configuration is the existing, unrecorded server behavior.
func newServerConfigured(dir string, b backend, interval time.Duration, comets bool, bootID string, configure func(*Server) error) (*Server, error) {
	s, err := openStore(dir)
	if err != nil {
		return nil, err
	}
	if ports, ok := b.(interface{ PortAvailable(string, uint16) bool }); ok {
		s.portAvailable = ports.PortAvailable
	}
	if storage, ok := b.(storageActionsBackend); ok {
		s.validateStorage = func(path string) error {
			id, _ := pierstore.Split(path)
			if id == "" {
				return nil
			}
			roots, err := storage.StorageRoots()
			if err != nil {
				return conflict("storage_unavailable", err.Error())
			}
			for _, root := range roots {
				if root.ID == id {
					return nil
				}
			}
			return bad("unknown storage location; add it in Storage locations before selecting it")
		}
	}
	if comets {
		s.mode = DevelopmentMode
	} else {
		all, err := instances(s.db)
		if err != nil {
			s.close()
			return nil, err
		}
		for _, v := range all {
			if v.Runtime.Comet != nil {
				s.close()
				return nil, errors.New("registered comets require serve-development; fake-only mode refuses this state")
			}
		}
	}
	if err := s.reconcileInterrupted(); err != nil {
		s.close()
		return nil, err
	}
	if err := s.reconcileDeskOperations(); err != nil {
		s.close()
		return nil, err
	}
	fence, err := loadManagementFence(s)
	if err != nil {
		s.close()
		return nil, err
	}
	digest, err := executableDigest()
	if err != nil {
		s.close()
		return nil, err
	}
	var resume []storedInstance
	if bootID != "" {
		if !bootIDPattern.MatchString(bootID) {
			s.close()
			return nil, errors.New("invalid host boot identity")
		}
		s.bootID = bootID
		// Retain reboot eligibility before observations, including while fenced.
		// Candidate bookkeeping never dispatches; resumeStartup gates admission.
		resume, err = s.startupCandidates()
		if err != nil {
			s.close()
			return nil, err
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	r := &Server{s: s, b: b, ctx: ctx, cancel: cancel, workGate: make(chan struct{}, 1), uid: uint32(os.Geteuid()), bootID: bootID}
	r.updateFence, r.executableSHA256 = fence, digest
	if b, ok := b.(workspaceBackend); ok {
		r.workspaces, err = workspace.Open(filepath.Join(dir, "workspaces"), s.runnerID, b.WorkspaceEngine)
		if err != nil {
			cancel()
			s.close()
			return nil, err
		}
		r.workspaces.OperationGate = r.beginWorkspaceOperation
		s.workspaceStates = r.workspaces.List
	}
	if configure != nil {
		if err := configure(r); err != nil {
			if r.workspaces != nil {
				r.workspaces.Close()
			}
			cancel()
			s.close()
			return nil, err
		}
	}
	if len(resume) > 0 {
		r.wg.Add(1)
		go r.resumeStartup(resume, interval)
	}
	r.wg.Add(1)
	go r.poll(interval)
	r.wg.Add(1)
	go r.scheduleLoop()
	return r, nil
}

func (r *Server) Close() error {
	r.mu.Lock()
	r.closing = true
	r.cancel()
	r.mu.Unlock()
	if r.workspaces != nil {
		r.workspaces.Close()
	}
	r.wg.Wait()
	return r.s.close()
}

func (r *Server) poll(interval time.Duration) {
	defer r.wg.Done()
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		if r.ctx.Err() != nil {
			return
		}
		all, err := instances(r.s.db)
		if err != nil {
			r.failed.Store(true)
			return
		}
		var batch sync.WaitGroup
		for _, v := range all {
			if v.Public.ActiveOperationID != "" {
				continue
			}
			batch.Add(1)
			go func(v storedInstance) {
				defer batch.Done()
				ctx, cancel := context.WithTimeout(r.ctx, 20*time.Second)
				defer cancel()
				state, observation, err := r.b.Observe(ctx, v.Runtime)
				if r.ctx.Err() != nil {
					return
				}
				if err != nil {
					state = v.Runtime
					observation = runtimequalify.ManagedObservation{State: "unknown", Health: "unknown", RecoveryRequired: true}
					observation.Error = err.Error()
					if len(observation.Error) > 1024 {
						observation.Error = observation.Error[:1024]
					}
					if errors.Is(err, runtimequalify.ErrHostCompatibility) {
						observation.RecoveryRequired = runtimequalify.RecoveryRequiredOnCompatibility(state, v.Public.RecoveryRequired)
					}
				}
				if err := r.s.observe(v, state, observation); err != nil {
					r.failed.Store(true)
				}
			}(v)
		}
		batch.Wait()
		select {
		case <-r.ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (r *Server) launch(op protocol.Operation) {
	// Caller holds r.mu across journal acceptance and worker registration.
	r.updateWorkers++
	r.wg.Add(1)
	go func() {
		defer r.wg.Done()
		defer func() { r.mu.Lock(); r.updateWorkers--; r.mu.Unlock() }()
		if strings.HasSuffix(op.Kind, "-handoff") || op.Kind == "delete-pier" || op.Kind == "recover-import" || op.Kind == protocol.ImportRestoreFeature || op.Kind == "import-pier" || op.Kind == "start" || op.Kind == "startup-resume" || op.Kind == "move-pier" || op.Kind == "enroll-pier" || op.Kind == "pack" || op.Kind == "meld" || op.Kind == "roll" || op.Kind == "prune-epochs" || op.Kind == "import-fake" || routineKind(op.Kind) {
			select {
			case r.workGate <- struct{}{}:
				defer func() { <-r.workGate }()
			case <-r.ctx.Done():
				return // restart marks the durably queued job interrupted
			}
		}
		actual, instance, err := r.s.beginOperation(op.ID)
		if err != nil {
			var admission *fault
			if errors.As(err, &admission) && admission.problem.Code == "host_recovery_required" {
				// This is a failed runtime admission, not a broken state store.
				// Finish the queued request without dispatching it; cleanup jobs
				// must remain usable and replay must retain this outcome.
				if err := r.s.finish(actual, instance.Runtime, runtimequalify.ManagedObservation{}, err, false); err != nil {
					r.failed.Store(true)
				}
				return
			}
			r.failed.Store(true)
			return
		}
		if routineKind(actual.Kind) && !r.routineAuthorized(actual.Actor) {
			if err := r.s.finish(actual, instance.Runtime, runtimequalify.ManagedObservation{}, errors.New("routine owner no longer has operator access"), false); err != nil {
				r.failed.Store(true)
			}
			return
		}
		persist := func(state runtimequalify.ManagedState) error {
			if err := r.s.runtimeUpdate(actual.InstanceID, actual.ID, state); err != nil {
				r.failed.Store(true)
				return errors.New("resource intent journal failed; operation stopped")
			}
			return nil
		}
		state, observation := instance.Runtime, runtimequalify.ManagedObservation{}
		if r.recording != nil && (actual.Kind == "start" || actual.Kind == "startup-resume" || actual.Kind == "stop") {
			if b, ok := r.b.(recordingBackend); ok {
				if r.recordingPreflight != nil {
					err = r.recordingPreflight(r.ctx, actual)
				}
				if err == nil {
					state, observation, err = b.ApplyWithRecording(r.ctx, actual.Kind, state, persist, r.recording(actual))
				}
			} else {
				err = errors.New("selected backend does not support recording lifecycle")
			}
		} else {
			state, observation, err = r.b.Apply(r.ctx, actual.Kind, state, persist)
		}
		if err := r.s.finish(actual, state, observation, err, r.ctx.Err() != nil); err != nil {
			r.failed.Store(true)
		}
	}()
}

type peerKey struct{}

func peerActor(ctx context.Context) (uint32, bool) {
	uid, ok := ctx.Value(peerKey{}).(uint32)
	return uid, ok
}

func (r *Server) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	w.Header().Set(protocol.Header, strconv.Itoa(protocol.Version))
	w.Header().Set("Cache-Control", "no-store")
	uid, ok := peerActor(req.Context())
	if !ok || (uid != r.uid && uid != 0) {
		r.respondError(w, &fault{403, protocol.APIError{Code: "unauthorized_peer", Message: "local management requires an authenticated Unix peer"}})
		return
	}
	if req.Header.Get("Origin") != "" {
		r.respondError(w, &fault{403, protocol.APIError{Code: "origin_not_allowed", Message: "runner RPC does not accept browser origins"}})
		return
	}
	if req.URL.Path == protocol.ManagementUpdatePath {
		if ownerhost.Development() {
			r.respondError(w, &fault{403, protocol.APIError{Code: "development_update_disabled", Message: "Update the separate development artifacts explicitly; host installers are unavailable here"}})
			return
		}
		_, attributed := req.Header[http.CanonicalHeaderKey(access.Header)]
		if uid != 0 || attributed {
			r.respondError(w, &fault{403, protocol.APIError{Code: "local_installer_required", Message: "management activation requires a direct local root Unix peer"}})
			return
		}
		if req.Header.Get(protocol.Header) != strconv.Itoa(protocol.Version) {
			r.respondError(w, &fault{426, protocol.APIError{Code: "protocol_mismatch", Message: "management update requires protocol 1"}})
			return
		}
		r.serveManagementUpdate(w, req)
		return
	}
	actor := fmt.Sprintf("local-uid:%d", uid)
	role := "operator"
	if values, present := req.Header[http.CanonicalHeaderKey(access.Header)]; present {
		if len(values) != 1 || r.keys == "" {
			r.respondError(w, &fault{403, protocol.APIError{Code: "ssh_access_denied", Message: "SSH grants are not available"}})
			return
		}
		grant, err := access.Load(r.keys, values[0])
		if err != nil || !grant.Allows(req.Method, req.URL.Path) {
			r.respondError(w, &fault{403, protocol.APIError{Code: "ssh_access_denied", Message: "SSH grant does not permit this request"}})
			return
		}
		actor = "ssh-key:" + grant.Fingerprint
		role = grant.Role
	}
	if req.Method == http.MethodGet && req.URL.Path == "/hello" {
		features := []string{"snapshot", "create-fake", "configuration-revisions", "durable-operations", "local-peer-credentials", "offline-pack", "offline-meld", "offline-roll", "container-resources", "container-cpu", "epoch-inventory", "epoch-prune-genesis", "epoch-prune-prefix"}
		if r.recording != nil {
			features = append(features, "runtime-recording-pilot-v1")
		}
		if _, ok := r.b.(recordingReadBackend); ok {
			features = append(features, protocol.RecordingReadFeature)
		}
		if _, ok := r.b.(recordingExportBackend); ok {
			features = append(features, protocol.RecordingExportFeature)
		}
		features = append(features, "maintenance-schedules", protocol.RecordingControlFeature)
		features = append(features, r.projectAllocationFeatures()...)
		if r.workspaces != nil {
			features = append(features, workspace.Feature)
			if _, ok := r.b.(workspaceDeskBackend); ok {
				features = append(features, workspace.DeskFeature)
			}
		}
		features = append(features, protocol.RunnerBuildIdentityFeature, protocol.ProjectStopRecoveryFeature, protocol.CreationReplayFeature, protocol.ProjectInventoryFeature, protocol.ProjectStatusFeature, protocol.ProjectRecoveryCheckpointFeature, protocol.ProjectRecoverySourceFeature, protocol.ProjectRegistrationFeature, protocol.PrivateChainRegistrationFeature, protocol.PrivateChainInventoryFeature)
		features = append(features, r.projectActionFeatures()...)
		if _, ok := r.b.(projectDependenciesBackend); ok {
			features = append(features, protocol.ProjectDependenciesFeature)
		}
		features = append(features, r.projectRecoveryActionFeatures()...)
		if !ownerhost.Development() {
			features = append(features, protocol.ManagementUpdateFeature)
		}
		features = append(features, protocol.HostCompatibilityFeature, protocol.AppPolicyFeature, protocol.DeskSettingsFeature, protocol.DeskStageFeature, protocol.GrubberyAppReceiptsFeature)
		features = append(features, protocol.GrubberyRuntimeReceiptsFeature)
		if r.grubberyRuntimeRecoveryAvailable() {
			features = append(features, protocol.GrubberyRuntimeRecoveryFeature)
		}
		if r.grubberyAppSourceAvailable() {
			features = append(features, protocol.GrubberyAppSourceFeature)
		}
		if _, ok := r.b.(deskBackend); ok {
			features = append(features, protocol.ShipRoutesFeature, protocol.ShipRouteCodeFeature)
			features = append(features, protocol.DeskCreateFeature, protocol.DeskSourceExportFeature, protocol.DeskDiscoveryFeature, protocol.DeskSourceFeature, protocol.DeskCommitFeature, protocol.DeskApplicationFeature, protocol.DeskReleaseFeature, protocol.DeskAdoptionFeature, protocol.DeskReceiverFeature, protocol.DeskFrontendFeature)
		}
		features = append(features, "fake-ship-options", "host-port-suggestion")
		if p, err := ownerhost.Current(); err == nil && p != nil {
			features = append(features, "owner-user-runtime", "human-pier-storage")
		}
		if _, ok := r.b.(storageActionsBackend); ok {
			features = append(features, "storage-locations", "import-pier", "delete-pier", "recover-import")
		}
		if _, ok := r.b.(importRestoreBackend); ok {
			features = append(features, protocol.ImportRestoreFeature)
		}
		if _, ok := r.b.(storageBackend); ok {
			features = append(features, "bootstrap-selection")
			features = append(features, "pier-storage", protocol.RuntimeSettingsFeature, protocol.NativeControlAllShipsFeature, protocol.ContainerResourcesFeature, protocol.ExtendedContainerResourcesFeature)
			features = append(features, "host-handoff", protocol.RuntimeSettingsHandoffFeature)
			if r.s.mode == DevelopmentMode {
				features = append(features, "key-boot", "key-boot-options", "livenet-import")
			}
		}
		if r.bootID != "" {
			features = append(features, "startup-resume", "unclean-reboot-resume")
		}
		if r.s.mode == DevelopmentMode {
			features = append(features, "create-comet", "comet-compaction", "comet-epochs", "comet-prune-prefix")
			if _, ok := r.b.(amesPublicationBackend); ok {
				features = append(features, protocol.AmesPublicationFeature)
			}
		}
		if _, ok := r.b.(codeBackend); ok {
			features = append(features, "login-code")
		}
		if _, ok := r.b.(logsBackend); ok {
			features = append(features, "runtime-logs")
		}
		if _, ok := r.b.(guidedImportBackend); ok {
			features = append(features, "guided-pier-import", "named-pier-directories")
		}
		if _, ok := r.b.(importBackend); ok {
			features = append(features, "import-qualified-fake")
		}
		if r.keys != "" {
			features = append(features, "ssh-key-grants")
		}
		var profiles []candidate.Profile
		if _, ok := r.b.(runtimeProfilesBackend); ok {
			features = append(features, protocol.RuntimeProfilesFeature, protocol.RuntimeTransitionFeature)
			profiles = candidate.Catalogue()
		}
		respond(w, 200, protocol.Hello{RuntimeChannels: candidate.Channels(), RuntimeProfiles: profiles, Build: buildmeta.Current(r.executableSHA256), StateSchema: StateSchemaVersion, ProtocolVersion: protocol.Version, RunnerID: r.s.runnerID, Mode: r.s.mode, Features: features, Actor: actor, AccessRole: role})
		return
	}
	if req.Header.Get(protocol.Header) != strconv.Itoa(protocol.Version) {
		r.respondError(w, &fault{426, protocol.APIError{Code: "protocol_mismatch", Message: "send Urbit-Runner-Protocol: 1"}})
		return
	}
	if req.URL.Path == protocol.HostCompatibilityPath {
		r.serveHostCompatibility(w, req)
		return
	}
	if req.URL.Path == workspace.APIPath || strings.HasPrefix(req.URL.Path, workspace.APIPath+"/") {
		r.serveWorkspaces(w, req, actor, role)
		return
	}
	if req.URL.Path == protocol.ProjectDependenciesPath {
		r.serveProjectDependencies(w, req, role)
		return
	}
	if req.URL.Path == protocol.PillUploadPath {
		if err := r.beginUpdateBulk(); err != nil {
			r.respondError(w, err)
			return
		}
		defer r.endUpdateBulk()
		if r.ctx.Err() != nil || r.failed.Load() {
			r.respondError(w, conflict("runner_unavailable", "runner is unavailable"))
			return
		}
		r.stagePill(w, req, role)
		return
	}
	if req.URL.Path == protocol.DeskStagesPath || strings.HasPrefix(req.URL.Path, protocol.DeskStagesPath+"/") {
		if err := r.beginUpdateBulk(); err != nil {
			r.respondError(w, err)
			return
		}
		defer r.endUpdateBulk()
		r.serveDeskStage(w, req, actor, role)
		return
	}
	if project, parent, kind, ok := protocol.ProjectRecoveryActionIDs(req.URL.Path); ok && req.Method == http.MethodPost {
		r.serveProjectRecoveryAction(w, req, actor, role, project, parent, kind)
		return
	}
	if project, ok := protocol.ProjectActionID(req.URL.Path); ok && req.Method == http.MethodPost {
		r.serveProjectAction(w, req, actor, role, project)
		return
	}
	if project, member, operation, probe, ok := protocol.ProjectMemberDiagnosisIDs(req.URL.Path); ok && req.Method == http.MethodGet {
		r.serveProjectMemberDiagnosis(w, req, actor, role, project, member, operation, probe)
		return
	}
	if project, ok := protocol.ProjectStopReconcileID(req.URL.Path); ok && req.Method == http.MethodPost {
		r.serveProjectStopReconcile(w, req, actor, role, project)
		return
	}
	if id, ok := protocol.ProjectRecoverySourceID(req.URL.Path); ok && req.Method == http.MethodGet {
		v, err := r.s.projectRecoverySource(req.Context(), id)
		if err != nil {
			r.respondError(w, err)
			return
		}
		respond(w, http.StatusOK, v)
		return
	}
	if project, operation, ok := protocol.ProjectRecoveryCheckpointIDs(req.URL.Path); ok && req.Method == http.MethodGet {
		checkpoint, err := r.s.projectRecoveryCheckpoint(req.Context(), project, operation)
		if err != nil {
			r.respondError(w, err)
			return
		}
		respond(w, http.StatusOK, checkpoint)
		return
	}
	if project, ok := protocol.ProjectStatusID(req.URL.Path); ok && req.Method == http.MethodGet {
		status, err := r.s.projectStatus(req.Context(), project)
		if err != nil {
			r.respondError(w, err)
			return
		}
		respond(w, http.StatusOK, status)
		return
	}
	if req.Method == http.MethodGet && req.URL.Path == protocol.PrivateChainProjectsPath {
		inventory, err := r.s.privateProjectInventory(req.Context())
		if err != nil {
			r.respondError(w, err)
			return
		}
		respond(w, http.StatusOK, inventory)
		return
	}
	if req.Method == http.MethodGet && req.URL.Path == protocol.ProjectInventoryPath {
		inventory, err := r.s.projectInventory(req.Context())
		if err != nil {
			r.respondError(w, err)
			return
		}
		respond(w, http.StatusOK, inventory)
		return
	}
	if req.Method == http.MethodPost && req.URL.Path == protocol.ProjectAllocationPath {
		r.serveProjectAllocation(w, req, role)
		return
	}
	if req.Method == http.MethodPost && (req.URL.Path == protocol.RecordingControlStatusPath || req.URL.Path == protocol.RecordingControlApplyPath || req.URL.Path == protocol.RecordingControlLookupPath) {
		r.serveRecordingControls(w, req, actor, role)
		return
	}
	if req.Method == http.MethodPost && (req.URL.Path == protocol.RecordingExportManifestPath || req.URL.Path == protocol.RecordingExportPartPath) {
		r.serveRecordingExport(w, req, role)
		return
	}
	if req.Method == http.MethodPost && (req.URL.Path == protocol.RecordingCatalogPath || req.URL.Path == protocol.RecordingPagePath) {
		r.serveRecordings(w, req, role)
		return
	}
	if strings.HasPrefix(req.URL.Path, "/v1/runtime-profiles/") {
		r.serveRuntimeProfile(w, req, role)
		return
	}
	if req.Method == http.MethodGet && req.URL.Path == "/v1/snapshot" {
		snapshot, err := r.s.snapshot()
		if err != nil {
			r.respondError(w, err)
			return
		}
		if r.failed.Load() {
			snapshot.Incidents = append(snapshot.Incidents, protocol.Incident{ID: "state-store", Code: "state_store_error", Message: "state journal failed; mutations are disabled until the store is reviewed", Active: true, ObservedAt: time.Now().UTC()})
		}
		r.attachProjectFleet(req.Context(), &snapshot)
		snapshot.Piers = r.pierCatalogue(req.Context())
		attachNativeControlPaths(&snapshot)
		respond(w, 200, snapshot)
		return
	}
	if strings.HasPrefix(req.URL.Path, "/v1/handoffs") || strings.HasSuffix(req.URL.Path, "/handoff") {
		if _, ok := r.b.(storageBackend); !ok {
			r.respondError(w, bad("host handoff is unavailable on this runner"))
			return
		}
	}
	if protocol.HandoffDataPath(req.URL.Path) {
		if err := r.beginUpdateBulk(); err != nil {
			r.respondError(w, err)
			return
		}
		defer r.endUpdateBulk()
		r.handoffData(w, req, actor, role, strings.Split(req.URL.Path, "/")[3])
		return
	}
	if protocol.GrubberyRuntimeLiveEndpoint(req.Method, req.URL.Path) {
		r.serveGrubberyRuntimeRecovery(w, req, actor, role)
		return
	}
	if strings.HasPrefix(req.URL.Path, protocol.GrubberyRuntimeRecoveriesPath+"/") {
		r.serveGrubberyRuntimeReceipt(w, req, role)
		return
	}
	if protocol.GrubberyAppSourceEndpoint(req.Method, req.URL.Path) {
		r.serveGrubberyAppSource(w, req, actor, role)
		return
	}
	if strings.HasPrefix(req.URL.Path, protocol.GrubberyAppOperationsPath+"/") {
		r.serveGrubberyAppReceipt(w, req, role)
		return
	}
	if req.Method == http.MethodGet && strings.HasPrefix(req.URL.Path, protocol.DeskOperationsPath+"/") {
		r.serveDeskReceipt(w, req, role)
		return
	}
	if strings.HasPrefix(req.URL.Path, protocol.DeskOperationsPath+"/") && strings.HasSuffix(req.URL.Path, "/reconcile") {
		r.serveDeskReconciliation(w, req, actor, role)
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closing || r.failed.Load() {
		r.respondError(w, &fault{503, protocol.APIError{Code: "runner_unavailable", Message: "runner is stopping or state storage needs review"}})
		return
	}
	if r.updateFence.Held && req.Method != http.MethodGet {
		r.respondError(w, conflict("management_quiesced", "management update holds admission; resume the activation journal"))
		return
	}
	if req.URL.Path == protocol.AppPolicyPath {
		r.serveAppPolicy(w, req, actor, role)
		return
	}
	if req.URL.Path == protocol.ShipRoutesPath {
		r.serveShipRoutes(w, req, actor, role)
		return
	}
	if req.URL.Path == protocol.ShipRouteCodePath {
		r.serveShipRouteCode(w, req, actor, role)
		return
	}
	if req.URL.Path == protocol.DeskSettingsPath {
		r.serveDeskSettings(w, req, actor, role)
		return
	}
	if req.URL.Path == protocol.DeskSourceExportPath {
		r.serveDeskSourceExport(w, req, role)
		return
	}
	if req.URL.Path == protocol.DeskSourcePath {
		r.serveDeskSource(w, req, role)
		return
	}
	if req.URL.Path == protocol.DeskDiscoveryPath {
		r.serveDeskDiscovery(w, req, role)
		return
	}
	if req.URL.Path == protocol.DeskDeploymentReviewPath {
		r.serveDeskDeploymentReview(w, req, actor, role)
		return
	}
	if req.URL.Path == protocol.DeskCommitPath {
		r.serveDeskCommit(w, req, actor, role)
		return
	}
	if req.URL.Path == protocol.DeskAdoptionReviewPath {
		r.serveDeskAdoptionReview(w, req, actor, role)
		return
	}
	if req.URL.Path == protocol.DeskAdoptionPath {
		r.serveDeskAdoption(w, req, actor, role)
		return
	}
	if req.URL.Path == protocol.DeskReleaseReviewPath {
		r.serveDeskReleaseReview(w, req, role)
		return
	}
	if req.URL.Path == protocol.DeskFrontendReviewPath {
		r.serveDeskFrontendReview(w, req, actor, role)
		return
	}
	if req.URL.Path == protocol.DeskFrontendsPath {
		r.serveDeskFrontend(w, req, actor, role)
		return
	}
	if req.URL.Path == protocol.DeskReceiverReviewPath {
		r.serveDeskReceiverReview(w, req, role)
		return
	}
	if req.URL.Path == protocol.DeskReceiverStatusPath {
		r.serveDeskReceiverStatus(w, req, role)
		return
	}
	if req.URL.Path == protocol.DeskReceiversPath {
		r.serveDeskReceiver(w, req, actor, role)
		return
	}
	if req.URL.Path == protocol.DeskReleasePath {
		r.serveDeskRelease(w, req, actor, role)
		return
	}
	if req.URL.Path == protocol.DeskApplicationPath {
		r.serveDeskApplication(w, req, role)
		return
	}
	if req.URL.Path == protocol.DeskObservationPath {
		r.serveDeskObservation(w, req, role)
		return
	}
	if req.URL.Path == protocol.DeskOperationsPath {
		r.serveDeskOperation(w, req, actor, role)
		return
	}
	if req.Method == http.MethodGet && req.URL.Path == "/v1/port-suggestion" {
		if role != "operator" {
			r.respondError(w, &fault{403, protocol.APIError{Code: "operator_required", Message: "port checks require operator access"}})
			return
		}
		port, err := r.s.suggestHTTPPort(req.Context())
		if err != nil {
			r.respondError(w, err)
			return
		}
		respond(w, 200, protocol.PortSuggestion{RunnerID: r.s.runnerID, HTTPPort: port, ContainerPort: 8080, ObservedAt: time.Now().UTC()})
		return
	}
	if req.Method == http.MethodPost && req.URL.Path == protocol.PrivateChainProjectsPath {
		r.servePrivateProjectRegistration(w, req, actor, role)
		return
	}
	if req.Method == http.MethodPost && req.URL.Path == protocol.ProjectInventoryPath {
		r.serveProjectRegistration(w, req, actor, role)
		return
	}
	if req.Method == "POST" && req.URL.Path == "/v1/handoffs" {
		r.receiveHandoff(w, req, actor, role)
		return
	}
	if strings.HasPrefix(req.URL.Path, "/v1/handoffs/") {
		parts := strings.Split(req.URL.Path, "/")
		if (len(parts) == 4 || len(parts) == 5) && fullHandoffID(parts[3]) {
			verb := ""
			if len(parts) == 5 {
				verb = parts[4]
			}
			r.handoffControl(w, req, actor, role, parts[3], verb)
			return
		}
	}
	if req.URL.Path == "/v1/imports" {
		r.serveImports(w, req, actor, role)
		return
	}
	if req.URL.Path == "/v1/piers" {
		r.servePiers(w, req, actor, role)
		return
	}
	if req.URL.Path == "/v1/storage-roots" || req.URL.Path == "/v1/pier-import-preview" || req.URL.Path == "/v1/pier-import" {
		r.serveStorageActions(w, req, actor, role)
		return
	}
	if req.URL.Path == "/v1/ships" {
		r.serveCreateShip(w, req, actor, role)
		return
	}
	if req.Method == http.MethodPost && req.URL.Path == "/v1/comets" {
		replayOnly, err := protocol.CreationReplayOnly(req.Header)
		if err != nil {
			r.respondError(w, bad(err.Error()))
			return
		}
		var body protocol.CreateCometRequest
		if err := decode(w, req, &body); err != nil {
			r.respondError(w, err)
			return
		}
		if !body.ConfirmNetwork {
			r.respondError(w, bad("comet registration requires explicit networked-identity acknowledgement"))
			return
		}
		op, replayed, err := r.s.registerKindReplay(actor, body.CreateFakeRequest, nil, true, replayOnly)
		if err != nil {
			r.respondError(w, err)
			return
		}
		status := 201
		if replayed {
			status = 200
		}
		respond(w, status, op)
		return
	}
	if req.Method == http.MethodPost && req.URL.Path == "/v1/instances" {
		replayOnly, err := protocol.CreationReplayOnly(req.Header)
		if err != nil {
			r.respondError(w, bad(err.Error()))
			return
		}
		var body protocol.CreateFakeRequest
		if err := decode(w, req, &body); err != nil {
			r.respondError(w, err)
			return
		}
		op, replay, err := r.s.registerKindReplay(actor, body, nil, false, replayOnly)
		if err != nil {
			r.respondError(w, err)
			return
		}
		status := 201
		if replay {
			status = 200
		}
		respond(w, status, op)
		return
	}
	parts := strings.Split(req.URL.Path, "/")
	if len(parts) != 5 || parts[0] != "" || parts[1] != "v1" || parts[2] != "instances" || !protocol.ValidID(parts[3]) {
		r.respondError(w, &fault{404, protocol.APIError{Code: "not_found", Message: "unknown runner endpoint"}})
		return
	}
	switch {
	case req.Method == http.MethodPost && parts[4] == "restore-import-preview":
		r.serveImportRestorePreview(w, req, role, parts[3])
	case req.Method == http.MethodPost && parts[4] == "publish-ames":
		r.servePublishAmes(w, req, actor, role, parts[3])
	case req.Method == "POST" && parts[4] == "handoff":
		r.prepareHandoff(w, req, actor, role, parts[3])
	case req.Method == http.MethodPost && parts[4] == "logs":
		r.serveLogs(w, req, role, parts[3])
	case parts[4] == "routine":
		r.serveRoutine(w, req, actor, role, parts[3])
	case req.Method == http.MethodPost && parts[4] == "login-code":
		r.loginCode(w, req, actor, role, parts[3])
	case req.Method == http.MethodPut && parts[4] == "configuration":
		var body protocol.ConfigureRequest
		if err := decode(w, req, &body); err != nil {
			r.respondError(w, err)
			return
		}
		if body.ConfirmRuntimeChange {
			if body.Config.RuntimeProfile == "" {
				r.respondError(w, bad("select an explicit runtime profile"))
				return
			}
			if err := r.verifyRuntimeProfile(req.Context(), body.Config.RuntimeProfile); err != nil {
				r.respondError(w, err)
				return
			}
		}
		instance, err := r.s.configure(actor, parts[3], body)
		if err != nil {
			r.respondError(w, err)
			return
		}
		respond(w, 200, instance)
	case req.Method == http.MethodPost && parts[4] == "operations":
		var body protocol.OperationRequest
		if err := decode(w, req, &body); err != nil {
			r.respondError(w, err)
			return
		}
		if body.Kind == protocol.ImportRestoreFeature {
			if _, ok := r.b.(importRestoreBackend); !ok {
				r.respondError(w, bad("update the runner for source restoration"))
				return
			}
		}
		op, replay, err := r.s.accept(actor, parts[3], body)
		if err != nil {
			r.respondError(w, err)
			return
		}
		status := 200
		if !replay {
			r.launch(op)
			status = 202
		}
		respond(w, status, op)
	default:
		r.respondError(w, &fault{404, protocol.APIError{Code: "not_found", Message: "unknown runner endpoint or method"}})
	}
}

func decode(w http.ResponseWriter, req *http.Request, value any) error {
	media, _, err := mime.ParseMediaType(req.Header.Get("Content-Type"))
	if err != nil || media != "application/json" {
		return &fault{415, protocol.APIError{Code: "invalid_content_type", Message: "require application/json"}}
	}
	req.Body = http.MaxBytesReader(w, req.Body, 4096)
	defer req.Body.Close()
	d := json.NewDecoder(req.Body)
	d.DisallowUnknownFields()
	if err := d.Decode(value); err != nil {
		return bad("request must match the JSON schema and 4096-byte limit")
	}
	if err := d.Decode(new(any)); err != io.EOF {
		return bad("require exactly one JSON value")
	}
	return nil
}

func (r *Server) respondError(w http.ResponseWriter, err error) {
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		respond(w, http.StatusRequestTimeout, protocol.ErrorResponse{Error: protocol.APIError{Code: "request_canceled", Message: "request canceled or deadline exceeded; retry independently"}})
		return
	}
	var f *fault
	if errors.As(err, &f) {
		respond(w, f.status, protocol.ErrorResponse{Error: f.problem})
		return
	}
	r.failed.Store(true)
	respond(w, 500, protocol.ErrorResponse{Error: protocol.APIError{Code: "state_store_error", Message: "state journal error; mutations are disabled until reviewed"}})
}

func respond(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
