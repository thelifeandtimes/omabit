//go:build linux && amd64

package runtimequalify

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"git.thechristophgroup.org/thelifeandtimes/omabit/internal/protocol"
	"golang.org/x/sys/unix"
)

// A deliberately conservative floor, not a prediction of peak RSS. Loom reserves
// virtual address space and is not itself a measure of physical memory demand.
func maintenanceFloor(snapshot uint64) uint64 {
	return snapshot + max(uint64(1<<30), (snapshot+3)/4)
}

func (q *qualifier) admitMaintenance(action, workspace string) (uint64, uint64, error) {
	ramFloor, diskFloor := uint64(5<<30), uint64(8<<30)
	if action == "pack" || action == "meld" {
		root, err := os.OpenRoot(q.pierPath())
		if err != nil {
			return 0, 0, err
		}
		defer root.Close()
		// Reject symlinks at each component, including ones contained in the pier.
		for _, p := range []string{".urb", ".urb/chk", ".urb/chk/image.bin"} {
			st, err := root.Lstat(p)
			if err != nil || st.Mode()&os.ModeSymlink != 0 {
				return 0, 0, errors.New("maintenance requires a safe existing .urb/chk/image.bin checkpoint")
			}
		}
		f, err := root.OpenFile(".urb/chk/image.bin", os.O_RDONLY|unix.O_NOFOLLOW|unix.O_NONBLOCK, 0)
		if err != nil {
			return 0, 0, err
		}
		defer f.Close()
		var st unix.Stat_t
		if err = unix.Fstat(int(f.Fd()), &st); err != nil {
			return 0, 0, err
		}
		if st.Mode&unix.S_IFMT != unix.S_IFREG || st.Nlink != 1 || st.Uid != uint32(os.Getuid()) || st.Mode&0022 != 0 || st.Size <= 0 || st.Size > 1<<40 {
			return 0, 0, errors.New("maintenance checkpoint must be an owner-controlled regular, nonempty, unlinked file")
		}
		floor := maintenanceFloor(uint64(st.Size))
		limit := uint64(protocol.EffectiveMemoryGiB(q.d.memoryGiB)) << 30
		if limit < floor {
			return 0, 0, fmt.Errorf("%s not dispatched: checkpoint %d bytes requires at least %d GiB container RAM (checkpoint plus max(1 GiB, 25%%)); configured %d GiB with no swap. Raise memory_gib while stopped; this floor does not guarantee sufficient peak memory", action, st.Size, (floor+(1<<30)-1)>>30, limit>>30)
		}
		ramFloor = max(ramFloor, floor+(1<<30))
		diskFloor = max(diskFloor, uint64(st.Size)+(1<<30))
	}
	ram, disk, err := q.d.admission(workspace)
	if err != nil {
		return 0, 0, err
	}
	pierRAM, pierDisk, err := q.d.admission(filepath.Dir(q.pierPath()))
	if err != nil {
		return 0, 0, err
	}
	ram, disk = min(ram, pierRAM), min(disk, pierDisk)
	if ram < ramFloor || disk < diskFloor {
		return ram, disk, fmt.Errorf("%s not dispatched: maintenance requires %d bytes available physical RAM and %d bytes free on both work and pier filesystems (available %d RAM, %d disk)", action, ramFloor, diskFloor, ram, disk)
	}
	return ram, disk, nil
}

// Only an unchanged stopped resource record can preserve stopped observability
// on pre-dispatch refusal. A running/unresolved container keeps the usual fence.
func (q *qualifier) maintenanceRefusal(err error) (ManagedObservation, error) {
	for _, c := range q.r.Containers {
		if !c.Removed || c.CreateUncertain {
			return ManagedObservation{State: "unknown", Health: "unknown", RecoveryRequired: true}, err
		}
	}
	return ManagedObservation{State: "stopped", Health: "unknown"}, errors.Join(ErrMaintenanceAdmission, err)
}
