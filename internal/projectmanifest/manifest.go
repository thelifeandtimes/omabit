// Package projectmanifest defines the portable, fake-only omabit.manifest contract.
// Reading or resolving a manifest never starts a process or runs repository code.
package projectmanifest

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"regexp"
	"slices"
	"strings"

	"git.thechristophgroup.org/thelifeandtimes/omabit/internal/protocol"
	"git.thechristophgroup.org/thelifeandtimes/omabit/internal/runtimeprofile"
)

const Filename = "omabit.manifest"
const MaxBytes = 1 << 20
const Version = 1

var Name = regexp.MustCompile(`^[a-z][a-z0-9-]{0,47}$`)
var Digest = regexp.MustCompile(`^[0-9a-f]{64}$`)

// Artifact can name a local repository file or HTTPS source before staging.
// The runner accepts only a staged SHA256/byte binding, never a source path/URL.
type Artifact struct {
	Source string `json:"source,omitempty"`
	SHA256 string `json:"sha256,omitempty"`
	Bytes  int64  `json:"bytes,omitempty"`
}

type Runtime struct {
	Profile string    `json:"profile,omitempty"`
	Image   string    `json:"image,omitempty"`
	Binary  *Artifact `json:"binary,omitempty"`
}

type Settings struct {
	Loom            *uint8   `json:"loom,omitempty"`
	NativeControl   *bool    `json:"native_control,omitempty"`
	MemoryGiB       *uint64  `json:"memory_gib,omitempty"`
	CPUCores        *float64 `json:"cpu_cores,omitempty"`
	SnapshotMinutes *uint32  `json:"snapshot_minutes,omitempty"`
	Runtime         *Runtime `json:"runtime,omitempty"`
	Pill            string   `json:"pill,omitempty"`
}

// Budget thresholds are advisory. They never throttle, kill or delete ships.
type Budget struct {
	MemoryGiB float64 `json:"memory_gib,omitempty"`
	CPUCores  float64 `json:"cpu_cores,omitempty"`
	DiskGiB   float64 `json:"disk_gib,omitempty"`
}

type Workflow struct {
	Parallel     int    `json:"parallel,omitempty"`
	ReadySeconds int    `json:"ready_seconds,omitempty"`
	StopSeconds  int    `json:"stop_seconds,omitempty"`
	CopyMethod   string `json:"copy_method,omitempty"`
}

type Pill struct {
	Artifact
	Kind        string            `json:"kind,omitempty"`
	Description string            `json:"description,omitempty"`
	Provenance  map[string]string `json:"provenance,omitempty"`
}

type MemberSpec struct {
	ID        string   `json:"id"`
	Ship      string   `json:"ship"`
	Sponsor   string   `json:"sponsor,omitempty"`
	HTTPPort  uint16   `json:"http_port,omitempty"`
	LoginCode string   `json:"login_code,omitempty"`
	Settings  Settings `json:"settings,omitempty"`
}

type Ship = MemberSpec

type Repository struct {
	Name string `json:"name"`
	Path string `json:"path,omitempty"`
	URL  string `json:"url,omitempty"`
}

type Manifest struct {
	Version      int               `json:"version"`
	Project      string            `json:"project"`
	Description  string            `json:"description,omitempty"`
	Budgets      Budget            `json:"budgets,omitempty"`
	Defaults     Settings          `json:"defaults,omitempty"`
	Workflow     Workflow          `json:"workflow,omitempty"`
	Ships        []Ship            `json:"ships"`
	Pills        map[string]Pill   `json:"pills,omitempty"`
	Repositories []Repository      `json:"repositories,omitempty"`
	Metadata     map[string]string `json:"metadata,omitempty"`
}

type Effective struct {
	MemberSpec
	Loom             uint8   `json:"loom"`
	NativeControl    bool    `json:"native_control"`
	MemoryGiB        uint64  `json:"memory_gib"`
	CPUCores         float64 `json:"cpu_cores"`
	SnapshotMinutes  uint32  `json:"snapshot_minutes"`
	Runtime          Runtime `json:"runtime"`
	Pill             string  `json:"pill"`
	InternalHTTPPort uint16  `json:"internal_http_port"`
}

type Plan struct {
	Manifest Manifest    `json:"manifest"`
	Digest   string      `json:"digest"`
	Members  []Effective `json:"members"`
	Workflow Workflow    `json:"workflow"`
	Warnings []string    `json:"warnings"`
}

// SettingsValue freezes the resolved runtime choices for a checkpoint/export.
func (e Effective) SettingsValue() Settings {
	return Settings{Loom: &e.Loom, NativeControl: &e.NativeControl, MemoryGiB: &e.MemoryGiB, CPUCores: &e.CPUCores, SnapshotMinutes: &e.SnapshotMinutes, Runtime: &e.Runtime, Pill: e.Pill}
}

