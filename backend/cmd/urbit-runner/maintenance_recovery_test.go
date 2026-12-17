package main

import (
	"bytes"
	"context"
	"strings"
	"testing"
)

func TestMaintenanceRecoveryCLIBindings(t *testing.T) {
	for _, args := range [][]string{{"--help"}, {}, {"--review", "--accept-unverified-pier"}, {"--instance", "alpha", "--revision", "1"}, {"--expected-runner-id", "runner", "--instance", "alpha", "--revision", "1", "--failed-operation", "op-failed", "--review-digest", "digest", "--request-id", "once"}} {
		var out, errs bytes.Buffer
		code := runMaintenanceRecovery(context.Background(), args, &out, &errs)
		if len(args) > 0 && args[0] == "--help" {
			if code != 0 || !strings.Contains(out.String(), "does not certify integrity") {
				t.Fatal(code, out.String(), errs.String())
			}
		} else if code != 2 {
			t.Fatal("missing bindings reached owner state", args, code, errs.String())
		}
	}
}
