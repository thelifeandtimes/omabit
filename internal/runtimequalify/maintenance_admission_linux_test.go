//go:build linux && amd64

package runtimequalify

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMaintenanceCheckpointAdmission(t *testing.T) {
	for _, action := range []string{"pack", "meld"} {
		for _, mode := range []string{"undersized", "enough", "host", "pier-disk", "workspace-disk", "missing", "symlink", "changed-at-dispatch"} {
			t.Run(action+"/"+mode, func(t *testing.T) {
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
				image := filepath.Join(managedPier(f, s), ".urb/chk/image.bin")
				s.MemoryGiB = 16
				f.cgroups = "17179869184\n0\n256\n200000 100000\n"
				s.Loom = 34
				const snapshot = 12805505024
				if err = os.Truncate(image, snapshot); err != nil {
					t.Fatal(err)
				}
				f.d.admission = func(path string) (uint64, uint64, error) {
					if mode == "host" {
						return 5 << 30, 100 << 30, nil
					}
					if mode == "pier-disk" && path == filepath.Dir(managedPier(f, s)) || mode == "workspace-disk" && path != filepath.Dir(managedPier(f, s)) {
						return 100 << 30, 8 << 30, nil
					}
					return 100 << 30, 100 << 30, nil
				}
				switch mode {
				case "undersized":
					s.MemoryGiB = 0
				case "missing":
					os.Remove(image)
				case "symlink":
					os.Rename(image, image+".real")
					os.Symlink("image.bin.real", image)
				}
				if mode == "changed-at-dispatch" {
					n := 0
					previous := f.d.admission
					f.d.admission = func(path string) (uint64, uint64, error) {
						n++
						if n == 2 {
							if err := os.Truncate(image, 20<<30); err != nil {
								t.Fatal(err)
							}
						}
						return previous(path)
					}
				}
				before := len(f.events)
				var obs ManagedObservation
				s, obs, err = applyManaged(ctx, action, s, p, f.d)
				if mode == "enough" {
					if err != nil || s.MaintenanceUncertain {
						t.Fatal(err)
					}
					return
				}
				if err == nil || s.MaintenanceUncertain || s.Maintenance != nil || obs.RecoveryRequired || obs.State != "stopped" {
					t.Fatalf("bad admission fenced pier: %v %+v", err, s.Maintenance)
				}
				for _, event := range f.events[before:] {
					if event == "create-"+action {
						t.Fatal("utility dispatched")
					}
				}
				if mode == "undersized" && !strings.Contains(err.Error(), "15 GiB") {
					t.Fatal(err)
				}
			})
		}
	}
}
