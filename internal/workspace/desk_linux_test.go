//go:build linux

package workspace

import (
	"context"
	"strings"
	"testing"

	"git.thechristophgroup.org/thelifeandtimes/omabit/internal/apppolicy"
)

func deskFixture(t *testing.T) (*Manager, *testEngine, State) {
	t.Helper()
	m, e, manifest := fixture(t)
	s := submit(t, m, Request{Project: manifest.Project, Action: "up", Manifest: &manifest})
	success(t, s)
	for id, c := range e.containers {
		c.State.StartedAt = "2026-12-22T00:00:00Z"
		e.containers[id] = c
	}
	return m, e, s
}

func TestDeskTargetsSeparateProjectsAndGenerations(t *testing.T) {
	member := Member{}
	member.Config.ID = "zod"
	first := State{ID: strings.Repeat("1", 32), Generation: 1}
	second := State{ID: strings.Repeat("2", 32), Generation: 1}
	a, b := DeskTarget(first, member), DeskTarget(second, member)
	if a.Validate() != nil || !IsDeskTarget(a) || a.InstanceID == b.InstanceID || a == b {
		t.Fatal("projects sharing a member name share a target", a, b)
	}
	first.Generation++
	if DeskTarget(first, member) == a {
		t.Fatal("replacement fleet inherited its predecessor's target")
	}
	if IsDeskTarget(apppolicy.Target{InstanceID: "zod"}) || IsDeskTarget(apppolicy.Target{InstanceID: "zod", ProjectID: "network", Generation: 1, Creator: "resume-1"}) {
		t.Fatal("another ship family was claimed")
	}
	member.Config.ID = strings.Repeat("a", 48) // longest manifest member name
	if DeskTarget(second, member).Validate() != nil {
		t.Fatal("valid member name cannot be targeted")
	}
	if DeskTarget(State{ID: "short", Generation: 1}, member) != (apppolicy.Target{}) {
		t.Fatal("unidentified project received a target")
	}
}

func TestSelectDeskRequiresIdleCurrentRunningMember(t *testing.T) {
	_, _, s := deskFixture(t)
	target := DeskTarget(s, s.Members[0])
	for name, change := range map[string]func(*State){
		"ok":          func(*State) {},
		"busy":        func(s *State) { s.Operation.Status = "running" },
		"recovery":    func(s *State) { s.RecoveryRequired = true },
		"stopped":     func(s *State) { s.Members[0].State = "stopped" },
		"generation":  func(s *State) { s.Generation++ },
		"replacement": func(s *State) { s.ID = strings.Repeat("9", 32) },
		"deleted":     func(s *State) { s.Deleted = true },
	} {
		t.Run(name, func(t *testing.T) {
			changed := clone(s)
			change(&changed)
			got, err := SelectDesk([]State{changed}, target)
			if (err == nil) != (name == "ok") {
				t.Fatal(got, err)
			}
			if name == "ok" && got.Member.ContainerID != s.Members[0].ContainerID {
				t.Fatal("wrong member selected")
			}
		})
	}
	desk := target
	desk.Desk = "leaf"
	if _, err := SelectDesk([]State{s}, desk); err != nil {
		t.Fatal("desk name changed the selected ship", err)
	}
	stopped := clone(s)
	stopped.Members[0].State = "stopped"
	if !DeskReady(stopped, stopped.Members[0]) {
		t.Fatal("stopping a member discarded its permissions")
	}
}

func TestDeskInspectDetectsChangedOwnershipAndRestart(t *testing.T) {
	_, e, s := deskFixture(t)
	selected, err := SelectDesk([]State{s}, DeskTarget(s, s.Members[0]))
	if err != nil {
		t.Fatal(err)
	}
	before, err := selected.Inspect(context.Background(), e)
	if err != nil {
		t.Fatal(err)
	}
	id := s.Members[0].ContainerID
	original := e.containers[id]
	for name, change := range map[string]func(*dockerContainer){
		"stopped": func(c *dockerContainer) { c.State.Running = false },
		"paused":  func(c *dockerContainer) { c.State.Paused = true },
		"network": func(c *dockerContainer) { c.HostConfig.NetworkMode = "host" },
		"mount":   func(c *dockerContainer) { c.Mounts = nil },
		"image":   func(c *dockerContainer) { c.Image = "sha256:other" },
	} {
		c := original
		change(&c)
		e.containers[id] = c
		if _, err := selected.Inspect(context.Background(), e); err == nil {
			t.Fatal("changed container accepted:", name)
		}
	}
	restarted := original
	restarted.State.StartedAt = "2026-12-22T00:00:01Z"
	e.containers[id] = restarted
	after, err := selected.Inspect(context.Background(), e)
	if err != nil || after == before {
		t.Fatal("restart was not distinguishable", err)
	}
}
