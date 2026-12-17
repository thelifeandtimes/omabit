package managed

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"git.thechristophgroup.org/thelifeandtimes/omabit/internal/projectmanifest"
	"git.thechristophgroup.org/thelifeandtimes/omabit/internal/protocol"
	"git.thechristophgroup.org/thelifeandtimes/omabit/internal/workspace"
)

type workspaceBackend interface {
	WorkspaceEngine(context.Context) (workspace.Engine, error)
}

func (r *Server) serveWorkspaces(w http.ResponseWriter, req *http.Request, actor, role string) {
	if r.workspaces == nil {
		r.respondError(w, conflict("workspace_unsupported", "runner needs manifest project support"))
		return
	}
	// These observations include repository paths, exact runtime/storage bindings
	// and deliberately public fake-fixture codes. They remain operator scoped.
	if role != "operator" {
		r.respondError(w, &fault{403, protocol.APIError{Code: "operator_required", Message: "project workspaces require operator access"}})
		return
	}
	if r.ctx.Err() != nil || r.failed.Load() {
		r.respondError(w, conflict("runner_unavailable", "runner is unavailable"))
		return
	}
	path := strings.TrimPrefix(req.URL.Path, workspace.APIPath)
	fail := func(err error) {
		if errors.Is(err, os.ErrNotExist) {
			r.respondError(w, &fault{404, protocol.APIError{Code: "workspace_not_found", Message: "workspace or operation not found"}})
		} else {
			r.respondError(w, conflict("workspace_error", err.Error()))
		}
	}
	if path == "/_artifacts" && req.Method == http.MethodPost {
		if err := r.beginUpdateBulk(); err != nil {
			fail(err)
			return
		}
		defer r.endUpdateBulk()
		a := projectmanifest.Artifact{SHA256: req.Header.Get("Omabit-Artifact-SHA256"), Bytes: req.ContentLength}
		if err := a.Validate(true); err != nil {
			fail(err)
			return
		}
		ctx, cancel := context.WithTimeout(req.Context(), 10*time.Minute)
		defer cancel()
		stop := context.AfterFunc(r.ctx, cancel)
		defer stop()
		controller := http.NewResponseController(w)
		_ = controller.SetReadDeadline(time.Now().Add(10 * time.Minute))
		_ = controller.SetWriteDeadline(time.Now().Add(11 * time.Minute))
		body := req.Body
		interrupt := context.AfterFunc(ctx, func() {
			_ = controller.SetReadDeadline(time.Now())
			_ = body.Close()
		})
		defer interrupt()
		if err := r.workspaces.PutArtifact(ctx, a, io.LimitReader(req.Body, a.Bytes+1)); err != nil {
			fail(err)
			return
		}
		respond(w, 200, a)
		return
	}
	if path == "" && req.Method == http.MethodGet {
		states, err := r.workspaces.List()
		if err != nil {
			fail(err)
			return
		}
		respond(w, 200, states)
		return
	}
	if path == "/_artifacts" && req.Method == http.MethodGet {
		rows, err := r.workspaces.Artifacts()
		if err != nil {
			fail(err)
			return
		}
		respond(w, 200, rows)
		return
	}
	if path == "" && req.Method == http.MethodPost {
		var in workspace.Request
		decoder := json.NewDecoder(http.MaxBytesReader(w, req.Body, projectmanifest.MaxBytes))
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&in); err != nil {
			r.respondError(w, bad("invalid bounded workspace request"))
			return
		}
		if decoder.Decode(new(any)) != io.EOF {
			r.respondError(w, bad("workspace request has trailing data"))
			return
		}
		state, err := r.workspaces.Submit(actor, in)
		if err != nil {
			fail(err)
			return
		}
		respond(w, http.StatusAccepted, state)
		return
	}
	parts := strings.Split(strings.TrimPrefix(path, "/"), "/")
	if len(parts) == 2 && parts[0] == "_artifacts" && req.Method == http.MethodGet {
		f, size, err := r.workspaces.OpenArtifact(parts[1])
		if err != nil {
			fail(err)
			return
		}
		defer f.Close()
		_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(11 * time.Minute))
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Content-Length", strconv.FormatInt(size, 10))
		w.Header().Set("Omabit-Artifact-SHA256", parts[1])
		w.WriteHeader(http.StatusOK)
		_, _ = io.Copy(w, f)
		return
	}
	if len(parts) >= 1 && !projectmanifest.Name.MatchString(parts[0]) {
		fail(errors.New("invalid workspace selection"))
		return
	}
	if req.Method == http.MethodGet {
		if len(parts) == 1 {
			state, err := r.workspaces.Read(parts[0])
			if err != nil {
				fail(err)
				return
			}
			respond(w, 200, state)
			return
		}
		if len(parts) == 2 && parts[1] == "observe" {
			_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(31 * time.Second))
			ctx, cancel := context.WithTimeout(req.Context(), 30*time.Second)
			defer cancel()
			out, err := r.workspaces.Observe(ctx, parts[0])
			if err != nil {
				fail(err)
				return
			}
			respond(w, 200, out)
			return
		}
		if len(parts) == 3 && parts[1] == "operations" {
			op, err := r.workspaces.Operation(parts[0], parts[2])
			if err != nil {
				fail(err)
				return
			}
			respond(w, 200, op)
			return
		}
	}
	r.respondError(w, bad("unsupported workspace endpoint"))
}
