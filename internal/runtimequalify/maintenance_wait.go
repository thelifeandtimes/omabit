package runtimequalify

import (
	"errors"
	"time"

	"git.thechristophgroup.org/thelifeandtimes/omabit/internal/protocol"
)

const (
	maintenanceInitialWait    = 30 * time.Minute
	maintenanceIdleWait       = 15 * time.Minute
	maintenanceMaximumWait    = 2 * time.Hour
	maintenanceSampleInterval = 30 * time.Second
)

type maintenanceWaitPolicy struct{ initial, idle, maximum, interval time.Duration }

func defaultMaintenanceWaitPolicy() maintenanceWaitPolicy {
	return maintenanceWaitPolicy{maintenanceInitialWait, maintenanceIdleWait, maintenanceMaximumWait, maintenanceSampleInterval}
}
func (p maintenanceWaitPolicy) validate() error {
	if p.interval <= 0 || p.idle < p.interval || p.initial < p.idle || p.maximum < p.initial || p.maximum > maintenanceMaximumWait {
		return errors.New("invalid bounded maintenance wait policy")
	}
	return nil
}

type maintenanceActivity struct {
	read     time.Time
	cpu      *uint64
	io       map[string]uint64
	complete bool
}

// This is a heuristic for observed work, not proof of useful Vere progress.
// Only a continuous series of fresh complete samples may establish inactivity.
type maintenanceWaitTracker struct {
	policy       maintenanceWaitPolicy
	start        time.Time
	previous     *maintenanceActivity
	cpuBaseline  *uint64
	quietSince   time.Time
	lastActivity *time.Time
}

func (t *maintenanceWaitTracker) observe(now time.Time, s *maintenanceActivity) {
	if s == nil || s.read.After(now.Add(5*time.Second)) || now.Sub(s.read) > 2*t.policy.interval || t.previous != nil && !s.read.After(t.previous.read) {
		t.previous = nil
		t.cpuBaseline = nil
		t.quietSince = time.Time{}
		return
	}
	if t.previous != nil && s.read.Sub(t.previous.read) > 2*t.policy.interval {
		// A gap is not evidence that the utility was idle during that gap.
		t.previous, t.cpuBaseline, t.quietSince = nil, nil, time.Time{}
	}
	changed, comparable := false, false
	if t.previous != nil {
		comparable = t.previous.complete && s.complete
		if s.cpu != nil && t.previous.cpu != nil {
			if *s.cpu < *t.previous.cpu {
				comparable = false
				t.cpuBaseline = nil
			} else if t.cpuBaseline != nil && *s.cpu >= *t.cpuBaseline && *s.cpu-*t.cpuBaseline >= uint64(100*time.Millisecond) {
				changed = true
			}
		} else {
			t.cpuBaseline = nil
			comparable = false
		}
		if len(s.io) != len(t.previous.io) {
			comparable = false
		}
		for k, v := range s.io {
			if old, ok := t.previous.io[k]; !ok || v < old {
				comparable = false
			} else if v > old {
				changed = true
			}
		}
	}
	if changed {
		at := now
		t.lastActivity = &at
		t.quietSince = now
	} else if !comparable {
		t.quietSince = time.Time{}
	} else if t.quietSince.IsZero() {
		t.quietSince = now
	}
	if s.cpu != nil && (t.cpuBaseline == nil || changed) {
		n := *s.cpu
		t.cpuBaseline = &n
	}
	t.previous = s
}
func (t *maintenanceWaitTracker) report(now time.Time) protocol.MaintenanceWaitReport {
	r := protocol.MaintenanceWaitReport{Version: 1, StartedAt: t.start.UTC(), ObservedAt: now.UTC(), LastActivityAt: t.lastActivity, InitialSeconds: int64(t.policy.initial / time.Second), IdleSeconds: int64(t.policy.idle / time.Second), HardSeconds: int64(t.policy.maximum / time.Second), ElapsedSeconds: max(0, int64(now.Sub(t.start)/time.Second)), Status: "initial-window", Detail: "Waiting for maintenance; CPU/I/O activity is not a completion estimate"}
	if now.Sub(t.start) >= t.policy.maximum {
		r.Status = "deadline"
		r.Detail = "Maximum wait reached; container was not stopped or retried; retain for review"
	} else if now.Sub(t.start) >= t.policy.initial {
		if !t.quietSince.IsZero() && now.Sub(t.quietSince) >= t.policy.idle {
			r.Status = "inactive"
			r.Detail = "No measurable CPU or disk-I/O activity during the inactivity window; container was not stopped or retried"
		} else if t.previous == nil || !t.previous.complete {
			r.Status = "extended-unknown"
			r.Detail = "Activity metrics unavailable or incomplete; continuing to the bounded maximum without inferring a stall"
		} else if t.lastActivity != nil && now.Sub(*t.lastActivity) < t.policy.idle {
			r.Status = "extended-active"
			r.Detail = "Continuing while recent CPU or disk-I/O activity is observed; completion time remains unknown"
		} else {
			r.Status = "extended-observing"
			r.Detail = "Collecting continuous activity observations before assessing inactivity; completion time remains unknown"
		}
	}
	return r
}
