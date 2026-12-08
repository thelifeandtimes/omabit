//go:build linux

package workspace

import (
	"context"
	"encoding/json"
	"errors"
	"golang.org/x/sys/unix"
	"os"
	"path/filepath"
	"slices"

	"git.thechristophgroup.org/thelifeandtimes/omabit/internal/piercopy"
	"git.thechristophgroup.org/thelifeandtimes/omabit/internal/projectmanifest"
)

// Publication is saved before a directory rename. It describes a prepared copy,
// never work to repeat. Reconcile can adopt a completed rename or retain an
// unpublished staging directory without rerunning the original operation.
type Publication struct {
	Kind        string            `json:"kind"`
	Source      string            `json:"source"`
	Destination string            `json:"destination"`
	Checkpoint  *Checkpoint       `json:"checkpoint,omitempty"`
	Fleet       *PublishedFleet   `json:"fleet,omitempty"`
	Member      *Member           `json:"member,omitempty"`
	Hashes      map[string]string `json:"hashes"`
}

type PublishedFleet struct {
	Generation uint64                          `json:"generation"`
	Members    []Member                        `json:"members"`
	Manifest   projectmanifest.Manifest        `json:"manifest"`
	Pills      map[string]projectmanifest.Pill `json:"pills"`
	BasedOn    string                          `json:"based_on"`
	PlanDigest string                          `json:"plan_digest"`
}

func clone[T any](v T) T {
	b, _ := json.Marshal(v)
	var out T
	if err := json.Unmarshal(b, &out); err != nil {
		panic(err)
	}
	return out
}

func syncDir(path string) error {
	d, err := os.Open(path)
	if err != nil {
		return err
	}
	defer d.Close()
	return d.Sync()
}

func (m *Manager) publish(s *State, p Publication) error {
	if s.Publication != nil {
		return errors.New("an earlier publication needs reconciliation")
	}
	if _, err := os.Lstat(p.Destination); !errors.Is(err, os.ErrNotExist) {
		return errors.New("publication destination already exists")
	}
	s.Publication = &p
	if err := m.phase(s, "publishing-"+p.Kind); err != nil {
		return err
	}
	if err := unix.Renameat2(unix.AT_FDCWD, p.Source, unix.AT_FDCWD, p.Destination, unix.RENAME_NOREPLACE); err != nil {
		return err
	}
	if err := syncDir(filepath.Dir(p.Destination)); err != nil {
		return err
	}
	if err := syncDir(filepath.Dir(p.Source)); err != nil {
		return err
	}
	return m.adoptPublication(s)
}

func (m *Manager) adoptPublication(s *State) error {
	p := s.Publication
	switch p.Kind {
	case "checkpoint":
		if p.Checkpoint == nil {
			return errors.New("missing prepared checkpoint")
		}
		if !slices.ContainsFunc(s.Checkpoints, func(c Checkpoint) bool { return c.Name == p.Checkpoint.Name }) {
			s.Checkpoints = append(s.Checkpoints, clone(*p.Checkpoint))
		}
	case "working-fleet":
		if p.Fleet == nil {
			return errors.New("missing prepared fleet")
		}
		f := clone(*p.Fleet)
		s.Generation, s.WorkingDirectory, s.Members = f.Generation, p.Destination, f.Members
		s.Manifest, s.Pills, s.BasedOn, s.PlanDigest = f.Manifest, f.Pills, f.BasedOn, f.PlanDigest
	case "member":
		if p.Member == nil {
			return errors.New("missing prepared member")
		}
		found := false
		for i := range s.Members {
			if s.Members[i].Config.ID == p.Member.Config.ID {
				s.Members[i] = clone(*p.Member)
				found = true
			}
		}
		if !found {
			return errors.New("prepared member no longer exists")
		}
	default:
		return errors.New("unknown publication kind")
	}
	s.Publication = nil
	return m.save(s)
}

func (m *Manager) recoverPublication(ctx context.Context, e Engine, s *State) error {
	p := s.Publication
	if p == nil {
		return nil
	}
	_, sourceErr := os.Lstat(p.Source)
	destination, destErr := os.Lstat(p.Destination)
	if sourceErr == nil && errors.Is(destErr, os.ErrNotExist) {
		// The copy was not published. Retain it for explicit discard-staging;
		// no rename is replayed during reconciliation.
		s.Publication = nil
		return m.save(s)
	}
	if !errors.Is(sourceErr, os.ErrNotExist) || destErr != nil || !destination.IsDir() {
		return errors.New("publication paths are ambiguous; inspect the retained operation and storage")
	}
	var members []Member
	switch p.Kind {
	case "checkpoint":
		if p.Checkpoint != nil {
			members = p.Checkpoint.Members
		}
	case "working-fleet":
		if p.Fleet != nil {
			members = p.Fleet.Members
		}
	case "member":
		if p.Member != nil {
			members = []Member{*p.Member}
		}
	}
	if len(members) != len(p.Hashes) {
		return errors.New("incomplete publication fingerprints")
	}
	for _, member := range members {
		if err := assertNoWriter(ctx, e, member.Pier); err != nil {
			return err
		}
		root, err := os.OpenRoot(member.Pier)
		if err != nil {
			return err
		}
		actual, err := piercopy.Measure(ctx, root)
		root.Close()
		if err != nil || actual.Digest != p.Hashes[member.Config.ID] {
			return errors.New("published copy no longer matches its prepared fingerprint")
		}
	}
	return m.adoptPublication(s)
}
