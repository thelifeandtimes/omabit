package hostinstall

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/user"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"git.thechristophgroup.org/thelifeandtimes/omabit/internal/rootless"
)

func TestConfigureEngineNetworkPreservesInstalledOwnerAndUpgrade(t *testing.T) {
	f, owner, probe := ownerFixture(t)
	files, _ := rootless.ServiceFiles()
	for name, data := range files {
		f.files[name] = data
	}
	launcher, err := os.ReadFile("../rootless/assets/upstream/dockerd-rootless.sh")
	if err != nil {
		t.Fatal(err)
	}
	f.files["dockerd-rootless.sh"] = launcher
	if _, err := f.i.installOwner(context.Background(), "/bundle", hostPublic(1), []byte("runner"), owner, probe, nil); err != nil {
		t.Fatal(err)
	}
	f.put(owner.Home+"/.local/share/urbit-runner/managed/runner.sqlite", "original state and history", 0600)
	f.put(owner.Piers+"/unrelated/data", "original pier", 0600)
	f.i.lookupUser = func(name string) (*user.User, error) {
		if name != owner.Name {
			t.Fatal(name)
		}
		return &user.User{Username: name, Uid: "942", Gid: "942", HomeDir: owner.Home}, nil
	}
	before := tree(t, f.i.root)
	f.calls = nil
	for _, driver := range []string{"slirp4netns", "slirp4netns"} {
		result, err := f.i.configureEngineNetwork(context.Background(), EngineNetworkOptions{PortDriver: driver, AcknowledgeProjectPortLimit: true})
		if err != nil || result.Partial || result.Reloaded || result.NextStartPortDriver != driver {
			t.Fatal(result, err)
		}
	}
	after := tree(t, f.i.root)
	delete(before, f.i.path(unitPath))
	delete(after, f.i.path(unitPath))
	if !reflect.DeepEqual(before, after) {
		t.Fatal("network selection changed state beyond the engine unit")
	}
	for _, c := range f.calls {
		if !c.isRootlessKitHelp() && (c.path != "/usr/bin/systemctl" || len(c.args) == 0 || c.args[0] != "show") {
			t.Fatal("configuration activated a service", c)
		}
	}
	f.calls = nil
	// Exercise the actual registered-owner update path, not only the unit renderer.
	if _, err := f.i.installOwner(context.Background(), "/bundle", hostPublic(1), []byte("runner"), owner, probe, nil); err != nil {
		t.Fatal("ordinary upgrade lost opted-in unit", err)
	}
	unit, _ := os.ReadFile(f.i.path(unitPath))
	if !bytes.Contains(unit, []byte("PORT_DRIVER=slirp4netns\n")) {
		t.Fatal("ordinary upgrade reverted the driver")
	}
	for _, c := range f.calls {
		if c.path == "/usr/bin/systemctl" && slices.Contains(c.args, rootless.UnitName) && (slices.Contains(c.args, "restart") || slices.Contains(c.args, "stop") || slices.Contains(c.args, "start") || slices.Contains(c.args, "--now")) {
			t.Fatal("upgrade restarted engine", c)
		}
	}
}

func TestEnginePortDriverSelectionSurvivesUpgradeAndReversal(t *testing.T) {
	for _, attached := range []bool{false, true} {
		f, owner, _ := ownerFixture(t)
		files, err := rootless.ServiceFiles()
		if err != nil {
			t.Fatal(err)
		}
		unit := ownerEngineUnit(files[rootless.UnitName], owner)
		if attached {
			unit = bytes.Replace(unit, []byte("DETACH_NETNS=true"), []byte("DETACH_NETNS=false"), 1)
		}
		f.put(unitPath, string(unit), 0644)
		f.put(rootless.InstallDir+"/check-engine.sh", string(ownerEngineCheck(files["check-engine.sh"], owner)), 0755)
		f.put(owner.Piers+"/unrelated/data", "preserve pier identity and history", 0600)
		for _, step := range []struct{ requested, expected string }{{"slirp4netns", "slirp4netns"}, {"", "slirp4netns"}, {"slirp4netns", "slirp4netns"}, {"builtin", "builtin"}, {"", "builtin"}} {
			f.i.enginePortDriver = step.requested
			f.calls = nil
			if _, err := f.i.updateEngineGuard(context.Background(), files, &owner, false); err != nil {
				t.Fatal(step, err)
			}
			got, err := os.ReadFile(f.i.path(unitPath))
			if err != nil || !bytes.Equal(got, enginePortDriverUnit(ownerEngineUnit(files[rootless.UnitName], owner), step.expected)) {
				t.Fatalf("wrong next-start driver for %+v: %s (%v)", step, got, err)
			}
			for _, c := range f.calls {
				if !c.isRootlessKitHelp() {
					t.Fatal("network selection invoked a service", c)
				}
			}
			data, err := os.ReadFile(f.i.path(owner.Piers + "/unrelated/data"))
			if err != nil || string(data) != "preserve pier identity and history" {
				t.Fatal("unrelated data changed")
			}
		}
	}
}

