package protocol

import "time"

// MaintenanceWaitReport is observation only, not continuation authority or a
// completion percentage. Missing metrics must never be presented as inactivity.
type MaintenanceWaitReport struct {
	Version        int        `json:"version"`
	StartedAt      time.Time  `json:"started_at"`
	ObservedAt     time.Time  `json:"observed_at"`
	LastActivityAt *time.Time `json:"last_activity_at,omitempty"`
	InitialSeconds int64      `json:"initial_seconds"`
	IdleSeconds    int64      `json:"idle_seconds"`
	HardSeconds    int64      `json:"hard_seconds"`
	ElapsedSeconds int64      `json:"elapsed_seconds"`
	Status         string     `json:"status"`
	Detail         string     `json:"detail"`
}
