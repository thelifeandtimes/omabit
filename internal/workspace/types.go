// Package workspace implements manifest-backed fake projects. Runtime choices
// are explicit user policy; ownership and persistent operation identity are not.
package workspace

import (
	"context"
	"time"

	"git.thechristophgroup.org/thelifeandtimes/omabit/internal/projectmanifest"
)

const Feature = "project-workspaces-v1"
const APIPath = "/v1/workspaces"
const Format = 1

type Request struct {
	Project          string                              `json:"project"`
	Action           string                              `json:"action"`
	RequestID        string                              `json:"request_id"`
	ExpectedRevision uint64                              `json:"expected_revision"`
	Manifest         *projectmanifest.Manifest           `json:"manifest,omitempty"`
	Overrides        map[string]projectmanifest.Settings `json:"overrides,omitempty"`
	Members          []string                            `json:"members,omitempty"`
	Checkpoint       string                              `json:"checkpoint,omitempty"`
	Source           string                              `json:"source,omitempty"`
	SourceProject    string                              `json:"source_project,omitempty"`
	SourceMember     string                              `json:"source_member,omitempty"`
	Desks            []string                            `json:"desks,omitempty"`
	Recipe           string                              `json:"recipe,omitempty"`
	Name             string                              `json:"name,omitempty"`
	Pill             *projectmanifest.Pill               `json:"pill,omitempty"`
	Parallel         int                                 `json:"parallel,omitempty"`
	Stop             bool                                `json:"stop,omitempty"`
	Acknowledged     bool                                `json:"acknowledged,omitempty"`
	Metadata         map[string]string                   `json:"metadata,omitempty"`
	Budgets          *projectmanifest.Budget             `json:"budgets,omitempty"`
	Artifacts        []string                            `json:"artifacts,omitempty"`
}

type Operation struct {
	ID         string     `json:"id"`
	Actor      string     `json:"actor"`
	Request    Request    `json:"request"`
	Digest     string     `json:"digest"`
	Status     string     `json:"status"`
	Phase      string     `json:"phase"`
	StartedAt  time.Time  `json:"started_at"`
	FinishedAt *time.Time `json:"finished_at,omitempty"`
	Error      string     `json:"error,omitempty"`
}

type Member struct {
	Config            projectmanifest.Effective `json:"config"`
	ContainerName     string                    `json:"container_name,omitempty"`
	ContainerID       string                    `json:"container_id,omitempty"`
	ImageID           string                    `json:"image_id,omitempty"`
	BootArtifact      *projectmanifest.Artifact `json:"boot_artifact,omitempty"`
	Initialized       bool                      `json:"initialized"`
	State             string                    `json:"state"`
	ExitCode          *int                      `json:"exit_code,omitempty"`
	OOMKilled         bool                      `json:"oom_killed,omitempty"`
	Error             string                    `json:"error,omitempty"`
	Pier              string                    `json:"pier"`
	NativeSocket      string                    `json:"native_socket,omitempty"`
	PublishedHTTPPort uint16                    `json:"published_http_port,omitempty"`
	MemoryBytes       *uint64                   `json:"memory_bytes,omitempty"`
	CPUCores          *float64                  `json:"cpu_cores,omitempty"`
}

type Checkpoint struct {
	Name        string                          `json:"name"`
	CreatedAt   time.Time                       `json:"created_at"`
	OperationID string                          `json:"operation_id"`
	From        string                          `json:"from,omitempty"`
	Manifest    projectmanifest.Manifest        `json:"manifest"`
	Members     []Member                        `json:"members"`
	Hashes      map[string]string               `json:"hashes"`
	Metadata    map[string]string               `json:"metadata,omitempty"`
	Directory   string                          `json:"directory"`
	Pills       map[string]projectmanifest.Pill `json:"pills,omitempty"`
}

type State struct {
	Format           int                             `json:"format"`
	RunnerID         string                          `json:"runner_id"`
	ID               string                          `json:"id"`
	Revision         uint64                          `json:"revision"`
	Generation       uint64                          `json:"generation"`
	Manifest         projectmanifest.Manifest        `json:"manifest"`
	PlanDigest       string                          `json:"plan_digest"`
	WorkingDirectory string                          `json:"working_directory,omitempty"`
	BasedOn          string                          `json:"based_on,omitempty"`
	AnchorName       string                          `json:"anchor_name,omitempty"`
	AnchorID         string                          `json:"anchor_id,omitempty"`
	NetworkID        string                          `json:"network_id,omitempty"`
	Members          []Member                        `json:"members"`
	Checkpoints      []Checkpoint                    `json:"checkpoints"`
	Pills            map[string]projectmanifest.Pill `json:"pills"`
	Operation        *Operation                      `json:"operation,omitempty"`
	Deleted          bool                            `json:"deleted,omitempty"`
	RecoveryRequired bool                            `json:"recovery_required,omitempty"`
	Publication      *Publication                    `json:"publication,omitempty"`
	UpdatedAt        time.Time                       `json:"updated_at"`
}

type Alert struct {
	Code      string  `json:"code"`
	Message   string  `json:"message"`
	Observed  float64 `json:"observed,omitempty"`
	Threshold float64 `json:"threshold,omitempty"`
}

type Usage struct {
	MemoryBytes              *uint64  `json:"memory_bytes,omitempty"`
	CPUCores                 *float64 `json:"cpu_cores,omitempty"`
	DiskBytes                *uint64  `json:"disk_bytes,omitempty"`
	HostAvailableMemoryBytes *uint64  `json:"host_available_memory_bytes,omitempty"`
	HostAvailableDiskBytes   *uint64  `json:"host_available_disk_bytes,omitempty"`
	HostCPUs                 int      `json:"host_cpus"`
	Mode                     string   `json:"mode"`
	Scope                    string   `json:"scope"`
	Errors                   []string `json:"errors,omitempty"`
}

type Observation struct {
	State      State     `json:"state"`
	ObservedAt time.Time `json:"observed_at"`
	Usage      Usage     `json:"usage"`
	Alerts     []Alert   `json:"alerts"`
}

// Engine is supplied only by the installed runner's owner/engine boundary.
// Arguments are constructed here, never accepted as raw client shell commands.
type Engine interface {
	Run(context.Context, ...string) (string, error)
	ResolveRuntime(context.Context, projectmanifest.Runtime) (string, error)
	DefaultPill(context.Context) (projectmanifest.Artifact, error)
	Probe(context.Context, uint16, string) error
}
