package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"git.thechristophgroup.org/thelifeandtimes/omabit/internal/hostinstall"
)

func TestEngineNetworkCommandRequiresExplicitLocalChoice(t *testing.T) {
	for _, tc := range []struct {
		args      []string
		uid, code int
	}{
		{nil, 0, 2}, {[]string{"--port-driver", "slirp4netns", "--acknowledge-host-changes"}, 0, 2},
		{[]string{"--port-driver", "pasta", "--acknowledge-host-changes"}, 0, 2},
		{[]string{"--port-driver", "builtin", "--acknowledge-host-changes", "extra"}, 0, 2},
		{[]string{"--port-driver", "builtin", "--acknowledge-host-changes"}, 1000, 1},
		{[]string{"--help"}, 1000, 0},
	} {
		var out, errOut bytes.Buffer
		code := runConfigureEngineNetworkWith(context.Background(), tc.args, &out, &errOut, func() int { return tc.uid }, func(context.Context, hostinstall.EngineNetworkOptions) (hostinstall.EngineNetworkResult, error) {
			t.Fatal("unacknowledged mutation")
			return hostinstall.EngineNetworkResult{}, nil
		})
		if code != tc.code {
			t.Fatal(tc, code, out.String(), errOut.String())
		}
	}
}

func TestEngineNetworkCommandBindsChoiceAndRetainsPartialResult(t *testing.T) {
	for _, driver := range []string{"builtin", "slirp4netns"} {
		for _, fetch := range []bool{false, true} {
			var out, errOut bytes.Buffer
			args := []string{"--port-driver", driver, "--acknowledge-host-changes"}
			if driver == "slirp4netns" {
				args = append(args, "--acknowledge-project-port-limit")
			}
			if fetch {
				args = append(args, "--fetch-missing")
			}
			want := hostinstall.EngineNetworkResult{GuardRepairResult: hostinstall.GuardRepairResult{Updated: true, Partial: true}}
			code := runConfigureEngineNetworkWith(context.Background(), args, &out, &errOut, func() int { return 0 }, func(ctx context.Context, o hostinstall.EngineNetworkOptions) (hostinstall.EngineNetworkResult, error) {
				if o.PortDriver != driver || o.Verification.FetchMissing != fetch || o.AcknowledgeProjectPortLimit != (driver == "slirp4netns") {
					t.Fatal(o)
				}
				d := 2 * time.Minute
				if fetch {
					d = 10 * time.Minute
				}
				assertLocalHostDeadline(t, ctx, d)
				return want, errors.New("private host detail")
			})
			var got hostinstall.EngineNetworkResult
			if code != 1 || json.Unmarshal(out.Bytes(), &got) != nil || got != want || strings.Contains(errOut.String(), "private host detail") {
				t.Fatal(code, out.String(), errOut.String())
			}
		}
	}
}
