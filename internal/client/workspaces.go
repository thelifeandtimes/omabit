package client

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"time"

	"git.thechristophgroup.org/thelifeandtimes/omabit/internal/projectmanifest"
	"git.thechristophgroup.org/thelifeandtimes/omabit/internal/protocol"
	"git.thechristophgroup.org/thelifeandtimes/omabit/internal/workspace"
)

func (c *Client) WorkspaceExportArtifact(ctx context.Context, sha string, output io.Writer) (int64, error) {
	if !projectmanifest.Digest.MatchString(sha) {
		return 0, errors.New("invalid artifact hash")
	}
	req, err := http.NewRequestWithContext(ctx, "GET", "http://runner"+workspace.APIPath+"/_artifacts/"+sha, nil)
	if err != nil {
		return 0, err
	}
	req.Header.Set(protocol.Header, "1")
	hc := *c.httpClient
	hc.Timeout = 10 * time.Minute
	resp, err := hc.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 || resp.Header.Get(protocol.Header) != "1" || resp.Header.Get("Omabit-Artifact-SHA256") != sha || resp.ContentLength <= 0 || resp.ContentLength > 4_000_000_000 {
		return 0, errors.New("artifact export refused or descriptor unavailable")
	}
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(output, h), io.LimitReader(resp.Body, resp.ContentLength+1))
	if err != nil {
		return n, err
	}
	if n != resp.ContentLength || hex.EncodeToString(h.Sum(nil)) != sha {
		return n, errors.New("artifact export integrity check failed")
	}
	return n, nil
}

func (c *Client) Workspaces(ctx context.Context) ([]workspace.State, error) {
	var out []workspace.State
	err := c.doBounded(ctx, "GET", workspace.APIPath, nil, &out, true, 32<<20)
	return out, err
}
func (c *Client) WorkspaceArtifacts(ctx context.Context) ([]workspace.ArtifactInfo, error) {
	var out []workspace.ArtifactInfo
	err := c.doBounded(ctx, "GET", workspace.APIPath+"/_artifacts", nil, &out, true, 32<<20)
	return out, err
}
func (c *Client) Workspace(ctx context.Context, project string) (workspace.State, error) {
	var out workspace.State
	if !projectmanifest.Name.MatchString(project) {
		return out, errors.New("invalid project")
	}
	err := c.doBounded(ctx, "GET", workspace.APIPath+"/"+project, nil, &out, true, 32<<20)
	return out, err
}
func (c *Client) WorkspaceObserve(ctx context.Context, project string) (workspace.Observation, error) {
	var out workspace.Observation
	if !projectmanifest.Name.MatchString(project) {
		return out, errors.New("invalid project")
	}
	scoped := *c
	hc := *c.httpClient
	hc.Timeout = 35 * time.Second
	scoped.httpClient = &hc
	err := scoped.doBounded(ctx, "GET", workspace.APIPath+"/"+project+"/observe", nil, &out, true, 32<<20)
	return out, err
}
func (c *Client) WorkspaceSubmit(ctx context.Context, in workspace.Request) (workspace.State, error) {
	var out workspace.State
	err := c.doBounded(ctx, "POST", workspace.APIPath, in, &out, true, 32<<20)
	return out, err
}
func (c *Client) WorkspaceOperation(ctx context.Context, project, id string) (workspace.Operation, error) {
	var out workspace.Operation
	if !projectmanifest.Name.MatchString(project) || !projectmanifest.Name.MatchString(id) {
		return out, errors.New("invalid project operation")
	}
	err := c.doBounded(ctx, "GET", workspace.APIPath+"/"+project+"/operations/"+id, nil, &out, true, 32<<20)
	return out, err
}

func (c *Client) WorkspaceStage(ctx context.Context, a projectmanifest.Artifact, input io.Reader) error {
	if err := a.Validate(true); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, "POST", "http://runner"+workspace.APIPath+"/_artifacts", input)
	if err != nil {
		return err
	}
	req.ContentLength = a.Bytes
	req.GetBody = nil
	req.Header.Set(protocol.Header, "1")
	req.Header.Set("Omabit-Artifact-SHA256", a.SHA256)
	req.Header.Set("Content-Type", "application/octet-stream")
	hc := *c.httpClient
	hc.Timeout = 10 * time.Minute
	resp, err := hc.Do(req)
	if err != nil {
		return errors.New("artifact upload outcome uncertain; project action was not submitted")
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, 8193))
	if err != nil || len(b) > 8192 || resp.Header.Get(protocol.Header) != "1" {
		return errors.New("artifact upload response unavailable")
	}
	if resp.StatusCode != 200 {
		var p protocol.ErrorResponse
		if json.Unmarshal(b, &p) != nil {
			return errors.New("artifact upload refused")
		}
		return &RemoteError{Status: resp.StatusCode, Problem: p.Error}
	}
	var got projectmanifest.Artifact
	if json.Unmarshal(b, &got) != nil || got != a {
		return errors.New("artifact upload descriptor changed")
	}
	return nil
}
