//go:build linux

package workspace

import (
	"errors"
	"golang.org/x/sys/unix"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

func ownedFile(s os.FileInfo) error {
	st, ok := s.Sys().(*syscall.Stat_t)
	if !ok || st.Uid != uint32(os.Geteuid()) {
		return errors.New("workspace object has a foreign owner")
	}
	return nil
}
func openPrivateFile(path string) (*os.File, error) {
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	s, err := f.Stat()
	if err == nil && (!s.Mode().IsRegular() || s.Mode().Perm()&0022 != 0) {
		err = errors.New("workspace object must be a non-writable regular file")
	}
	if err == nil {
		err = ownedFile(s)
	}
	if err != nil {
		f.Close()
		return nil, err
	}
	return f, nil
}

func retireVereLock(path, operation string) error {
	f, err := os.OpenFile(path, os.O_RDWR|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || !st.Mode().IsRegular() || ownedFile(st) != nil || st.Size() > 32 {
		return errors.New("unexpected Vere lock object")
	}
	if err = unix.FcntlFlock(f.Fd(), unix.F_OFD_SETLK, &unix.Flock_t{Type: unix.F_WRLCK, Len: 1}); err != nil {
		return errors.New("Vere still owns its process lock")
	}
	b, err := io.ReadAll(io.LimitReader(f, 33))
	if err != nil || strings.TrimSpace(string(b)) != "1" {
		return errors.New("only a confirmed container PID-1 lock can be retired")
	}
	current, err := os.Lstat(path)
	if err != nil || !os.SameFile(st, current) {
		return errors.New("Vere lock changed")
	}
	return os.Rename(path, path+".retired-"+operation)
}

// Keep native Vere locks held across explicit deletion. Docker mount inventory
// alone cannot account for a developer starting a native process on a saved copy.
func holdTreeLocks(path string) (func(), error) {
	var held []*os.File
	release := func() {
		for _, f := range held {
			_ = f.Close()
		}
	}
	entries := 0
	err := filepath.WalkDir(path, func(path string, entry os.DirEntry, err error) error {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		entries++
		if entries > 1_000_000 {
			return errors.New("cleanup inventory exceeds limit")
		}
		if entry.Name() != ".vere.lock" {
			return nil
		}
		f, err := os.OpenFile(path, os.O_RDWR|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
		if err != nil {
			return err
		}
		held = append(held, f)
		st, err := f.Stat()
		if err != nil || !st.Mode().IsRegular() || ownedFile(st) != nil {
			return errors.New("unexpected Vere lock during cleanup")
		}
		if err := unix.FcntlFlock(f.Fd(), unix.F_OFD_SETLK, &unix.Flock_t{Type: unix.F_WRLCK, Len: 1}); err != nil {
			return errors.New("native Vere writer still owns a project copy")
		}
		current, err := os.Lstat(path)
		if err != nil || !os.SameFile(st, current) {
			return errors.New("Vere lock changed during cleanup")
		}
		return nil
	})
	if err != nil {
		release()
		return nil, err
	}
	return release, nil
}
