package service

import (
	"context"
	"encoding/json"
	"path/filepath"
	"testing"

	"git.thechristophgroup.org/thelifeandtimes/omabit/internal/projectmanifest"
)

func TestWorkspaceManifestPlanningAndMutationGate(t *testing.T) {
	s, err := New(Options{ConfigDir: filepath.Join(t.TempDir(), "not-created"), RequireAllowed: true})
	if err != nil {
		t.Fatal(err)
	}
	input, _ := json.Marshal(WorkspaceManifestInput{Manifest: projectmanifest.Example("sample")})
	out := s.Call(context.Background(), "project.manifest.plan.v1", input)
	if out.Error != nil {
		t.Fatal(out.Error)
	}
	for _, id := range []string{"project.workspace.submit.v1", "project.manifest.stage.v1"} {
		out = s.Call(context.Background(), id, json.RawMessage(`{}`))
		if out.Error == nil || out.Error.Code != "mutation_disabled" || out.Error.Dispatch != "not-dispatched" {
			t.Fatalf("%s: %+v", id, out)
		}
	}
}
