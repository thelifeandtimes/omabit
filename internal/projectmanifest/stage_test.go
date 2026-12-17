package projectmanifest

import (
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"testing"
)

func TestArtifactStagingPinsBytesAndConfinesRepository(t *testing.T) {
	base := t.TempDir()
	repo := filepath.Join(base, "repo")
	if err := os.Mkdir(repo, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "test.pill"), []byte("a brass fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(base, "private"), []byte("outside"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("../private", filepath.Join(repo, "escape")); err != nil {
		t.Fatal(err)
	}
	root, err := os.OpenRoot(repo)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	uploads := 0
	upload := func(_ context.Context, a Artifact, r io.Reader) error {
		uploads++
		b, err := io.ReadAll(r)
		if err != nil {
			return err
		}
		if a.Source != "" || a.Bytes != int64(len(b)) || a.SHA256 != fmt.Sprintf("%x", sha256.Sum256(b)) {
			t.Fatal("unbound upload")
		}
		return nil
	}
	a, err := StageArtifact(context.Background(), Artifact{Source: "test.pill"}, root, upload)
	if err != nil || a.Source != "" || uploads != 1 {
		t.Fatal(a, err)
	}
	for _, source := range []string{"../private", "escape", filepath.Join(base, "private")} {
		if _, err := StageArtifact(context.Background(), Artifact{Source: source}, root, upload); err == nil {
			t.Fatalf("staged outside source %q", source)
		}
	}
	if uploads != 1 {
		t.Fatal("outside source uploaded")
	}
	if _, err := StageArtifact(context.Background(), Artifact{Source: "test.pill", SHA256: a.SHA256, Bytes: a.Bytes + 1}, root, upload); err == nil {
		t.Fatal("changed artifact binding accepted")
	}
}
