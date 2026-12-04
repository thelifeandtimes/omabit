//go:build linux && amd64

package runtimequalify

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"time"

	"git.thechristophgroup.org/thelifeandtimes/omabit/internal/pierstore"
	"golang.org/x/sys/unix"
)

type maintenanceRecoveryEnvironment struct {
	d         dependencies
	absent    func(context.Context, string, string, string) error
	inventory func(context.Context, *qualifier) ([]projectContainerMounts, error)
}

func maintenanceRecoveryDefaults() maintenanceRecoveryEnvironment {
	return maintenanceRecoveryEnvironment{defaults(), removedBootContainer, func(ctx context.Context, q *qualifier) ([]projectContainerMounts, error) {
		return (&privateGatewayResources{q: q}).mountInventory(ctx)
	}}
}

func ReviewMaintenance(ctx context.Context, s ManagedState) (MaintenanceReview, error) {
	return reviewMaintenance(ctx, s, "", nil, maintenanceRecoveryDefaults())
}

// ResolveMaintenance keeps the acquired lock descriptor until the caller's atomic
// database commit completes. A failed commit leaves the original fence and journal;
// an identical retry recognizes the exact retained lock without adopting new data.
func ResolveMaintenance(ctx context.Context, s ManagedState, review MaintenanceReview, retired string, commit func() error) error {
	return resolveMaintenance(ctx, s, review, retired, commit, maintenanceRecoveryDefaults())
}

func maintenanceSession(ctx context.Context, s ManagedState, e maintenanceRecoveryEnvironment) (*qualifier, ContainerRecord, error) {
	c, err := MaintenanceRecoveryEligible(s)
	if err != nil {
		return nil, c, err
	}
	q, err := managedSession(&s, nil, e.d)
	if err != nil {
		return nil, c, err
	}
	if err = q.verifyEngineAccess(ctx, true); err != nil {
		return nil, c, err
	}
	if err = q.pier(); err != nil {
		return nil, c, err
	}
	if err = maintenanceResourcesAbsent(ctx, q, e); err != nil {
		return nil, c, err
	}
	return q, c, nil
}

func maintenanceResourcesAbsent(ctx context.Context, q *qualifier, e maintenanceRecoveryEnvironment) error {
	for _, c := range q.r.Containers {
		if c.ID == "" || c.Name == "" {
			return errors.New("container identity missing")
		}
		if err := e.absent(ctx, q.socket, c.ID, c.Name); err != nil {
			return err
		}
	}
	before, err := e.inventory(ctx, q)
	if err != nil {
		return err
	}
	pier, err := projectPathObjects(ctx, q.pierPath())
	if err != nil {
		return err
	}
	for _, c := range before {
		for _, m := range c.Mounts {
			if m.Type == "tmpfs" && m.Source == "" {
				continue
			}
			if m.Type != "bind" || !filepath.IsAbs(m.Source) {
				return errors.New("unknown container volume prevents exclusive pier review")
			}
			source, err := projectPathObjects(ctx, m.Source)
			if err != nil {
				return err
			}
			if projectPathsOverlap(pier, source) {
				return errors.New("another container references this pier; recovery refused")
			}
		}
	}
	after, err := e.inventory(ctx, q)
	if err != nil {
		return err
	}
	if !reflect.DeepEqual(before, after) {
		return errors.New("container inventory changed during recovery review")
	}
	return q.pier()
}

func maintenanceTree(ctx context.Context, p string) (string, error) {
	if err := pierstore.CheckStateFiles(ctx, p); err != nil {
		return "", err
	}
	tree, err := pierstore.ReviewRemoval(ctx, filepath.Join(p, ".urb"))
	if err != nil {
		return "", err
	}
	// Compare full JSON metadata, not RemovalTree.Check's deletion-continuation
	// semantics: a missing or changed checkpoint/log must invalidate this review.
	return maintenanceDigest(tree), nil
}

