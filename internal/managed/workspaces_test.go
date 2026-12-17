package managed

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"git.thechristophgroup.org/thelifeandtimes/omabit/internal/projectmanifest"
	"git.thechristophgroup.org/thelifeandtimes/omabit/internal/workspace"
)

func TestWorkspaceArtifactHTTPBindsRoleAndContent(t *testing.T) {
	m, err := workspace.Open(filepath.Join(t.TempDir(), "workspaces"), "runner", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	data := []byte("disposable fake pill")
	sum := sha256.Sum256(data)
	sha := hex.EncodeToString(sum[:])
	if err = m.PutArtifact(context.Background(), projectmanifest.Artifact{SHA256: sha, Bytes: int64(len(data))}, bytes.NewReader(data)); err != nil {
		t.Fatal(err)
	}
	s := &Server{ctx: context.Background(), workspaces: m}
	path := workspace.APIPath + "/_artifacts/" + sha
	for _, role := range []string{"observer", "operator"} {
		w := httptest.NewRecorder()
		s.serveWorkspaces(w, httptest.NewRequest("GET", path, nil), "actor", role)
		if role == "observer" {
			if w.Code != 403 {
				t.Fatal(w.Code)
			}
		} else if w.Code != 200 || !bytes.Equal(w.Body.Bytes(), data) || w.Header().Get("Omabit-Artifact-SHA256") != sha {
			t.Fatal(w.Code, w.Body.String())
		}
	}
	file := filepath.Join(m.Root, "artifacts", sha)
	if err = os.Chmod(file, 0600); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(file, []byte("tampered"), 0600); err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	s.serveWorkspaces(w, httptest.NewRequest("GET", path, nil), "actor", "operator")
	if w.Code != 409 || bytes.Contains(w.Body.Bytes(), []byte("tampered")) {
		t.Fatal("corrupt content was served", w.Code)
	}
}

func TestWorkspaceArtifactUploadExtendsShortServerDeadline(t *testing.T) {
	m, err := workspace.Open(filepath.Join(t.TempDir(), "workspaces"), "runner", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	r := &Server{ctx: context.Background(), workspaces: m}
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) { r.serveWorkspaces(w, req, "actor", "operator") }))
	srv.Config.ReadTimeout = 50 * time.Millisecond
	srv.Config.WriteTimeout = 50 * time.Millisecond
	srv.Start()
	defer srv.Close()
	c, err := net.Dial("tcp", srv.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	_ = c.SetDeadline(time.Now().Add(3 * time.Second))
	data := []byte("slow artifact fixture")
	sha := fmt.Sprintf("%x", sha256.Sum256(data))
	_, err = fmt.Fprintf(c, "POST %s/_artifacts HTTP/1.1\r\nHost: runner\r\nContent-Length: %d\r\nOmabit-Artifact-SHA256: %s\r\nConnection: close\r\n\r\n", workspace.APIPath, len(data), sha)
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(150 * time.Millisecond)
	if _, err = c.Write(data); err != nil {
		t.Fatal(err)
	}
	response, err := http.ReadResponse(bufio.NewReader(c), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		t.Fatal(response.Status)
	}
	f, _, err := m.OpenArtifact(sha)
	if err != nil {
		t.Fatal(err)
	}
	f.Close()
}
