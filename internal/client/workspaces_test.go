package client

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"git.thechristophgroup.org/thelifeandtimes/omabit/internal/protocol"
	"git.thechristophgroup.org/thelifeandtimes/omabit/internal/workspace"
)

func TestWorkspaceCheckpointRecordHasExplicitLargerReadBound(t *testing.T) {
	state := workspace.State{Format: 1, ID: strings.Repeat("a", 32)}
	state.Checkpoints = []workspace.Checkpoint{{Name: "large-notes", Metadata: map[string]string{"note": strings.Repeat("x", maxResponseBytes)}}}
	raw, err := json.Marshal(state)
	if err != nil {
		t.Fatal(err)
	}
	c := &Client{httpClient: &http.Client{Transport: exportRoundTrip(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Header: http.Header{protocol.Header: []string{"1"}}, Body: io.NopCloser(strings.NewReader(string(raw)))}, nil
	})}}
	var ordinary workspace.State
	if err = c.do(context.Background(), "GET", "/v1/ordinary", nil, &ordinary, true); err == nil {
		t.Fatal("ordinary response limit was widened")
	}
	got, err := c.Workspace(context.Background(), "sample")
	if err != nil || len(got.Checkpoints) != 1 || len(got.Checkpoints[0].Metadata["note"]) != maxResponseBytes {
		t.Fatalf("checkpoint inventory was truncated: %v", err)
	}
}
