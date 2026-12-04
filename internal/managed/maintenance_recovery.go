package managed

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"time"

	"git.thechristophgroup.org/thelifeandtimes/omabit/internal/protocol"
	"git.thechristophgroup.org/thelifeandtimes/omabit/internal/runtimequalify"
)

type MaintenanceRecoveryRequest struct {
	RunnerID             string `json:"runner_id"`
	InstanceID           string `json:"instance_id"`
	Revision             uint64 `json:"revision"`
	FailedOperationID    string `json:"failed_operation_id"`
	ReviewDigest         string `json:"review_digest,omitempty"`
	RequestID            string `json:"request_id,omitempty"`
	AcceptUnverifiedPier bool   `json:"accept_unverified_pier"`
}
type MaintenanceRecoveryReview struct {
	RunnerID        string                           `json:"runner_id"`
	InstanceID      string                           `json:"instance_id"`
	Revision        uint64                           `json:"revision"`
	FailedOperation protocol.Operation               `json:"failed_operation"`
	Evidence        runtimequalify.MaintenanceReview `json:"evidence"`
	Digest          string                           `json:"digest"`
}

func maintenanceReviewDigest(r MaintenanceRecoveryReview) string {
	r.Digest = ""
	b, _ := json.Marshal(r)
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

type maintenanceRecoveryJournal struct {
	Version     int                        `json:"version"`
	Request     MaintenanceRecoveryRequest `json:"request"`
	Before      storedInstance             `json:"before"`
	Review      MaintenanceRecoveryReview  `json:"review"`
	RetiredLock string                     `json:"retired_lock"`
	Operation   protocol.Operation         `json:"operation"`
}
type maintenanceReviewDriver func(context.Context, runtimequalify.ManagedState) (runtimequalify.MaintenanceReview, error)
type maintenanceResolveDriver func(context.Context, runtimequalify.ManagedState, runtimequalify.MaintenanceReview, string, func() error) error

func (l *OfflineStateLock) ReviewMaintenance(ctx context.Context, req MaintenanceRecoveryRequest) (MaintenanceRecoveryReview, error) {
	return l.reviewMaintenance(ctx, req, runtimequalify.ReviewMaintenance)
}
func (l *OfflineStateLock) reviewMaintenance(ctx context.Context, req MaintenanceRecoveryRequest, driver maintenanceReviewDriver) (MaintenanceRecoveryReview, error) {
	db, err := l.openDB(false)
	if err != nil {
		return MaintenanceRecoveryReview{}, err
	}
	defer db.Close()
	v, op, err := l.admitMaintenanceRecovery(db, req)
	if err != nil {
		return MaintenanceRecoveryReview{}, err
	}
	evidence, err := driver(ctx, v.Runtime)
	if err != nil {
		return MaintenanceRecoveryReview{}, err
	}
	r := MaintenanceRecoveryReview{RunnerID: req.RunnerID, InstanceID: req.InstanceID, Revision: req.Revision, FailedOperation: op, Evidence: evidence}
	r.Digest = maintenanceReviewDigest(r)
	return r, l.Verify()
}

func (l *OfflineStateLock) admitMaintenanceRecovery(db querier, req MaintenanceRecoveryRequest) (storedInstance, protocol.Operation, error) {
	fail := func(err error) (storedInstance, protocol.Operation, error) {
		return storedInstance{}, protocol.Operation{}, err
	}
	if !protocol.ValidID(req.InstanceID) || !protocol.ValidID(req.FailedOperationID) || req.Revision == 0 || req.Revision == ^uint64(0) {
		return fail(errors.New("require instance, failed operation and current revision"))
	}
	identity, err := inspectOfflineIdentity(db)
	if err != nil {
		return fail(err)
	}
	if identity.Schema != StateSchemaVersion || identity.RunnerID != req.RunnerID || identity.Quiesced {
		return fail(errors.New("recovery runner/schema mismatch or management update in progress"))
	}
	v, err := loadInstance(db, req.InstanceID)
	if err != nil {
		return fail(err)
	}
	if v.Public.ConfigRevision != req.Revision || v.Public.DesiredState != "stopped" || v.Public.ActiveOperationID != "" || !v.Public.RecoveryRequired {
		return fail(errors.New("recovery requires the exact revision and idle stopped intent; run Stop first"))
	}
	container, err := runtimequalify.MaintenanceRecoveryEligible(v.Runtime)
	if err != nil {
		return fail(err)
	}
	op, err := loadOperation(db, req.FailedOperationID)
	if err != nil {
		return fail(err)
	}
	if op.InstanceID != req.InstanceID || (op.Kind != v.Runtime.Maintenance.Kind && op.Kind != "routine-"+v.Runtime.Maintenance.Kind) || (op.Status != "failed" && op.Status != "interrupted") {
		return fail(errors.New("original operation is not this instance's failed maintenance"))
	}
	var raw []byte
	var old runtimequalify.ManagedState
	if err = db.QueryRow("SELECT runtime FROM operations WHERE id=?", op.ID).Scan(&raw); err != nil {
		return fail(err)
	}
	if json.Unmarshal(raw, &old) != nil || old.ID != v.Runtime.ID || old.Maintenance == nil || !old.Maintenance.StartedAt.Equal(v.Runtime.Maintenance.StartedAt) {
		return fail(errors.New("original maintenance checkpoint does not match current quarantine"))
	}
	found := false
	for _, c := range old.Runtime.Containers {
		if c.ID == container.ID && c.Name == container.Name && c.Kind == container.Kind && c.CreateDispatched {
			found = true
		}
	}
	if !found {
		return fail(errors.New("original operation does not own the failed utility"))
	}
	all, err := instances(db)
	if err != nil {
		return fail(err)
	}
	for _, other := range all {
		if other.Public.ActiveOperationID != "" {
			return fail(errors.New("another operation is active; reconcile it before offline recovery"))
		}
	}
	return v, op, nil
}

func (l *OfflineStateLock) RecoverMaintenance(ctx context.Context, req MaintenanceRecoveryRequest) (protocol.Operation, error) {
	return l.recoverMaintenance(ctx, req, runtimequalify.ReviewMaintenance, runtimequalify.ResolveMaintenance)
}
func (l *OfflineStateLock) recoverMaintenance(ctx context.Context, req MaintenanceRecoveryRequest, review maintenanceReviewDriver, resolve maintenanceResolveDriver) (protocol.Operation, error) {
	if !protocol.ValidID(req.RequestID) || !req.AcceptUnverifiedPier || len(req.ReviewDigest) != 64 {
		return protocol.Operation{}, errors.New("require stable request ID, review digest and explicit acceptance of unverified pier/exclusive ownership")
	}
	db, err := l.openDB(true)
	if err != nil {
		return protocol.Operation{}, err
	}
	defer db.Close()
	const actor = "local-owner-maintenance-recovery"
	fingerprint, _ := json.Marshal(req)
	// Replay is still bound to the runner, including after revision advancement.
	identity, err := inspectOfflineIdentity(db)
	if err != nil {
		return protocol.Operation{}, err
	}
	if identity.RunnerID != req.RunnerID || identity.Schema != StateSchemaVersion || identity.Quiesced {
		return protocol.Operation{}, errors.New("recovery runner/schema mismatch or update in progress")
	}
	if op, found, err := replay(db, actor, req.RequestID, string(fingerprint)); found || err != nil {
		return op, err
	}
	v, _, err := l.admitMaintenanceRecovery(db, req)
	if err != nil {
		return protocol.Operation{}, err
	}
	key := "offline-maintenance-recovery-v1/" + req.InstanceID
	var data []byte
	var j maintenanceRecoveryJournal
	err = db.QueryRow("SELECT value FROM meta WHERE key=?", key).Scan(&data)
	if err == nil {
		if json.Unmarshal(data, &j) != nil || j.Version != 1 {
			return protocol.Operation{}, errors.New("invalid retained recovery journal")
		}
		if j.Operation.Status != "succeeded" {
			if j.Request != req || !reflect.DeepEqual(j.Before, v) || j.Operation.Status != "running" || j.Review.Digest != req.ReviewDigest || maintenanceReviewDigest(j.Review) != req.ReviewDigest || j.Review.RunnerID != req.RunnerID || j.Review.InstanceID != req.InstanceID || j.Review.Revision != req.Revision || j.Operation.Actor != actor || j.Operation.Kind != "recover-maintenance" || j.Operation.RequestID != req.RequestID || j.Operation.InstanceID != req.InstanceID || j.RetiredLock != ".vere.lock.recovered-"+strings.TrimPrefix(j.Operation.ID, "op-") {
				return protocol.Operation{}, errors.New("pending recovery binding changed; retry the identical request before restarting management")
			}
		} else {
			j = maintenanceRecoveryJournal{}
		}
	} else if !errors.Is(err, sql.ErrNoRows) {
		return protocol.Operation{}, err
	}
	if j.Version == 0 {
		r, err := l.reviewMaintenance(ctx, req, review)
		if err != nil {
			return protocol.Operation{}, err
		}
		if r.Digest != req.ReviewDigest {
			return protocol.Operation{}, errors.New("review changed; run review again before authorizing recovery")
		}
		id, err := randomID()
		if err != nil {
			return protocol.Operation{}, err
		}
		j = maintenanceRecoveryJournal{Version: 1, Request: req, Before: v, Review: r, RetiredLock: ".vere.lock.recovered-" + id, Operation: protocol.Operation{ID: "op-" + id, RequestID: req.RequestID, InstanceID: req.InstanceID, Kind: "recover-maintenance", Actor: actor, Status: "running", ConfigRevision: req.Revision, CreatedAt: time.Now().UTC()}}
		if err = l.Verify(); err != nil {
			return protocol.Operation{}, err
		}
		data, _ = json.Marshal(j)
		if _, err = db.Exec("INSERT INTO meta(key,value) VALUES(?,?) ON CONFLICT(key) DO UPDATE SET value=excluded.value", key, data); err != nil {
			return protocol.Operation{}, err
		}
	}
	// The driver retains its kernel lock through this atomic commit. It cannot
	// change runtime data; this closure clears only the reviewed maintenance fence.
	commit := func() error {
		if err := l.Verify(); err != nil {
			return err
		}
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		defer tx.Rollback()
		current, _, err := l.admitMaintenanceRecovery(tx, req)
		if err != nil {
			return err
		}
		if !reflect.DeepEqual(current, j.Before) {
			return errors.New("instance changed before recovery commit")
		}
		current.Runtime.MaintenanceUncertain = false
		current.Runtime.Runtime.Stage = "stopped"
		current.RuntimeRevision++
		current.Public.ConfigRevision++
		current.RuntimeConfigRevision = current.Public.ConfigRevision
		now := time.Now().UTC()
		applyObservation(&current, runtimequalify.ManagedObservation{State: "stopped", Health: "unknown"}, now)
		op := j.Operation
		op.Status, op.ConfigRevision, op.FinishedAt = "succeeded", current.Public.ConfigRevision, &now
		op.Message = "Owner accepted unverified pier after " + req.FailedOperationID + "; review " + req.ReviewDigest + "; original maintenance remains failed. Same pier retained; configure resources then Start explicitly."
		if j.Review.Evidence.Lock != nil {
			op.Message += " Stale lock retained as " + j.RetiredLock + "."
		}
		if err = saveInstance(tx, current); err != nil {
			return err
		}
		if err = insertOperation(tx, op, string(fingerprint)); err != nil {
			return err
		}
		completed := j
		completed.Operation = op
		data, _ := json.Marshal(completed)
		if _, err = tx.Exec("INSERT INTO meta(key,value) VALUES(?,?)", "offline-maintenance-recovery-receipt-v1/"+op.ID, data); err != nil {
			return err
		}
		if _, err = tx.Exec("UPDATE meta SET value=? WHERE key=?", data, key); err != nil {
			return err
		}
		if err = tx.Commit(); err != nil {
			return err
		}
		j.Operation = op
		return nil
	}
	if err = resolve(ctx, v.Runtime, j.Review.Evidence, j.RetiredLock, commit); err != nil {
		return protocol.Operation{}, err
	}
	if j.Operation.Status != "succeeded" {
		return protocol.Operation{}, errors.New("recovery did not commit")
	}
	return j.Operation, nil
}
