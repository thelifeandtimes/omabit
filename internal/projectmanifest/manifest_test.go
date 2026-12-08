package projectmanifest

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestManifestOverridesAreRecordedAndFalseIsExplicit(t *testing.T) {
	m := Example("fixture")
	loom, ram, off := uint8(34), uint64(8), false
	m.Defaults.Loom = &loom
	m.Ships[0].Settings.MemoryGiB = &ram
	p, err := m.Resolve(map[string]Settings{"zod": {NativeControl: &off}})
	if err != nil {
		t.Fatal(err)
	}
	if p.Members[0].NativeControl || p.Members[0].Loom != 34 || p.Members[0].MemoryGiB != 8 || len(p.Warnings) == 0 {
		t.Fatalf("wrong effective settings: %+v", p)
	}
	other, _ := m.Resolve(nil)
	if other.Digest == p.Digest || !other.Members[0].NativeControl {
		t.Fatal("overrides were not bound separately")
	}
	b, _ := json.Marshal(m)
	parsed, err := Parse(b)
	if err != nil {
		t.Fatal(err)
	}
	round, _ := parsed.Resolve(nil)
	if round.Digest != other.Digest {
		t.Fatal("manifest digest changed during round trip")
	}
}

func TestManifestRejectsAmbiguousInputs(t *testing.T) {
	for _, edit := range []func(*Manifest){func(m *Manifest) { m.Version = 2 }, func(m *Manifest) { m.Ships[1].Ship = m.Ships[0].Ship }, func(m *Manifest) { m.Ships[1].HTTPPort = m.Ships[0].HTTPPort }, func(m *Manifest) { m.Workflow.Parallel = -1 }, func(m *Manifest) { m.Defaults.Runtime = &Runtime{Profile: "official", Image: "example"} }, func(m *Manifest) { m.Defaults.Pill = "missing" }} {
		m := Example("fixture")
		edit(&m)
		if _, err := m.Resolve(nil); err == nil {
			t.Fatal("invalid manifest accepted")
		}
	}
	m := Example("fixture")
	b, _ := json.Marshal(m)
	if _, err := Parse(append(b, []byte(` {}`)...)); err == nil {
		t.Fatal("trailing data accepted")
	}
	if _, err := Parse([]byte(strings.Replace(string(b), `"version":1`, `"unknown":1,"version":1`, 1))); err == nil {
		t.Fatal("unknown field accepted")
	}
}

func TestHierarchyIsConventionAndPersonalRuntimeNeedsNoVetting(t *testing.T) {
	m := Example("fixture")
	m.Ships = []Ship{{ID: "planet", Ship: "~sampel-palnet", Sponsor: "~binzod"}}
	m.Defaults.Runtime = &Runtime{Image: "personal/vere:experiment"}
	p, err := m.Resolve(nil)
	if err != nil {
		t.Fatal(err)
	}
	if p.Members[0].Runtime.Image != "personal/vere:experiment" {
		t.Fatal("personal runtime was replaced")
	}
}