func TestEnginePortDriverRejectsUnreviewedUnitWithoutChangingGuard(t *testing.T) {
	for _, edit := range []string{"\nExecStartPost=/custom\n", "\nEnvironment=DOCKERD_ROOTLESS_ROOTLESSKIT_PORT_DRIVER=builtin\n"} {
		f, owner, _ := ownerFixture(t)
		files, _ := rootless.ServiceFiles()
		previous, _ := rootless.PreviousServiceFiles()
		guard := ownerEngineCheck(previous["check-engine.sh"], owner)
		unit := string(enginePortDriverUnit(ownerEngineUnit(files[rootless.UnitName], owner), "slirp4netns")) + edit
		f.put(unitPath, unit, 0644)
		f.put(rootless.InstallDir+"/check-engine.sh", string(guard), 0755)
		f.i.enginePortDriver = "builtin"
		if _, err := f.i.updateEngineGuard(context.Background(), files, &owner, false); err == nil {
			t.Fatal("accepted administrator changes")
		}
		got, _ := os.ReadFile(f.i.path(unitPath))
		gotGuard, _ := os.ReadFile(f.i.path(rootless.InstallDir + "/check-engine.sh"))
		if string(got) != unit || !bytes.Equal(gotGuard, guard) {
			t.Fatal("changed unit/guard before full validation")
		}
	}
}

func TestEnginePortDriverPublicationFailureCanResume(t *testing.T) {
	f, owner, _ := ownerFixture(t)
	files, _ := rootless.ServiceFiles()
	f.put(unitPath, string(ownerEngineUnit(files[rootless.UnitName], owner)), 0644)
	f.put(rootless.InstallDir+"/check-engine.sh", string(ownerEngineCheck(files["check-engine.sh"], owner)), 0755)
	f.i.enginePortDriver = "slirp4netns"
	f.i.syncDirectory = func(path string) error {
		if path == f.i.path(filepath.Dir(unitPath)) {
			return errors.New("lost acknowledgement")
		}
		return nil
	}
	if _, err := f.i.updateEngineGuard(context.Background(), files, &owner, false); err == nil {
		t.Fatal("lost acknowledgement accepted")
	}
	f.i.syncDirectory = nil
	if _, err := f.i.updateEngineGuard(context.Background(), files, &owner, false); err != nil {
		t.Fatal("recognized partial update did not resume", err)
	}
	f.i.enginePortDriver = ""
	if changed, err := f.i.updateEngineGuard(context.Background(), files, &owner, false); err != nil || changed {
		t.Fatal("ordinary repair changed the resumed selection", changed, err)
	}
}

func TestConfigureEngineNetworkRefusesBeforeEffects(t *testing.T) {
	for _, options := range []EngineNetworkOptions{{}, {PortDriver: "pasta", AcknowledgeProjectPortLimit: true}, {PortDriver: "slirp4netns"}} {
		f, _, _ := ownerFixture(t)
		_, err := f.i.configureEngineNetwork(context.Background(), options)
		if err == nil || f.i.mutated || len(f.calls) != 0 {
			t.Fatal("invalid request reached the host", options, err, f.calls)
		}
	}
	f, _, _ := ownerFixture(t)
	f.i.euid = 1000
	_, err := f.i.configureEngineNetwork(context.Background(), EngineNetworkOptions{PortDriver: "slirp4netns", AcknowledgeProjectPortLimit: true})
	if err == nil || !strings.Contains(err.Error(), "OS authorization") || f.i.mutated || len(f.calls) != 0 {
		t.Fatal("unprivileged request reached the host", err)
	}
}
