package managed

import (
	"context"
	"encoding/json"
	"errors"
	"git.thechristophgroup.org/thelifeandtimes/omabit/internal/protocol"
	"git.thechristophgroup.org/thelifeandtimes/omabit/internal/runtimequalify"
	"reflect"
	"strings"
	"testing"
	"time"
)

func offlineMaintenanceFixture(t *testing.T) (*OfflineStateLock, MaintenanceRecoveryRequest, storedInstance, map[string]string) {
	t.Helper()
	l, base, v, _ := offlineIdentityRepairFixture(t)
	db, err := l.openDB(true)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	now := time.Now().UTC().Add(-time.Second)
	start := now.Add(-time.Minute)
	v.Runtime.Comet.Uncertain = false
	v.Runtime.Comet.StartedAt = &start
	v.Runtime.Comet.FinishedAt = &now
	v.Runtime.Initialized = true
	v.Runtime.Storage.Identity.Inode = 20
	v.Runtime.MaintenanceUncertain = true
	v.Runtime.Maintenance = &runtimequalify.ManagedMaintenance{Kind: "pack", StartedAt: now}
	v.Runtime.Runtime.Containers = []runtimequalify.ContainerRecord{{ID: strings.Repeat("a", 64), Name: "owned-pack", Kind: "comet-pack", CreateDispatched: true, Removed: true, LastState: &runtimequalify.ContainerState{ObservedAt: now, ExitCode: 137, OOMKilled: true}}}
	v.Public.ObservedState = "unknown"
	tx, _ := db.Begin()
	if err = saveInstance(tx, v); err != nil {
		t.Fatal(err)
	}
	failed := protocol.Operation{ID: "op-failed-pack", RequestID: "pack-once", InstanceID: v.Public.ID, Kind: "pack", Actor: "owner", Status: "failed", CreatedAt: now, FinishedAt: &now, Message: "offline comet-pack did not exit cleanly"}
	if err = insertOperation(tx, failed, "original-request"); err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(v.Runtime)
	if _, err = tx.Exec("UPDATE operations SET runtime=? WHERE id=?", raw, failed.ID); err != nil {
		t.Fatal(err)
	}
	if err = tx.Commit(); err != nil {
		t.Fatal(err)
	}
	history := map[string]string{}
	rows, err := db.Query("SELECT id,body||fingerprint||COALESCE(runtime,'') FROM operations")
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var id, body string
		if err = rows.Scan(&id, &body); err != nil {
			t.Fatal(err)
		}
		history[id] = body
	}
	rows.Close()
	req := MaintenanceRecoveryRequest{RunnerID: base.RunnerID, InstanceID: v.Public.ID, Revision: 1, FailedOperationID: failed.ID}
	return l, req, v, history
}
func simulatedMaintenanceReview(_ context.Context, s runtimequalify.ManagedState) (runtimequalify.MaintenanceReview, error) {
	c, err := runtimequalify.MaintenanceRecoveryEligible(s)
	return runtimequalify.MaintenanceReview{Version: 1, Container: c, Pier: s.Storage.Identity, TreeDigest: strings.Repeat("b", 64), Lock: &runtimequalify.MaintenanceLock{Inode: 30, Contents: "1\n"}, Integrity: "unverified"}, err
}
func prepareMaintenanceRecovery(t *testing.T, l *OfflineStateLock, req MaintenanceRecoveryRequest) MaintenanceRecoveryRequest {
	t.Helper()
	r, err := l.reviewMaintenance(context.Background(), req, simulatedMaintenanceReview)
	if err != nil {
		t.Fatal(err)
	}
	req.ReviewDigest = r.Digest
	req.RequestID = "recover-once"
	req.AcceptUnverifiedPier = true
	return req
}
func TestOfflineMaintenanceRecoveryCommitRetryAuditConfigureStart(t *testing.T) {
	l, req, before, history := offlineMaintenanceFixture(t)
	ctx := context.Background()
	req = prepareMaintenanceRecovery(t, l, req)
	db, _ := l.openDB(true)
	_, err := db.Exec("CREATE TRIGGER fail_recovery BEFORE UPDATE ON instances BEGIN SELECT RAISE(ABORT, 'commit unavailable'); END")
	if err != nil {
		t.Fatal(err)
	}
	db.Close()
	driverCalls := 0
	resolve := func(_ context.Context, s runtimequalify.ManagedState, r runtimequalify.MaintenanceReview, retired string, commit func() error) error {
		driverCalls++
		if !s.MaintenanceUncertain || r.Lock == nil || !strings.HasPrefix(retired, ".vere.lock.recovered-") {
			t.Fatal("invalid intent")
		}
		return commit()
	}
	if _, err = l.recoverMaintenance(ctx, req, simulatedMaintenanceReview, resolve); err == nil {
		t.Fatal("commit failure not exercised")
	}
	db, _ = l.openDB(true)
	retained, err := loadInstance(db, req.InstanceID)
	if err != nil || !reflect.DeepEqual(retained, before) {
		t.Fatal("failed recovery altered original state", err)
	}
	var journal []byte
	if err = db.QueryRow("SELECT value FROM meta WHERE key=?", "offline-maintenance-recovery-v1/"+req.InstanceID).Scan(&journal); err != nil {
		t.Fatal("missing intent", err)
	}
	_, err = db.Exec("DROP TRIGGER fail_recovery")
	if err != nil {
		t.Fatal(err)
	}
	db.Close()
	noReview := func(context.Context, runtimequalify.ManagedState) (runtimequalify.MaintenanceReview, error) {
		t.Fatal("retry replaced original review")
		return runtimequalify.MaintenanceReview{}, nil
	}
	op, err := l.recoverMaintenance(ctx, req, noReview, resolve)
	if err != nil || op.Status != "succeeded" || op.ConfigRevision != 2 || driverCalls != 2 {
		t.Fatal(op, err)
	}
	again, err := l.recoverMaintenance(ctx, req, noReview, resolve)
	if err != nil || again.ID != op.ID || driverCalls != 2 {
		t.Fatal("replay repeated effects", err)
	}
	changed := req
	changed.FailedOperationID = "op-other"
	if _, err = l.recoverMaintenance(ctx, changed, noReview, resolve); err == nil {
		t.Fatal("conflicting replay accepted")
	}
	db, _ = l.openDB(false)
	var receipt []byte
	g02Check(t, db.QueryRow("SELECT value FROM meta WHERE key=?", "offline-maintenance-recovery-receipt-v1/"+op.ID).Scan(&receipt))
	if !strings.Contains(string(receipt), req.ReviewDigest) {
		t.Fatal("immutable review receipt missing")
	}
	after, err := loadInstance(db, req.InstanceID)
	if err != nil || after.Public.RecoveryRequired || after.Runtime.MaintenanceUncertain || after.Public.ObservedState != "stopped" || !reflect.DeepEqual(after.Runtime.Maintenance, before.Runtime.Maintenance) || !reflect.DeepEqual(after.Runtime.Runtime.Containers, before.Runtime.Runtime.Containers) || after.Runtime.Storage.Identity != before.Runtime.Storage.Identity {
		t.Fatal("recovery lost failed outcome or same-pier binding", err)
	}
	for id, want := range history {
		var got string
		if err = db.QueryRow("SELECT body||fingerprint||COALESCE(runtime,'') FROM operations WHERE id=?", id).Scan(&got); err != nil || got != want {
			t.Fatal("original receipt modified", id, err)
		}
	}
	db.Close()
	l.Close()
	s, err := testOpenStore(l.directory)
	if err != nil {
		t.Fatal(err)
	}
	defer s.close()
	config := after.Public.Config
	config.MemoryGiB = 32
	config.CPUCores = 4
	configured, err := s.configure("owner", req.InstanceID, protocol.ConfigureRequest{ExpectedRevision: 2, Config: config})
	if err != nil || configured.Config.MemoryGiB != 32 {
		t.Fatal("resources remain blocked", err)
	}
	startOp, _, err := s.accept("owner", req.InstanceID, protocol.OperationRequest{Kind: "start", ExpectedRevision: configured.ConfigRevision, RequestID: "resume"})
	if err != nil || startOp.Status != "queued" {
		t.Fatal("start remains blocked", err)
	}
}
func TestOfflineMaintenanceRecoveryRejectsStaleOrMismatchedReview(t *testing.T) {
	for _, mode := range []string{"runner", "revision", "operation", "digest", "consent", "active", "unremoved", "changed-checkpoint", "journal-write-failure", "changed-retry", "changed-journal"} {
		t.Run(mode, func(t *testing.T) {
			l, req, _, _ := offlineMaintenanceFixture(t)
			ctx := context.Background()
			req = prepareMaintenanceRecovery(t, l, req)
			db, _ := l.openDB(true)
			switch mode {
			case "runner":
				req.RunnerID = "other"
			case "revision":
				req.Revision++
			case "operation":
				req.FailedOperationID = "op-other"
			case "digest":
				req.ReviewDigest = strings.Repeat("0", 64)
			case "consent":
				req.AcceptUnverifiedPier = false
			case "active":
				_, _ = db.Exec("UPDATE instances SET body=json_set(body,'$.public.active_operation_id','op-busy')")
			case "unremoved":
				v, _ := loadInstance(db, req.InstanceID)
				v.Runtime.Runtime.Containers[0].Removed = false
				tx, _ := db.Begin()
				_ = saveInstance(tx, v)
				_ = tx.Commit()
			case "changed-checkpoint":
				_, _ = db.Exec("UPDATE operations SET runtime='{}' WHERE id=?", req.FailedOperationID)
			case "journal-write-failure":
				_, err := db.Exec("CREATE TRIGGER fail_journal BEFORE INSERT ON meta BEGIN SELECT RAISE(ABORT, 'journal unavailable'); END")
				if err != nil {
					t.Fatal(err)
				}
			case "changed-retry", "changed-journal":
				_, err := l.recoverMaintenance(ctx, req, simulatedMaintenanceReview, func(context.Context, runtimequalify.ManagedState, runtimequalify.MaintenanceReview, string, func() error) error {
					return errors.New("interrupted after intent")
				})
				if err == nil {
					t.Fatal("missing interruption")
				}
				if mode == "changed-retry" {
					req.RequestID = "different"
				} else {
					_, err = db.Exec("UPDATE meta SET value=json_set(value,'$.review.evidence.integrity','changed') WHERE key=?", "offline-maintenance-recovery-v1/"+req.InstanceID)
					g02Check(t, err)
				}
			}
			db.Close()
			_, err := l.recoverMaintenance(ctx, req, simulatedMaintenanceReview, func(context.Context, runtimequalify.ManagedState, runtimequalify.MaintenanceReview, string, func() error) error {
				t.Fatal("unsafe effects")
				return nil
			})
			if err == nil {
				t.Fatal("invalid recovery accepted")
			}
		})
	}
}