func Parse(raw []byte) (Manifest, error) {
	var m Manifest
	if len(raw) > MaxBytes {
		return m, errors.New("manifest exceeds 1 MiB")
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if err := d.Decode(&m); err != nil {
		return m, fmt.Errorf("omabit.manifest: %w", err)
	}
	if d.Decode(new(any)) != io.EOF {
		return m, errors.New("manifest must contain one JSON object")
	}
	_, err := m.Resolve(nil)
	return m, err
}

func (a Artifact) Validate(staged bool) error {
	if a.Source == "" && (!Digest.MatchString(a.SHA256) || a.Bytes <= 0) {
		return errors.New("artifact requires a source or SHA256 and byte count")
	}
	if a.SHA256 != "" && !Digest.MatchString(a.SHA256) || a.Bytes < 0 || a.Bytes > 4_000_000_000 {
		return errors.New("invalid artifact digest or size")
	}
	if staged && (a.Source != "" || !Digest.MatchString(a.SHA256) || a.Bytes <= 0) {
		return errors.New("runner requires staged content-addressed artifacts")
	}
	return nil
}

func merge(e *Effective, s Settings) {
	if s.Loom != nil {
		e.Loom = *s.Loom
	}
	if s.NativeControl != nil {
		e.NativeControl = *s.NativeControl
	}
	if s.MemoryGiB != nil {
		e.MemoryGiB = *s.MemoryGiB
	}
	if s.CPUCores != nil {
		e.CPUCores = *s.CPUCores
	}
	if s.SnapshotMinutes != nil {
		e.SnapshotMinutes = *s.SnapshotMinutes
	}
	if s.Runtime != nil {
		e.Runtime = *s.Runtime
	}
	if s.Pill != "" {
		e.Pill = s.Pill
	}
}

func validRuntime(r Runtime) error {
	if r.Profile != "" && (r.Image != "" || r.Binary != nil) {
		return errors.New("choose a runtime profile or an image with an optional personal binary")
	}
	if r.Profile == "" && r.Image == "" {
		return errors.New("runtime requires a profile or container image")
	}
	if strings.ContainsAny(r.Image, " \t\r\n\x00") || strings.HasPrefix(r.Image, "-") || len(r.Image) > 512 {
		return errors.New("invalid runtime image")
	}
	if r.Binary != nil {
		return r.Binary.Validate(false)
	}
	return nil
}

func (m Manifest) Resolve(overrides map[string]Settings) (Plan, error) {
	p := Plan{Manifest: m, Warnings: []string{}}
	fail := func(s string) (Plan, error) { return Plan{}, errors.New(s) }
	if m.Version != Version || !Name.MatchString(m.Project) {
		return fail("manifest requires version 1 and a project name (lowercase letters, digits, hyphens)")
	}
	if len(m.Ships) > 256 {
		return fail("a project supports at most 256 fake ships")
	}
	for _, v := range []float64{m.Budgets.MemoryGiB, m.Budgets.CPUCores, m.Budgets.DiskGiB} {
		if math.IsNaN(v) || math.IsInf(v, 0) || v < 0 {
			return fail("budgets must be finite nonnegative advisory thresholds")
		}
	}
	p.Workflow = m.Workflow
	if p.Workflow.Parallel == 0 {
		p.Workflow.Parallel = 2
	}
	if p.Workflow.ReadySeconds == 0 {
		p.Workflow.ReadySeconds = 1200
	}
	if p.Workflow.StopSeconds == 0 {
		p.Workflow.StopSeconds = 300
	}
	if p.Workflow.CopyMethod == "" {
		p.Workflow.CopyMethod = "auto"
	}
	if p.Workflow.Parallel < 1 || p.Workflow.Parallel > 256 || p.Workflow.ReadySeconds < 1 || p.Workflow.ReadySeconds > 86400 || p.Workflow.StopSeconds < 1 || p.Workflow.StopSeconds > 86400 || !slices.Contains([]string{"auto", "copy", "reflink"}, p.Workflow.CopyMethod) {
		return fail("invalid workflow limits or copy method")
	}
	for name, pill := range m.Pills {
		if !Name.MatchString(name) {
			return fail("invalid pill name")
		}
		if err := pill.Artifact.Validate(false); err != nil {
			return fail(name + ": " + err.Error())
		}
		if pill.Kind != "" && pill.Kind != "brass" && pill.Kind != "solid" && pill.Kind != "custom" {
			return fail("pill kind must be brass, solid or custom")
		}
	}
	ids, ships, ports := map[string]bool{}, map[string]bool{}, map[uint16]bool{}
	for i, s := range m.Ships {
		if !Name.MatchString(s.ID) || ids[s.ID] || !protocol.ValidFakeShip(s.Ship) || ships[s.Ship] {
			return fail("member IDs and canonical fake identities must be valid and unique")
		}
		if s.Sponsor != "" && !protocol.ValidFakeShip(s.Sponsor) {
			return fail("sponsor must be a valid fake identity")
		}
		if s.HTTPPort != 0 && (s.HTTPPort < 1024 || ports[s.HTTPPort]) {
			return fail("published HTTP ports must be distinct and unprivileged")
		}
		ids[s.ID], ships[s.Ship], ports[s.HTTPPort] = true, true, true
		e := Effective{MemberSpec: s, Loom: 31, MemoryGiB: 4, CPUCores: 2, SnapshotMinutes: 2, Runtime: Runtime{Profile: runtimeprofile.OfficialProfile}, Pill: "recommended", InternalHTTPPort: uint16(8080 + i)}
		merge(&e, m.Defaults)
		merge(&e, s.Settings)
		merge(&e, overrides[s.ID])
		if e.Loom < 30 || e.Loom > 34 || e.MemoryGiB < 1 || e.MemoryGiB > 65536 || e.CPUCores <= 0 || e.CPUCores > 65536 || math.IsNaN(e.CPUCores) || math.IsInf(e.CPUCores, 0) || e.SnapshotMinutes < 1 || e.SnapshotMinutes > 1440 {
			return fail("invalid ship loom (30–34), container resources or snapshot interval")
		}
		if err := validRuntime(e.Runtime); err != nil {
			return fail(s.ID + ": " + err.Error())
		}
		if e.Pill != "recommended" {
			if _, ok := m.Pills[e.Pill]; !ok {
				return fail("unknown pill collection entry: " + e.Pill)
			}
		}
		if uint64(1)<<(e.Loom-30) > e.MemoryGiB {
			p.Warnings = append(p.Warnings, fmt.Sprintf("%s: loom address space exceeds the %d GiB container RAM ceiling; loom is not RAM allocation", s.ID, e.MemoryGiB))
		}
		p.Members = append(p.Members, e)
	}
	for id := range overrides {
		if !ids[id] {
			return fail("override names an unknown member: " + id)
		}
	}
	for _, r := range m.Repositories {
		if !Name.MatchString(r.Name) || r.Path == "" && r.URL == "" {
			return fail("repository requires a name and path or URL")
		}
	}
	b, err := json.Marshal(struct {
		Manifest Manifest
		Members  []Effective
		Workflow Workflow
	}{m, p.Members, p.Workflow})
	if err != nil {
		return p, err
	}
	p.Digest = fmt.Sprintf("%x", sha256.Sum256(b))
	return p, nil
}

// Example keeps hierarchy as an editable convention. Sponsor is descriptive;
// it does not provision an Azimuth chain or impose a fake-network admission rule.
func Example(project string) Manifest {
	loom, native := uint8(31), true
	return Manifest{Version: 1, Project: project, Description: "Local fake-ship development network", Budgets: Budget{MemoryGiB: 32, CPUCores: 6, DiskGiB: 40}, Defaults: Settings{Loom: &loom, NativeControl: &native}, Workflow: Workflow{Parallel: 2}, Ships: DefaultHierarchy()}
}

// DefaultHierarchy uses the real address hierarchy under galaxies 0 (~zod)
// and 1 (~nec). The manifest is editable; these choices are conventions only.
func DefaultHierarchy() []Ship {
	// Verified with the release-pinned fake keys and generated brass in VM08.
	// These are editable fake-fixture metadata, not live-ship credentials.
	codes := map[string]string{
		"~zod":                  "lidlut-tabwed-pillex-ridrup",
		"~nec":                  "ropnys-batwyd-nossyt-mapwet",
		"~binzod":               "podrym-dilhul-bontus-dabfyr",
		"~binnec":               "palfen-finrem-watryx-foslyd",
		"~donryg-ribwyt":        "lavtem-siclup-misnus-lomseb",
		"~ribser-poltyc":        "mipmyr-livnep-raltes-dathep",
		"~doznec-donryg-ribwyt": "rivlun-nampex-lagpet-lodped",
		"~doznec-ribser-poltyc": "tolped-sondec-mocmer-barnyl",
	}
	name := func(atom uint64) string {
		var b [8]byte
		binary.LittleEndian.PutUint64(b[:], atom)
		s, err := protocol.ShipFromAtom(b[:])
		if err != nil {
			panic(err)
		}
		return s
	}
	out := []Ship{}
	for _, pair := range [][2]uint64{{0, 0}, {1, 1}, {512, 0}, {513, 1}, {65536 + 512, 512}, {65536 + 513, 513}, {1<<32 | 65536 | 512, 65536 + 512}, {1<<32 | 65536 | 513, 65536 + 513}} {
		ship := name(pair[0])
		sponsor := ""
		if pair[0] >= 256 {
			sponsor = name(pair[1])
		}
		out = append(out, Ship{ID: strings.TrimPrefix(ship, "~"), Ship: ship, Sponsor: sponsor, LoginCode: codes[ship], HTTPPort: uint16(8080 + len(out))})
	}
	return out
}
