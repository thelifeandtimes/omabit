//go:build linux && amd64

package runtimequalify

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

func parseMaintenanceActivity(out, id string, now time.Time, interval time.Duration) (*maintenanceActivity, error) {
	var wire struct {
		ID   string    `json:"id"`
		Read time.Time `json:"read"`
		CPU  struct {
			Usage struct {
				Total *uint64 `json:"total_usage"`
			} `json:"cpu_usage"`
		} `json:"cpu_stats"`
		Block struct {
			Entries *[]struct {
				Major, Minor uint64
				Op           string
				Value        *uint64
			} `json:"io_service_bytes_recursive"`
		} `json:"blkio_stats"`
	}
	if len(out) > statsLimit || json.Unmarshal([]byte(out), &wire) != nil || wire.ID != id || !containerIDPattern.MatchString(id) || wire.Read.IsZero() || wire.Read.After(now.Add(5*time.Second)) || now.Sub(wire.Read) > 2*interval {
		return nil, errors.New("unavailable or stale maintenance activity sample")
	}
	s := &maintenanceActivity{read: wire.Read, cpu: wire.CPU.Usage.Total, io: map[string]uint64{}, complete: wire.CPU.Usage.Total != nil && wire.Block.Entries != nil}
	if wire.Block.Entries != nil {
		if len(*wire.Block.Entries) > 512 {
			return nil, errors.New("oversized maintenance I/O sample")
		}
		for _, v := range *wire.Block.Entries {
			// Totals/Sync/Async overlap Read/Write. Never count them as extra progress.
			op := strings.ToLower(v.Op)
			if op != "read" && op != "write" {
				continue
			}
			if v.Value == nil {
				return nil, errors.New("missing maintenance I/O counter")
			}
			key := fmt.Sprintf("%d:%d:%s", v.Major, v.Minor, op)
			if _, ok := s.io[key]; ok {
				return nil, errors.New("duplicate maintenance I/O counter")
			}
			s.io[key] = *v.Value
		}
	}
	return s, nil
}

func (q *qualifier) waitManagedMaintenance(ctx context.Context, index int) (string, error) {
	policy := defaultMaintenanceWaitPolicy()
	if q.d.maintenanceWaitPolicy != nil {
		policy = *q.d.maintenanceWaitPolicy
	}
	if err := policy.validate(); err != nil {
		return "", err
	}
	if q.maintenanceWaitReport == nil {
		return "", errors.New("managed maintenance wait requires its durable report")
	}
	// One deadline covers samples as well as wait calls. Never renew it when a
	// counter resets, metrics fail, or a soft window expires.
	start := time.Now()
	deadline := start.Add(policy.maximum)
	workCtx, cancel := context.WithDeadline(ctx, deadline)
	defer cancel()
	tracker := maintenanceWaitTracker{policy: policy, start: start}
	generation := ""
	report := func(status, detail string) error {
		r := tracker.report(time.Now())
		if status != "" {
			r.Status, r.Detail = status, detail
		}
		return q.maintenanceWaitReport(r)
	}
	fail := func(status string, cause error) (string, error) {
		if ctx.Err() != nil {
			status, cause = "canceled", ctx.Err()
		} else if !time.Now().Before(deadline) {
			status = "deadline"
		}
		return "", errors.Join(cause, report(status, cause.Error()+"; utility was not stopped or retried"))
	}
	inspect := func(readCtx context.Context) (container, error) {
		c, err := q.inspect(readCtx, index)
		if err != nil {
			return c, err
		}
		if err = q.containment(c, q.r.Containers[index].Kind); err != nil {
			return c, err
		}
		started, err := time.Parse(time.RFC3339Nano, c.State.StartedAt)
		if err != nil || started.IsZero() {
			return c, errors.New("maintenance process generation unavailable")
		}
		if generation == "" {
			generation = c.State.StartedAt
		} else if generation != c.State.StartedAt {
			return c, errors.New("maintenance process restarted; outcome requires review")
		}
		if c.State.Paused || c.State.Restarting || c.State.Dead {
			return c, errors.New("maintenance process is paused, restarting or dead")
		}
		return c, nil
	}
	complete := func(c container, out string) (string, error) {
		if *c.State.Running || *c.State.OOMKilled || *c.State.ExitCode != 0 || strings.TrimSpace(out) != "0" {
			return fail("failed", errors.New("maintenance utility did not exit cleanly"))
		}
		if err := report("completed", "Utility exited cleanly; final pier verification remains required"); err != nil {
			return "", err
		}
		return out, nil
	}
	for {
		if err := ctx.Err(); err != nil {
			return fail("canceled", err)
		}
		if !time.Now().Before(deadline) {
			return fail("deadline", errors.New("maintenance maximum wait reached"))
		}
		c, err := inspect(workCtx)
		if err != nil {
			return fail("observation-failed", err)
		}
		if !*c.State.Running {
			return complete(c, strconv.Itoa(*c.State.ExitCode))
		}
		if *c.State.OOMKilled {
			return fail("failed", errors.New("maintenance container reported OOM"))
		}
		sampleCtx, stopSample := context.WithTimeout(workCtx, 3*time.Second)
		var sample *maintenanceActivity
		if q.d.stats != nil {
			out, readErr := q.d.stats(sampleCtx, q.socket, c.ID)
			if readErr == nil && sampleCtx.Err() == nil {
				sample, _ = parseMaintenanceActivity(out, c.ID, time.Now(), policy.interval)
			}
		}
		stopSample()
		tracker.observe(time.Now(), sample)
		r := tracker.report(time.Now())
		if err = q.maintenanceWaitReport(r); err != nil {
			return "", err
		}
		if r.Status == "deadline" || r.Status == "inactive" {
			return "", errors.New(r.Detail)
		}
		waitCtx, stopWait := context.WithTimeout(workCtx, min(policy.interval, time.Until(deadline)))
		out, err := q.control(waitCtx, index, policy.interval, "wait")
		expired := errors.Is(waitCtx.Err(), context.DeadlineExceeded)
		stopWait()
		if err == nil {
			c, err = inspect(workCtx)
			if err != nil {
				return fail("observation-failed", err)
			}
			return complete(c, out)
		}
		if ctx.Err() != nil {
			return fail("canceled", ctx.Err())
		}
		if !time.Now().Before(deadline) {
			return fail("deadline", errors.New("maintenance maximum wait reached"))
		}
		if !expired {
			return fail("observation-failed", err)
		}
		// Only a wait-client slice expired. Re-observe the same process. No new
		// create/start/stop request is issued and no failed operation is manufactured.
	}
}