func TestMaintenanceAdmissionFailureDoesNotQuarantine(t *testing.T) {
	s := testStore(t)
	req := registration("alpha", "register", 18080)
	_, _, err := s.register("owner", req)
	g02Check(t, err)
	v, err := loadInstance(s.db, "alpha")
	g02Check(t, err)
	v.Runtime.Prepared, v.Runtime.Initialized = true, true
	v.Public.ObservedState = "stopped"
	saveRecoveryFixture(t, s, v)
	op, _, err := s.accept("owner", "alpha", protocol.OperationRequest{Kind: "pack", ExpectedRevision: 1, RequestID: "too-small"})
	g02Check(t, err)
	op, v, err = s.beginOperation(op.ID)
	g02Check(t, err)
	g02Check(t, s.finish(op, v.Runtime, runtimequalify.ManagedObservation{State: "stopped", Health: "unknown"}, runtimequalify.ErrMaintenanceAdmission, false))
	after, err := loadInstance(s.db, "alpha")
	g02Check(t, err)
	if after.Public.RecoveryRequired || after.Public.ObservedState != "stopped" {
		t.Fatal("admission quarantined clean pier")
	}
	config := after.Public.Config
	config.MemoryGiB = 16
	_, err = s.configure("owner", "alpha", protocol.ConfigureRequest{ExpectedRevision: 1, Config: config})
	g02Check(t, err)
	failed, err := loadOperation(s.db, op.ID)
	g02Check(t, err)
	if failed.Status != "failed" {
		t.Fatal("lost refusal receipt")
	}
}

