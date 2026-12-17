//go:build linux && amd64

package runtimequalify

import (
	"context"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Test the real owned Unix-socket API boundary. Accepting a POST receipt is not
// proof that slirp4netns can reach a container's private bridge IP.
func TestProjectPortsRejectSlirpBeforePublication(t *testing.T) {
	for _, driver := range []string{"builtin", "slirp4netns", "pesto", ""} {
		t.Run(driver, func(t *testing.T) {
			f := fixture(t)
			q := &qualifier{d: f.d, uid: 12345, gid: 12345}
			dir := filepath.Join(f.d.runtimeDir, "rootlesskit")
			if err := os.Mkdir(dir, 0755); err != nil {
				t.Fatal(err)
			}
			listener, err := net.Listen("unix", filepath.Join(dir, "api.sock"))
			if err != nil {
				t.Fatal(err)
			}
			server := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != "GET" || r.URL.Path != "/v1/info" {
					t.Error("driver check reached a mutation", r.Method, r.URL.Path)
					w.WriteHeader(400)
					return
				}
				_, _ = w.Write([]byte(`{"portDriver":{"driver":"` + driver + `","protos":["tcp4"]}}`))
			})}
			go server.Serve(listener)
			t.Cleanup(func() { server.Close() })
			err = q.checkProjectPorts(context.Background())
			if (err == nil) != (driver == "builtin") {
				t.Fatal(driver, err)
			}
			if driver == "slirp4netns" && !strings.Contains(err.Error(), "direct bridge-IP") {
				t.Fatal("missing actionable compatibility limit", err)
			}
		})
	}
}