func openMaintenanceLock(root *os.Root, name string) (*os.File, *MaintenanceLock, error) {
	f, err := root.OpenFile(name, os.O_RDWR|unix.O_NOFOLLOW|unix.O_NONBLOCK, 0)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}
	fail := func(err error) (*os.File, *MaintenanceLock, error) { f.Close(); return nil, nil, err }
	var st unix.Stat_t
	var x unix.Statx_t
	if unix.Fstat(int(f.Fd()), &st) != nil || st.Mode&unix.S_IFMT != unix.S_IFREG || st.Nlink != 1 || st.Uid != uint32(os.Geteuid()) || st.Mode&0022 != 0 || st.Size < 2 || st.Size > 24 ||
		unix.Statx(int(f.Fd()), "", unix.AT_EMPTY_PATH, unix.STATX_BTIME, &x) != nil || x.Mask&unix.STATX_BTIME == 0 {
		return fail(errors.New("unsafe or unidentifiable Vere lock"))
	}
	// OFD locks conflict with Vere's POSIX fcntl byte-0 lock, including in our own
	// process, and are not released when metadata checks close another descriptor.
	if err = unix.FcntlFlock(f.Fd(), unix.F_OFD_SETLK, &unix.Flock_t{Type: unix.F_WRLCK, Whence: 0, Start: 0, Len: 1}); err != nil {
		return fail(errors.New("Vere lock is held; pier may be live"))
	}
	b, err := io.ReadAll(io.LimitReader(f, 25))
	if err != nil || int64(len(b)) != st.Size || !strings.HasSuffix(string(b), "\n") {
		return fail(errors.New("unrecognized Vere lock contents"))
	}
	pid, err := strconv.ParseUint(strings.TrimSuffix(string(b), "\n"), 10, 32)
	if err != nil || pid == 0 || strconv.FormatUint(pid, 10)+"\n" != string(b) {
		return fail(errors.New("unrecognized Vere lock PID; no host process will be signalled"))
	}
	return f, &MaintenanceLock{st.Dev, st.Ino, fmt.Sprintf("%d:%d", x.Btime.Sec, x.Btime.Nsec), st.Mode, st.Mtim.Nano(), string(b)}, nil
}

func reviewMaintenance(ctx context.Context, s ManagedState, retired string, held **os.File, e maintenanceRecoveryEnvironment) (MaintenanceReview, error) {
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	q, c, err := maintenanceSession(ctx, s, e)
	if err != nil {
		return MaintenanceReview{}, err
	}
	root, err := os.OpenRoot(q.pierPath())
	if err != nil {
		return MaintenanceReview{}, err
	}
	defer root.Close()
	for _, p := range []string{".urb/vere.lock", ".urb/lock"} {
		if _, err := root.Lstat(p); !errors.Is(err, os.ErrNotExist) {
			return MaintenanceReview{}, errors.New("unsupported pier lock; retain it for separate review")
		}
	}
	f, lock, err := openMaintenanceLock(root, ".vere.lock")
	if err != nil {
		return MaintenanceReview{}, err
	}
	if f == nil && retired != "" {
		f, lock, err = openMaintenanceLock(root, retired)
	}
	if err != nil {
		return MaintenanceReview{}, err
	}
	if f != nil {
		if held == nil {
			defer f.Close()
		} else {
			*held = f
		}
	}
	tree, err := maintenanceTree(ctx, q.pierPath())
	if err != nil {
		return MaintenanceReview{}, err
	}
	if err = maintenanceResourcesAbsent(ctx, q, e); err != nil {
		return MaintenanceReview{}, err
	}
	return MaintenanceReview{Version: 1, Container: c, Pier: s.Storage.Identity, StateDigest: maintenanceDigest(s), TreeDigest: tree, Lock: lock, Integrity: "unverified; owner accepts possible data effects and confirms exclusive use outside this engine"}, nil
}

func resolveMaintenance(ctx context.Context, s ManagedState, review MaintenanceReview, retired string, commit func() error, e maintenanceRecoveryEnvironment) error {
	if commit == nil || !strings.HasPrefix(retired, ".vere.lock.recovered-") || strings.ContainsAny(retired, "/\\") || len(retired) > 128 {
		return errors.New("invalid recovery receipt path or commit callback")
	}
	var held *os.File
	defer func() {
		if held != nil {
			held.Close()
		}
	}()
	current, err := reviewMaintenance(ctx, s, retired, &held, e)
	if err != nil {
		return err
	}
	if current.Digest() != review.Digest() {
		return errors.New("maintenance review changed; quarantine retained")
	}
	q, _, err := maintenanceSession(ctx, s, e)
	if err != nil {
		return err
	}
	root, err := os.OpenRoot(q.pierPath())
	if err != nil {
		return err
	}
	defer root.Close()
	if review.Lock != nil {
		original, err := root.Lstat(".vere.lock")
		if err == nil {
			locked, err := held.Stat()
			if err != nil || !os.SameFile(original, locked) {
				return errors.New("Vere lock replaced before retirement")
			}
			dir, err := root.Open(".")
			if err != nil {
				return err
			}
			defer dir.Close()
			if err = unix.Renameat2(int(dir.Fd()), ".vere.lock", int(dir.Fd()), retired, unix.RENAME_NOREPLACE); err != nil {
				return err
			}
			if err = dir.Sync(); err != nil {
				return err
			}
		} else if !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	if _, err := root.Lstat(".vere.lock"); !errors.Is(err, os.ErrNotExist) {
		return errors.New("new Vere lock appeared; quarantine retained")
	}
	tree, err := maintenanceTree(ctx, q.pierPath())
	if err != nil {
		return err
	}
	if tree != review.TreeDigest {
		return errors.New("pier state changed during lock retirement; quarantine retained")
	}
	if err = maintenanceResourcesAbsent(ctx, q, e); err != nil {
		return err
	}
	return commit()
}
