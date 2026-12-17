package runtimequalify

import (
	"testing"
	"time"
)

func activityAt(at time.Time, cpu, io uint64) *maintenanceActivity {
	return &maintenanceActivity{read: at, cpu: &cpu, io: map[string]uint64{"8:0:read": io}, complete: true}
}

func TestMaintenanceWaitLongJobsAndBoundaries(t *testing.T) {
	start := time.Date(2026, 12, 4, 0, 0, 0, 0, time.UTC)
	for _, mode := range []string{"cpu", "io", "unavailable", "incomplete", "idle"} {
		t.Run(mode, func(t *testing.T) {
			tr := maintenanceWaitTracker{policy: defaultMaintenanceWaitPolicy(), start: start}
			for elapsed := time.Duration(0); elapsed <= 2*time.Hour; elapsed += 30 * time.Second {
				now := start.Add(elapsed)
				s := activityAt(now, 0, 0)
				switch mode {
				case "cpu":
					*s.cpu = uint64(elapsed / 10)
				case "io":
					s.io["8:0:read"] = uint64(elapsed / time.Second)
				case "unavailable":
					s = nil
				case "incomplete":
					s.complete = false
				}
				tr.observe(now, s)
				r := tr.report(now)
				want := "initial-window"
				if elapsed >= 2*time.Hour {
					want = "deadline"
				} else if elapsed >= 30*time.Minute {
					switch mode {
					case "cpu", "io":
						want = "extended-active"
					case "unavailable", "incomplete":
						want = "extended-unknown"
					case "idle":
						want = "inactive"
					}
				}
				if r.Status != want {
					t.Fatalf("at %v got %s want %s", elapsed, r.Status, want)
				}
				if elapsed == 13*time.Minute && r.ElapsedSeconds != 780 {
					t.Fatal("reported meld duration rejected", r)
				}
			}
		})
	}
}

func TestMaintenanceWaitRequiresContinuousFreshEvidence(t *testing.T) {
	start := time.Now()
	for _, fault := range []string{"missing", "partial", "stale", "future", "repeated", "counter-reset", "gap", "device-change"} {
		t.Run(fault, func(t *testing.T) {
			tr := maintenanceWaitTracker{policy: defaultMaintenanceWaitPolicy(), start: start}
			for n := 0; n < 60; n++ {
				tr.observe(start.Add(time.Duration(n)*30*time.Second), activityAt(start.Add(time.Duration(n)*30*time.Second), 200000000, 40))
			}
			now := start.Add(30 * time.Minute)
			s := activityAt(now, 200000000, 40)
			switch fault {
			case "missing":
				s = nil
			case "partial":
				s.complete = false
			case "stale":
				s.read = now.Add(-2 * time.Minute)
			case "future":
				s.read = now.Add(6 * time.Second)
			case "repeated":
				s.read = tr.previous.read
			case "counter-reset":
				*s.cpu = 0
				s.io["8:0:read"] = 0
			case "gap":
				now = now.Add(5 * time.Minute)
				s.read = now
			case "device-change":
				s.io = map[string]uint64{"9:0:read": 40}
			}
			tr.observe(now, s)
			if r := tr.report(now); r.Status == "inactive" || r.Status == "extended-active" {
				t.Fatal("missing continuity claimed idle/activity", r)
			}
			for n := 1; n < 30; n++ {
				at := now.Add(time.Duration(n) * 30 * time.Second)
				tr.observe(at, activityAt(at, 200000000, 40))
				if tr.report(at).Status == "inactive" {
					t.Fatal("inferred idle before a full continuous window")
				}
			}
		})
	}
}

func TestMaintenanceWaitCPUAccumulationAndActivityThenIdle(t *testing.T) {
	start := time.Now()
	tr := maintenanceWaitTracker{policy: defaultMaintenanceWaitPolicy(), start: start}
	// Small CPU increments accumulate; ignoring each separately would falsely stall.
	for n := 0; n <= 90; n++ {
		now := start.Add(time.Duration(n) * 30 * time.Second)
		tr.observe(now, activityAt(now, uint64(n)*10000000, 0))
		if tr.report(now).Status == "inactive" {
			t.Fatal("cumulative CPU treated as idle")
		}
	}
	if tr.lastActivity == nil {
		t.Fatal("missing activity")
	}
	for n := 91; n <= 121; n++ {
		now := start.Add(time.Duration(n) * 30 * time.Second)
		tr.observe(now, activityAt(now, 900000000, 0))
	}
	if tr.report(start.Add(61*time.Minute)).Status != "inactive" {
		t.Fatal("continuous idle did not end wait")
	}
}
