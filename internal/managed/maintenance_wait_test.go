package managed

import (
	"git.thechristophgroup.org/thelifeandtimes/omabit/internal/protocol"
	"git.thechristophgroup.org/thelifeandtimes/omabit/internal/runtimequalify"
	"testing"
	"time"
)

func TestSnapshotIncludesDurableInFlightMaintenanceWait(t *testing.T) {
	s := testStore(t)
	_, _, err := s.register("owner", registration("alpha", "register", 18080))
	g02Check(t, err)
	v, err := loadInstance(s.db, "alpha")
	g02Check(t, err)
	at := time.Now().UTC().Add(-time.Hour)
	v.Runtime.Maintenance = &runtimequalify.ManagedMaintenance{Kind: "meld", StartedAt: at, Wait: &protocol.MaintenanceWaitReport{Version: 1, Status: "extended-unknown", ObservedAt: at, ElapsedSeconds: 2400}}
	// The public result has not been completed; snapshot must project retained
	// runtime observation without changing its timestamp or authorizing recovery.
	v.Public.Maintenance = nil
	v.Runtime.MaintenanceUncertain = true
	saveRecoveryFixture(t, s, v)
	snap, err := s.snapshot()
	g02Check(t, err)
	if len(snap.Instances) != 1 || snap.Instances[0].Maintenance == nil || snap.Instances[0].Maintenance.Wait == nil {
		t.Fatal("missing in-flight observation")
	}
	got := snap.Instances[0].Maintenance.Wait
	if got.Status != "extended-unknown" || !got.ObservedAt.Equal(at) {
		t.Fatal("snapshot refreshed history", got)
	}
	after, err := loadInstance(s.db, "alpha")
	g02Check(t, err)
	if !after.Runtime.MaintenanceUncertain || after.Public.Maintenance != nil {
		t.Fatal("read mutated authority or persisted projection")
	}
}
