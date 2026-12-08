//go:build linux

package workspace

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"
)

func (m *Manager) Observe(ctx context.Context, project string) (Observation, error) {
	s, err := m.Read(project)
	if err != nil {
		return Observation{}, err
	}
	o := Observation{State: s, ObservedAt: time.Now().UTC(), Alerts: []Alert{}, Usage: Usage{Mode: "advisory", HostCPUs: runtime.NumCPU(), Scope: "project working generations, checkpoints, staging and metadata plus referenced pill/runtime artifact inode allocation; excludes shared Docker image layers and engine storage; shared extents may be counted more than once"}}
	e, engineErr := m.Engine(ctx)
	ids := []string{}
	indices := map[string]int{}
	known := engineErr == nil
	if engineErr != nil {
		o.Usage.Errors = append(o.Usage.Errors, engineErr.Error())
	}
	for i := range o.State.Members {
		member := &o.State.Members[i]
		member.MemoryBytes = nil
		member.CPUCores = nil
		if member.ContainerName == "" {
			continue
		}
		if engineErr != nil {
			member.State = "unknown"
			continue
		}
		c, err := ownedContainer(ctx, e, &s, member.ContainerName, member.ContainerID, member.Config.ID)
		if err != nil {
			member.State = "unknown"
			member.Error = err.Error()
			known = false
			continue
		}
		if c == nil {
			member.State = "absent"
			continue
		}
		member.ContainerID = c.ID
		member.State = c.State.Status
		member.OOMKilled = c.State.OOMKilled
		exit := c.State.ExitCode
		member.ExitCode = &exit
		if c.State.Running {
			ids = append(ids, c.ID)
			indices[c.ID] = i
		}
	}
	if engineErr == nil && s.AnchorName != "" {
		c, err := ownedContainer(ctx, e, &s, s.AnchorName, s.AnchorID, "anchor")
		if err != nil {
			known = false
			o.Usage.Errors = append(o.Usage.Errors, "network helper observation unavailable")
		} else if c != nil && c.State.Running {
			ids = append(ids, c.ID)
			indices[c.ID] = -1
		}
	}
	var totalRAM uint64
	var totalCPU float64
	if len(ids) > 0 && engineErr == nil {
		args := []string{"container", "stats", "--no-stream", "--no-trunc", "--format", "{{json .}}"}
		out, err := e.Run(ctx, append(args, ids...)...)
		if err != nil {
			known = false
			o.Usage.Errors = append(o.Usage.Errors, "runtime usage unavailable")
		} else {
			seen := map[string]bool{}
			scanner := bufio.NewScanner(strings.NewReader(out))
			scanner.Buffer(make([]byte, 4096), 1<<20)
			for scanner.Scan() {
				var row struct{ ID, Container, MemUsage, CPUPerc string }
				if json.Unmarshal(scanner.Bytes(), &row) != nil {
					known = false
					break
				}
				id := row.ID
				if id == "" {
					id = row.Container
				}
				i, ok := indices[id]
				if !ok || seen[id] {
					known = false
					break
				}
				seen[id] = true
				memory, err := parseBytes(strings.TrimSpace(strings.SplitN(row.MemUsage, "/", 2)[0]))
				cpu, ce := strconv.ParseFloat(strings.TrimSuffix(row.CPUPerc, "%"), 64)
				if err != nil || ce != nil || cpu < 0 {
					known = false
					break
				}
				cpu /= 100
				if i >= 0 {
					o.State.Members[i].MemoryBytes = &memory
					o.State.Members[i].CPUCores = &cpu
				}
				totalRAM += memory
				totalCPU += cpu
			}
			if scanner.Err() != nil || len(seen) != len(ids) {
				known = false
			}
		}
	}
	if known {
		o.Usage.MemoryBytes = &totalRAM
		o.Usage.CPUCores = &totalCPU
	}
	allocated, err := allocatedTree(ctx, m.projectDir(project))
	if err != nil {
		o.Usage.Errors = append(o.Usage.Errors, "project disk measurement unavailable: "+err.Error())
	} else {
		refs := map[string]bool{}
		add := func(hash string) {
			if hash != "" {
				refs[hash] = true
			}
		}
		for _, pill := range s.Pills {
			add(pill.SHA256)
		}
		for _, member := range s.Members {
			if member.Config.Runtime.Binary != nil {
				add(member.Config.Runtime.Binary.SHA256)
			}
		}
		for _, cp := range s.Checkpoints {
			for _, p := range cp.Pills {
				add(p.SHA256)
			}
			for _, member := range cp.Members {
				if member.Config.Runtime.Binary != nil {
					add(member.Config.Runtime.Binary.SHA256)
				}
			}
		}
		complete := true
		for ref := range refs {
			st, err := os.Lstat(filepath.Join(m.Root, "artifacts", ref))
			if err != nil || !st.Mode().IsRegular() {
				complete = false
				break
			}
			allocated += uint64(st.Sys().(*syscall.Stat_t).Blocks) * 512
		}
		if complete {
			o.Usage.DiskBytes = &allocated
		} else {
			o.Usage.Errors = append(o.Usage.Errors, "referenced artifact disk measurement unavailable")
		}
	}
	if f, err := os.Open("/proc/meminfo"); err == nil {
		scanner := bufio.NewScanner(f)
		for scanner.Scan() {
			fields := strings.Fields(scanner.Text())
			if len(fields) == 3 && fields[0] == "MemAvailable:" {
				n, err := strconv.ParseUint(fields[1], 10, 64)
				if err == nil {
					n *= 1024
					o.Usage.HostAvailableMemoryBytes = &n
				}
			}
		}
		f.Close()
	}
	var stat syscall.Statfs_t
	if syscall.Statfs(m.Root, &stat) == nil {
		n := stat.Bavail * uint64(stat.Bsize)
		o.Usage.HostAvailableDiskBytes = &n
	}
	threshold := func(code string, value, limit float64) {
		if limit > 0 && value > limit {
			o.Alerts = append(o.Alerts, Alert{Code: code, Message: fmt.Sprintf("%s exceeds the configured advisory threshold; no automatic stop or cleanup", code), Observed: value, Threshold: limit})
		}
	}
	if o.Usage.MemoryBytes != nil {
		threshold("memory_gib", float64(*o.Usage.MemoryBytes)/(1<<30), s.Manifest.Budgets.MemoryGiB)
	}
	if o.Usage.CPUCores != nil {
		threshold("cpu_cores", *o.Usage.CPUCores, s.Manifest.Budgets.CPUCores)
	}
	if o.Usage.DiskBytes != nil {
		threshold("disk_gib", float64(*o.Usage.DiskBytes)/(1<<30), s.Manifest.Budgets.DiskGiB)
	}
	if plan, err := s.Manifest.Resolve(nil); err == nil {
		for _, warning := range plan.Warnings {
			o.Alerts = append(o.Alerts, Alert{Code: "configuration", Message: warning})
		}
	}
	for _, member := range o.State.Members {
		if member.OOMKilled {
			o.Alerts = append(o.Alerts, Alert{Code: "oom_killed", Message: member.Config.ID + " was OOM-killed; inspect its outcome and resource settings"})
		}
	}
	if current, err := m.Read(project); err != nil || current.UpdatedAt != s.UpdatedAt {
		return Observation{}, errors.New("project changed during observation; refresh")
	}
	return o, nil
}

