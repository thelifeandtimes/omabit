//go:build linux

package workspace

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"git.thechristophgroup.org/thelifeandtimes/omabit/internal/projectmanifest"
	"git.thechristophgroup.org/thelifeandtimes/omabit/internal/protocol"
)

func (m *Manager) validatePaths(s State) error {
	base := m.projectDir(s.Manifest.Project)
	memberPaths := func(members []Member, dir string) error {
		seen := map[string]bool{}
		for _, member := range members {
			if !projectmanifest.Name.MatchString(member.Config.ID) || seen[member.Config.ID] || !protocol.ValidFakeShip(member.Config.Ship) || dir == "" || member.Pier != filepath.Join(dir, member.Config.ID, strings.TrimPrefix(member.Config.Ship, "~")) {
				return errors.New("saved member path/identity differs from its project")
			}
			seen[member.Config.ID] = true
			if member.NativeSocket != "" && member.NativeSocket != filepath.Join(member.Pier, ".urb/conn.sock") {
				return errors.New("saved native socket escapes its pier")
			}
		}
		return nil
	}
	if s.WorkingDirectory != "" && s.WorkingDirectory != filepath.Join(base, "working", fmt.Sprintf("g%d", s.Generation)) {
		return errors.New("saved working directory differs from project generation")
	}
	if err := memberPaths(s.Members, s.WorkingDirectory); err != nil {
		return err
	}
	for _, cp := range s.Checkpoints {
		if !projectmanifest.Name.MatchString(cp.Name) || cp.Directory != filepath.Join(base, "checkpoints", cp.Name) {
			return errors.New("saved checkpoint path differs from project")
		}
		if err := memberPaths(cp.Members, cp.Directory); err != nil {
			return err
		}
	}
	if p := s.Publication; p != nil {
		stage := filepath.Join(base, "staging") + string(filepath.Separator)
		if filepath.Clean(p.Source) != p.Source || !strings.HasPrefix(p.Source, stage) {
			return errors.New("prepared source escapes project staging")
		}
		switch p.Kind {
		case "checkpoint":
			if p.Checkpoint == nil || !projectmanifest.Name.MatchString(p.Checkpoint.Name) || p.Destination != filepath.Join(base, "checkpoints", p.Checkpoint.Name) || p.Checkpoint.Directory != p.Destination {
				return errors.New("prepared checkpoint escapes project")
			}
			return memberPaths(p.Checkpoint.Members, p.Destination)
		case "working-fleet":
			if p.Fleet == nil || p.Destination != filepath.Join(base, "working", fmt.Sprintf("g%d", p.Fleet.Generation)) {
				return errors.New("prepared fleet escapes project")
			}
			return memberPaths(p.Fleet.Members, p.Destination)
		case "member":
			if p.Member == nil || p.Destination != p.Member.Pier {
				return errors.New("prepared member escapes project")
			}
			return memberPaths([]Member{*p.Member}, s.WorkingDirectory)
		default:
			return errors.New("invalid saved publication")
		}
	}
	return nil
}
