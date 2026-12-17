package projectmanifest

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"strings"
	"syscall"

	"git.thechristophgroup.org/thelifeandtimes/omabit/internal/bootpill"
	"git.thechristophgroup.org/thelifeandtimes/omabit/internal/protocol"
)

type Upload func(context.Context, Artifact, io.Reader) error

// Stage resolves repository-relative files through an already approved root.
// Saved runner manifests contain content bindings, never desktop paths or URLs.
func Stage(ctx context.Context, m Manifest, root *os.Root, upload Upload) (Manifest, error) {
	raw, err := json.Marshal(m)
	if err != nil {
		return m, err
	}
	var out Manifest
	if err = json.Unmarshal(raw, &out); err != nil {
		return m, err
	}
	for name, p := range out.Pills {
		a, err := StageArtifact(ctx, p.Artifact, root, upload)
		if err != nil {
			return m, err
		}
		p.Artifact = a
		if p.Kind == "" {
			p.Kind = "custom"
		}
		out.Pills[name] = p
	}
	stageSettings := func(s *Settings) error {
		if s.Runtime != nil && s.Runtime.Binary != nil {
			a, err := StageArtifact(ctx, *s.Runtime.Binary, root, upload)
			if err != nil {
				return err
			}
			s.Runtime.Binary = &a
		}
		return nil
	}
	if err = stageSettings(&out.Defaults); err != nil {
		return m, err
	}
	for i := range out.Ships {
		if err = stageSettings(&out.Ships[i].Settings); err != nil {
			return m, err
		}
	}
	return out, nil
}

func StageArtifact(ctx context.Context, a Artifact, root *os.Root, upload Upload) (Artifact, error) {
	if err := a.Validate(false); err != nil {
		return a, err
	}
	if a.Source == "" {
		return a, nil
	}
	temp, err := os.MkdirTemp("", "omabit-project-artifact-")
	if err != nil {
		return a, err
	}
	defer os.RemoveAll(temp)
	var expected *protocol.BootPill
	if a.SHA256 != "" && a.Bytes > 0 {
		expected = &protocol.BootPill{SHA256: a.SHA256, Bytes: a.Bytes}
	}
	var path string
	var meta protocol.BootPill
	if strings.HasPrefix(a.Source, "https://") {
		path, meta, err = bootpill.ResolveExpected(ctx, a.Source, temp, expected)
	} else {
		if root == nil || !fs.ValidPath(a.Source) || strings.Contains(a.Source, "\\") {
			return a, errors.New("local artifact source must be relative to the approved repository; use a runtime profile for an installed personal collection")
		}
		f, openErr := root.OpenFile(a.Source, os.O_RDONLY|syscall.O_NONBLOCK, 0)
		if openErr != nil {
			return a, openErr
		}
		info, statErr := f.Stat()
		if statErr != nil || !info.Mode().IsRegular() || info.Size() > 4_000_000_000 {
			f.Close()
			return a, errors.New("artifact must be a bounded regular file")
		}
		path, meta, err = bootpill.Stage(ctx, temp, f, expected)
		f.Close()
	}
	if err != nil {
		return a, err
	}
	if a.SHA256 != "" && a.SHA256 != meta.SHA256 || a.Bytes > 0 && a.Bytes != meta.Bytes {
		return a, errors.New("artifact differs from its manifest binding")
	}
	file, err := bootpill.Open(path)
	if err != nil {
		return a, err
	}
	defer file.Close()
	out := Artifact{SHA256: meta.SHA256, Bytes: meta.Bytes}
	return out, upload(ctx, out, file)
}
