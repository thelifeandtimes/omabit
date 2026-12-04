package runtimequalify

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"

	"git.thechristophgroup.org/thelifeandtimes/omabit/internal/pierstore"
)

// ErrMaintenanceAdmission marks a refusal before this attempt dispatched work.
// It is distinct from an interrupted utility and must not create data quarantine.
var ErrMaintenanceAdmission = errors.New("maintenance admission refused")

// MaintenanceReview records observations, never a claim of checkpoint integrity.
// Only explicit owner acknowledgement may release this particular quarantine.
type MaintenanceReview struct {
	Version     int                `json:"version"`
	Container   ContainerRecord    `json:"container"`
	Pier        pierstore.Identity `json:"pier"`
	StateDigest string             `json:"state_digest"`
	TreeDigest  string             `json:"tree_digest"`
	Lock        *MaintenanceLock   `json:"stale_lock,omitempty"`
	Integrity   string             `json:"integrity"`
}

type MaintenanceLock struct {
	Device   uint64 `json:"device"`
	Inode    uint64 `json:"inode"`
	Birth    string `json:"birth"`
	Mode     uint32 `json:"mode"`
	Modified int64  `json:"modified"`
	Contents string `json:"contents"`
}

func maintenanceDigest(v any) string {
	b, _ := json.Marshal(v)
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}
func (r MaintenanceReview) Digest() string { return maintenanceDigest(r) }

// No force branch: unrelated provisioning, destructive work and unknown dispatch
// outcomes require their own typed resolution, not this acknowledgement.
func MaintenanceRecoveryEligible(s ManagedState) (ContainerRecord, error) {
	if !s.Prepared || !s.Initialized || !s.MaintenanceQualified() || s.UncertainProvisioning() || !s.MaintenanceUncertain || s.Maintenance == nil || s.Maintenance.StartedAt.IsZero() || s.Maintenance.FinishedAt != nil ||
		(s.Maintenance.Kind != "pack" && s.Maintenance.Kind != "meld") || s.Storage == nil || s.Storage.Identity.Inode == 0 || s.PruneIntent != nil || (s.PrefixPrune != nil && (s.PrefixPrune.Uncertain || s.PrefixPrune.FinishedAt == nil)) || (s.Runtime.Prune != nil && (s.Runtime.Prune.Uncertain || s.Runtime.Prune.FinishedAt == nil)) || s.MoveTarget != "" || s.StartupResume != nil || s.Handoff.Fenced() || s.HandoffStaging != nil && (s.Handoff == nil || s.Handoff.State != "complete") {
		return ContainerRecord{}, errors.New("recovery supports only an initialized, stopped standalone pier quarantined by dispatched pack/meld; other uncertainty needs separate review")
	}
	kind := s.Maintenance.Kind
	if s.Comet != nil {
		kind = "comet-" + kind
	}
	var found ContainerRecord
	for _, c := range s.Runtime.Containers {
		if !c.Removed || c.CreateUncertain {
			return ContainerRecord{}, errors.New("run Stop first: all owned container intents must be resolved and removed")
		}
		if c.Kind == kind {
			if found.ID != "" || !containerIDPattern.MatchString(c.ID) || c.Name == "" || !c.CreateDispatched || c.LastState == nil || c.LastState.Running || c.LastState.Paused || c.LastState.Restarting || c.LastState.Dead || c.LastState.ObservedAt.Before(s.Maintenance.StartedAt) {
				return ContainerRecord{}, errors.New("failed utility lacks unique, saved terminal outcome evidence")
			}
			found = c
		} else if c.Kind != "probe" {
			return ContainerRecord{}, errors.New("unrelated runtime intent in maintenance recovery")
		}
	}
	if found.ID == "" {
		return found, errors.New("no removed dispatched maintenance container; retain evidence for manual review")
	}
	return found, nil
}
