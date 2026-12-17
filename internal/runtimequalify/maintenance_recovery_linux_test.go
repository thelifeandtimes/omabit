//go:build linux && amd64

package runtimequalify

import (
	"context"
	"errors"
	"golang.org/x/sys/unix"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func failedMaintenanceFixture(t *testing.T) (*fakeEngine, ManagedState, func(ManagedState) error, maintenanceRecoveryEnvironment) {
	t.Helper()
	f, s, p := managedFixture(t)
	ctx := context.Background()
	var err error
	s, _, err = applyManaged(ctx, "start", s, p, f.d)
	if err != nil {
		t.Fatal(err)
	}
	s, _, err = applyManaged(ctx, "stop", s, p, f.d)
	if err != nil {
		t.Fatal(err)
	}
	execute := f.d.execute
	f.d.execute = func(ctx context.Context, args, env []string) (string, error) {
		out, err := execute(ctx, args, env)
		if strings.Contains(strings.Join(args, " "), "container wait ") {
			for _, c := range f.containers {
				if c.kind == "pack" {
					state := mapAt(c.doc, "State")
					state["ExitCode"] = 137
					state["OOMKilled"] = true
					return "137\n", nil
				}
			}
		}
		return out, err
	}
	s, _, err = applyManaged(ctx, "pack", s, p, f.d)
	if err == nil || !s.MaintenanceUncertain {
		t.Fatal("missing failed pack", err)
	}
	if _, err = MaintenanceRecoveryEligible(s); err == nil {
		t.Fatal("unremoved utility eligible")
	}
	f.d.execute = execute
	s, _, err = applyManaged(ctx, "stop", s, p, f.d)
	if err != nil || !s.MaintenanceUncertain || len(f.containers) != 0 {
		t.Fatal("Stop lost quarantine or resources", err)
	}
	if err = os.MkdirAll(filepath.Join(managedPier(f, s), ".urb/log"), 0700); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(managedPier(f, s), ".vere.lock"), []byte("1\n"), 0600); err != nil {
		t.Fatal(err)
	}
	e := maintenanceRecoveryEnvironment{d: f.d, absent: func(_ context.Context, _, id, name string) error {
		for _, c := range f.containers {
			if c.id == id || c.name == name {
				return errors.New("still present")
			}
		}
		return nil
	}, inventory: func(context.Context, *qualifier) ([]projectContainerMounts, error) { return nil, nil }}
	return f, s, p, e
}
func TestMaintenanceRecoveryRetainsLockAndRetriesCommit(t *testing.T) {
	f, s, _, e := failedMaintenanceFixture(t)
	ctx := context.Background()
	r, err := reviewMaintenance(ctx, s, "", nil, e)
	if err != nil {
		t.Fatal(err)
	}
	if !r.Container.LastState.OOMKilled || r.Container.LastState.ExitCode != 137 || r.Lock == nil || r.Lock.Contents != "1\n" {
		t.Fatal(r)
	}
	original := s
	retired := ".vere.lock.recovered-fixture"
	calls := 0
	commit := func() error { calls++; return errors.New("injected database commit failure") }
	if err = resolveMaintenance(ctx, s, r, retired, commit, e); err == nil || calls != 1 {
		t.Fatal("commit boundary not reached", err)
	}
	pier := managedPier(f, s)
	if _, err = os.Stat(filepath.Join(pier, ".vere.lock")); !os.IsNotExist(err) {
		t.Fatal("original lock not retired")
	}
	if b, err := os.ReadFile(filepath.Join(pier, retired)); err != nil || string(b) != "1\n" {
		t.Fatal("lost evidence", err)
	}
	if !reflect.DeepEqual(original, s) || !s.MaintenanceUncertain {
		t.Fatal("driver changed original state")
	}
	if err = resolveMaintenance(ctx, s, r, retired, func() error { calls++; return nil }, e); err != nil || calls != 2 {
		t.Fatal("same review retry failed", err)
	}
}
func TestMaintenanceRecoveryRefusesChangedOrLiveEvidence(t *testing.T) {
	for _, mode := range []string{"held-lock", "snapshot", "container-present", "daemon-down", "overlap", "other-lock", "hardlink", "symlink", "missing-terminal", "removed-false", "roll", "replaced-lock"} {
		t.Run(mode, func(t *testing.T) {
			f, s, _, e := failedMaintenanceFixture(t)
			ctx := context.Background()
			r, err := reviewMaintenance(ctx, s, "", nil, e)
			if err != nil {
				t.Fatal(err)
			}
			pier := managedPier(f, s)
			lock := filepath.Join(pier, ".vere.lock")
			switch mode {
			case "held-lock":
				h, err := os.OpenFile(lock, os.O_RDWR, 0)
				if err != nil {
					t.Fatal(err)
				}
				defer h.Close()
				if err = unix.FcntlFlock(h.Fd(), unix.F_SETLK, &unix.Flock_t{Type: unix.F_WRLCK, Len: 1}); err != nil {
					t.Fatal(err)
				}
			case "snapshot":
				os.WriteFile(filepath.Join(pier, ".urb/chk/image.bin"), []byte("changed"), 0600)
			case "container-present", "daemon-down":
				e.absent = func(context.Context, string, string, string) error { return errors.New(mode) }
			case "overlap":
				e.inventory = func(context.Context, *qualifier) ([]projectContainerMounts, error) {
					return []projectContainerMounts{{Mounts: []mount{{Type: "bind", Source: pier}}}}, nil
				}
			case "other-lock":
				os.WriteFile(filepath.Join(pier, ".urb/lock"), []byte("1\n"), 0600)
			case "hardlink":
				os.Link(lock, lock+".other")
			case "symlink":
				os.Rename(lock, lock+".other")
				os.Symlink(".vere.lock.other", lock)
			case "missing-terminal":
				for i := range s.Runtime.Containers {
					if s.Runtime.Containers[i].Kind == "pack" {
						s.Runtime.Containers[i].LastState = nil
					}
				}
			case "removed-false":
				s.Runtime.Containers[len(s.Runtime.Containers)-1].Removed = false
			case "roll":
				s.Maintenance.Kind = "roll"
			case "replaced-lock":
				os.Rename(lock, lock+".old")
				os.WriteFile(lock, []byte("1\n"), 0600)
			}
			if err = resolveMaintenance(ctx, s, r, ".vere.lock.recovered-fixture", func() error { t.Fatal("unsafe commit"); return nil }, e); err == nil {
				t.Fatal("unsafe review accepted")
			}
		})
	}
}
