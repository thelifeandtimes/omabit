//go:build linux

package workspace

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"

	"git.thechristophgroup.org/thelifeandtimes/omabit/internal/projectmanifest"
)

// OpenArtifact returns a verified descriptor; an overlapping explicit prune
// cannot invalidate this open file or cause another pathname to be served.
func (m *Manager) OpenArtifact(sha string) (*os.File, int64, error) {
	if !projectmanifest.Digest.MatchString(sha) {
		return nil, 0, errors.New("invalid artifact hash")
	}
	f, err := openPrivateFile(filepath.Join(m.Root, "artifacts", sha))
	if err != nil {
		return nil, 0, err
	}
	h := sha256.New()
	n, err := io.Copy(h, io.LimitReader(f, 4_000_000_001))
	if err != nil || n <= 0 || n > 4_000_000_000 || hex.EncodeToString(h.Sum(nil)) != sha {
		f.Close()
		return nil, 0, errors.New("artifact integrity check failed")
	}
	if _, err = f.Seek(0, 0); err != nil {
		f.Close()
		return nil, 0, err
	}
	return f, n, nil
}

type ArtifactInfo struct {
	SHA256   string   `json:"sha256"`
	Bytes    int64    `json:"bytes"`
	Projects []string `json:"projects"`
}

// Artifacts inventories the runner's personal content collection. References
// include inactive checkpoint generations and pending publications. Receipts
// explain historical artifacts but do not pin deleted projects indefinitely.
func (m *Manager) Artifacts() ([]ArtifactInfo, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.artifacts()
}

func (m *Manager) artifacts() ([]ArtifactInfo, error) {
	states, err := m.List()
	if err != nil {
		return nil, err
	}
	refs := map[string][]string{}
	for _, s := range states {
		if s.Deleted {
			continue
		}
		raw, err := json.Marshal(s)
		if err != nil {
			return nil, err
		}
		var tree any
		if err = json.Unmarshal(raw, &tree); err != nil {
			return nil, err
		}
		var walk func(any)
		walk = func(v any) {
			switch v := v.(type) {
			case map[string]any:
				sha, ok := v["sha256"].(string)
				size, valid := v["bytes"].(float64)
				if ok && valid && size > 0 && projectmanifest.Digest.MatchString(sha) && !slices.Contains(refs[sha], s.Manifest.Project) {
					refs[sha] = append(refs[sha], s.Manifest.Project)
				}
				for _, next := range v {
					walk(next)
				}
			case []any:
				for _, next := range v {
					walk(next)
				}
			}
		}
		walk(tree)
	}
	entries, err := os.ReadDir(filepath.Join(m.Root, "artifacts"))
	if err != nil {
		return nil, err
	}
	out := []ArtifactInfo{}
	for _, entry := range entries {
		if !projectmanifest.Digest.MatchString(entry.Name()) {
			continue
		}
		f, err := openPrivateFile(filepath.Join(m.Root, "artifacts", entry.Name()))
		if err != nil {
			return nil, err
		}
		st, err := f.Stat()
		f.Close()
		if err != nil {
			return nil, err
		}
		projects := refs[entry.Name()]
		if projects == nil {
			projects = []string{}
		}
		out = append(out, ArtifactInfo{SHA256: entry.Name(), Bytes: st.Size(), Projects: projects})
	}
	return out, nil
}

func (m *Manager) pruneArtifacts(s *State) error {
	r := s.Operation.Request
	if !r.Acknowledged || len(r.Artifacts) == 0 || len(r.Artifacts) > 4096 {
		return errors.New("artifact cleanup requires explicit hashes and acknowledgement")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.pruning || m.uploads != 0 || len(m.active) != 1 {
		return errors.New("artifact cleanup lost exclusive admission")
	}
	rows, err := m.artifacts()
	if err != nil {
		return err
	}
	for _, sha := range r.Artifacts {
		if !projectmanifest.Digest.MatchString(sha) {
			return errors.New("invalid artifact hash")
		}
		for _, row := range rows {
			if row.SHA256 == sha && len(row.Projects) > 0 {
				return errors.New("artifact is still referenced by a project, checkpoint or pending operation")
			}
		}
	}
	if err = m.phase(s, "pruning-selected-artifacts"); err != nil {
		return err
	}
	for _, sha := range r.Artifacts {
		if err = os.Remove(filepath.Join(m.Root, "artifacts", sha)); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return syncDir(filepath.Join(m.Root, "artifacts"))
}
