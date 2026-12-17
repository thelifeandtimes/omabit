package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"path/filepath"

	"git.thechristophgroup.org/thelifeandtimes/omabit/internal/managed"
	"git.thechristophgroup.org/thelifeandtimes/omabit/internal/ownerhost"
)

func runMaintenanceRecovery(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	f := flag.NewFlagSet("recover-maintenance", flag.ContinueOnError)
	f.SetOutput(stderr)
	var req managed.MaintenanceRecoveryRequest
	f.StringVar(&req.RunnerID, "expected-runner-id", "", "exact enrolled runner identity")
	f.StringVar(&req.InstanceID, "instance", "", "existing stable instance ID")
	f.Uint64Var(&req.Revision, "revision", 0, "current configuration revision")
	f.StringVar(&req.FailedOperationID, "failed-operation", "", "original failed pack/meld operation ID")
	f.StringVar(&req.ReviewDigest, "review-digest", "", "digest from the read-only review")
	f.StringVar(&req.RequestID, "request-id", "", "stable recovery request ID; reuse unchanged on interruption")
	f.BoolVar(&req.AcceptUnverifiedPier, "accept-unverified-pier", false, "accept possible data effects and confirm exclusive pier use outside this engine")
	review := f.Bool("review", false, "read-only review; does not clear quarantine or retire locks")
	f.Usage = func() {
		fmt.Fprintln(stdout, `Usage: urbit-runner recover-maintenance --review [bindings]
       urbit-runner recover-maintenance [bindings] --review-digest HASH --request-id ID --accept-unverified-pier
Run Stop first. Run this locally as the installed pier owner with ONLY management
stopped and the dedicated Docker engine running. Review is read-only. Apply retains
the failed operation and stale lock, releases only pack/meld quarantine, and leaves
the pier stopped. It does not certify integrity or retry maintenance.
Retry the identical apply command after interruption BEFORE restarting management.
After success, restart management, refresh revision, configure RAM, then Start.
See docs/maintenance-recovery.md for prerequisites and unsupported cases.`)
		f.PrintDefaults()
	}
	if err := f.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if f.NArg() != 0 || req.RunnerID == "" || req.InstanceID == "" || req.Revision == 0 || req.FailedOperationID == "" || (*review && (req.AcceptUnverifiedPier || req.ReviewDigest != "" || req.RequestID != "")) || (!*review && (!req.AcceptUnverifiedPier || req.ReviewDigest == "" || req.RequestID == "")) {
		fmt.Fprintln(stderr, "require explicit bindings and either --review or digest/request/acceptance; see --help")
		return 2
	}
	owner, err := ownerhost.Current()
	if err == nil && owner == nil {
		err = errors.New("installed pier owner profile required")
	}
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	lock, err := managed.LockOfflineState(filepath.Join(owner.Home, ".local/share/urbit-runner/managed"), owner.UID)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	defer lock.Close()
	var result any
	if *review {
		result, err = lock.ReviewMaintenance(ctx, req)
	} else {
		result, err = lock.RecoverMaintenance(ctx, req)
	}
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	if err = json.NewEncoder(stdout).Encode(result); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	return 0
}