func allocatedTree(ctx context.Context, path string) (uint64, error) {
	var bytes uint64
	count := 0
	seen := map[[2]uint64]bool{}
	err := filepath.WalkDir(path, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if err = ctx.Err(); err != nil {
			return err
		}
		count++
		if count > 1_000_000 {
			return errors.New("disk census entry limit exceeded")
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return errors.New("disk census encountered a symbolic link")
		}
		st, ok := info.Sys().(*syscall.Stat_t)
		if !ok {
			return errors.New("disk allocation unknown")
		}
		key := [2]uint64{st.Dev, st.Ino}
		if !seen[key] {
			seen[key] = true
			bytes += uint64(st.Blocks) * 512
		}
		return nil
	})
	return bytes, err
}

func parseBytes(text string) (uint64, error) {
	for _, unit := range []struct {
		name  string
		scale float64
	}{{"GiB", 1 << 30}, {"MiB", 1 << 20}, {"KiB", 1 << 10}, {"GB", 1e9}, {"MB", 1e6}, {"kB", 1e3}, {"B", 1}} {
		if strings.HasSuffix(text, unit.name) {
			n, err := strconv.ParseFloat(strings.TrimSpace(strings.TrimSuffix(text, unit.name)), 64)
			if err != nil || n < 0 || n > float64(^uint64(0))/unit.scale {
				return 0, errors.New("invalid byte observation")
			}
			return uint64(n * unit.scale), nil
		}
	}
	return 0, errors.New("unknown byte unit")
}
