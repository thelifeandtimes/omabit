//go:build linux && amd64

package runtimequalify

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"git.thechristophgroup.org/thelifeandtimes/omabit/internal/protocol"
	"git.thechristophgroup.org/thelifeandtimes/omabit/internal/routines"
)

func TestMaintenanceActivityParsing(t *testing.T) {
	now := time.Now().UTC()
	id := strings.Repeat("a", 64)
	base := fmt.Sprintf(`{"id":%q,"read":%q,"cpu_stats":{"cpu_usage":{"total_usage":0}},"blkio_stats":{"io_service_bytes_recursive":[{"major":8,"minor":0,"op":"Read","value":12},{"op":"Total","value":12}]}}`, id, now.Format(time.RFC3339Nano))
	for _, tc := range []struct {
		name, body      string
		valid, complete bool
	}{
		{"zero-cpu-valid", base, true, true},
		{"missing-io", strings.Replace(base, "io_service_bytes_recursive", "unavailable", 1), true, false},
		{"missing-cpu", strings.Replace(base, "total_usage", "missing", 1), true, false},
		{"wrong-id", strings.Replace(base, id, strings.Repeat("b", 64), 1), false, false},
		{"stale", strings.Replace(base, now.Format(time.RFC3339Nano), now.Add(-time.Minute*2).Format(time.RFC3339Nano), 1), false, false},
		{"future", strings.Replace(base, now.Format(time.RFC3339Nano), now.Add(time.Minute).Format(time.RFC3339Nano), 1), false, false},
		{"missing-value", strings.Replace(base, `"value":12`, `"missing":12`, 1), false, false},
		{"duplicate", strings.Replace(base, `{"op":"Total","value":12}`, `{"major":8,"minor":0,"op":"read","value":12}`, 1), false, false},
		{"oversized", strings.Repeat(" ", statsLimit) + base, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, err := parseMaintenanceActivity(tc.body, id, now, 30*time.Second)
			if (err == nil) != tc.valid {
				t.Fatal(s, err)
			}
			if err == nil && (s.complete != tc.complete || len(s.io) > 1) {
				t.Fatal(s)
			}
		})
	}
}

func TestManagedMaintenanceWaitSlicesNeverReplayUtility(t *testing.T) {
	for _, action := range []string{"pack", "meld", "routine-meld"} {
		t.Run(action, func(t *testing.T) {
			f, s, p := managedFixture(t)
			var err error
			s, _, err = applyManaged(context.Background(), "start", s, p, f.d)
			if err != nil {
				t.Fatal(err)
			}
			s, _, err = applyManaged(context.Background(), "stop", s, p, f.d)
			if err != nil {
				t.Fatal(err)
			}
			if action == "routine-meld" {
				s.Routine = &routines.Run{Action: "meld", Deadline: time.Now().Add(time.Minute)}
			}
			f.d.maintenanceWaitPolicy = &maintenanceWaitPolicy{time.Second, time.Second, 3 * time.Second, 50 * time.Millisecond}
			execute := f.d.execute
			waits := 0
			before := len(f.events)
			f.d.execute = func(ctx context.Context, args, env []string) (string, error) {
				if strings.Contains(strings.Join(args, " "), "container wait ") {
					waits++
					if waits <= 2 {
						<-ctx.Done()
						return "", ctx.Err()
					}
				}
				return execute(ctx, args, env)
			}
			var reports []protocol.MaintenanceWaitReport
			persist := func(v ManagedState) error {
				if v.Maintenance != nil && v.Maintenance.Wait != nil {
					reports = append(reports, *v.Maintenance.Wait)
				}
				return p(v)
			}
			s, obs, err := applyManaged(context.Background(), action, s, persist, f.d)
			if err != nil || obs.State != "stopped" || s.MaintenanceUncertain || waits != 3 || s.Maintenance.Wait.Status != "completed" {
				t.Fatalf("%+v %v waits=%d report=%+v", obs, err, waits, s.Maintenance)
			}
			starts, creates := 0, 0
			for _, ev := range f.events[before:] {
				if ev == "start-pack" || ev == "start-meld" {
					starts++
				}
				if ev == "create-pack" || ev == "create-meld" {
					creates++
				}
			}
			if starts != 1 || creates != 1 || len(reports) < 3 {
				t.Fatal("utility replayed or wait not retained", f.events[before:], reports)
			}
		})
	}
}

func TestManagedMaintenanceWaitFailuresRetainQuarantine(t *testing.T) {
	for _, fault := range []string{"deadline", "idle", "cancel", "transport", "restarted", "oom", "persistence"} {
		t.Run(fault, func(t *testing.T) {
			f, s, p := managedFixture(t)
			var err error
			s, _, err = applyManaged(context.Background(), "start", s, p, f.d)
			if err != nil {
				t.Fatal(err)
			}
			s, _, err = applyManaged(context.Background(), "stop", s, p, f.d)
			if err != nil {
				t.Fatal(err)
			}
			f.d.maintenanceWaitPolicy = &maintenanceWaitPolicy{200 * time.Millisecond, 100 * time.Millisecond, 600 * time.Millisecond, 50 * time.Millisecond}
			if fault == "idle" {
				f.d.stats = func(_ context.Context, _, id string) (string, error) {
					return fmt.Sprintf(`{"id":%q,"read":%q,"cpu_stats":{"cpu_usage":{"total_usage":0}},"blkio_stats":{"io_service_bytes_recursive":[]}}`, id, time.Now().UTC().Format(time.RFC3339Nano)), nil
				}
			}
			execute := f.d.execute
			waits := 0
			before := len(f.events)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			f.d.execute = func(c context.Context, args, env []string) (string, error) {
				if strings.Contains(strings.Join(args, " "), "container wait ") {
					waits++
					switch fault {
					case "transport":
						return "", errors.New("daemon disconnected")
					case "cancel":
						cancel()
						return "", c.Err()
					case "restarted":
						for _, v := range f.containers {
							mapAt(v.doc, "State")["StartedAt"] = time.Now().Add(time.Second).UTC().Format(time.RFC3339Nano)
						}
					case "oom":
						out, e := execute(c, args, env)
						for _, v := range f.containers {
							mapAt(v.doc, "State")["ExitCode"] = 137
							mapAt(v.doc, "State")["OOMKilled"] = true
						}
						_ = out
						return "137\n", e
					}
					<-c.Done()
					return "", c.Err()
				}
				return execute(c, args, env)
			}
			persist := func(v ManagedState) error {
				if fault == "persistence" && v.Maintenance != nil && v.Maintenance.Wait != nil {
					return errors.New("disk unavailable")
				}
				return p(v)
			}
			s, _, err = applyManaged(ctx, "meld", s, persist, f.d)
			if err == nil || !s.MaintenanceUncertain || len(f.containers) != 1 {
				t.Fatal("unsafe failure", s.Maintenance, err, len(f.containers))
			}
			want := map[string]string{"deadline": "deadline", "idle": "inactive", "cancel": "canceled", "transport": "observation-failed", "restarted": "observation-failed", "oom": "failed", "persistence": "initial-window"}[fault]
			if s.Maintenance.Wait == nil || s.Maintenance.Wait.Status != want {
				t.Fatalf("got %+v want %s: %v", s.Maintenance.Wait, want, err)
			}
			if (fault == "transport" || fault == "restarted") && waits != 1 {
				t.Fatal("failure retried", waits)
			}
			for _, ev := range f.events[before:] {
				if ev == "stop-meld" || ev == "rm-meld" {
					t.Fatal("wait failure stopped or removed utility", ev)
				}
			}
		})
	}
}