func TestMaintenanceRecoverySupportsRoutineReceipt(t *testing.T) {
	l, req, _, _ := offlineMaintenanceFixture(t)
	db, _ := l.openDB(true)
	op, err := loadOperation(db, req.FailedOperationID)
	g02Check(t, err)
	op.Kind = "routine-pack"
	tx, _ := db.Begin()
	g02Check(t, saveOperation(tx, op))
	g02Check(t, tx.Commit())
	db.Close()
	req = prepareMaintenanceRecovery(t, l, req)
	_, err = l.recoverMaintenance(context.Background(), req, simulatedMaintenanceReview, func(_ context.Context, _ runtimequalify.ManagedState, _ runtimequalify.MaintenanceReview, _ string, commit func() error) error {
		return commit()
	})
	g02Check(t, err)
}

func TestSchema67MaintenanceQuarantineUpgradePreservesBytes(t *testing.T) {
	l, req, before, history := offlineMaintenanceFixture(t)
	db, _ := l.openDB(true)
	var original []byte
	g02Check(t, db.QueryRow("SELECT body FROM instances WHERE id=?", req.InstanceID).Scan(&original))
	_, err := db.Exec("PRAGMA user_version=67")
	g02Check(t, err)
	db.Close()
	l.Close()
	s, err := testOpenStore(l.directory)
	g02Check(t, err)
	defer s.close()
	var schema int
	g02Check(t, s.db.QueryRow("PRAGMA user_version").Scan(&schema))
	if schema != StateSchemaVersion {
		t.Fatal(schema)
	}
	var after []byte
	g02Check(t, s.db.QueryRow("SELECT body FROM instances WHERE id=?", req.InstanceID).Scan(&after))
	if string(after) != string(original) {
		t.Fatal("upgrade rewrote quarantined instance")
	}
	v, err := loadInstance(s.db, req.InstanceID)
	g02Check(t, err)
	if !v.Runtime.MaintenanceUncertain || !reflect.DeepEqual(v, before) {
		t.Fatal("upgrade changed maintenance fence")
	}
	for id, want := range history {
		var got string
		g02Check(t, s.db.QueryRow("SELECT body||fingerprint||COALESCE(runtime,'') FROM operations WHERE id=?", id).Scan(&got))
		if got != want {
			t.Fatal("upgrade changed operation", id)
		}
	}
}
