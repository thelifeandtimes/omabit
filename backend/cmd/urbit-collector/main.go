package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"

	"git.thechristophgroup.org/thelifeandtimes/omabit/internal/apppolicy"
	"git.thechristophgroup.org/thelifeandtimes/omabit/internal/client"
	"git.thechristophgroup.org/thelifeandtimes/omabit/internal/collection"
	"git.thechristophgroup.org/thelifeandtimes/omabit/internal/epochs"
	"git.thechristophgroup.org/thelifeandtimes/omabit/internal/pierstore"
	"git.thechristophgroup.org/thelifeandtimes/omabit/internal/protocol"
)

const scope = `Omabit fleet management client; inspect hello.mode/features for server capabilities.
The collector selects runners; the runner owns runtime operations and persistent state.
Select --socket with an absolute path or --runner with an enrolled name before the subcommand.
Runner requests check Hello compatibility; listing and forgetting enrollment are local.
Revisions and request IDs are never inferred; mutations are never automatically retried.
Results are indented JSON; watch commands emit compact newline-delimited JSON (NDJSON).
`

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	code := run(ctx, os.Args[1:], os.Stdout, os.Stderr)
	stop()
	os.Exit(code)
}

func run(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	format := "json"
	fail := func(err error, code int) int {
		problem := protocol.APIError{Code: "client_error", Message: err.Error()}
		var remote *client.RemoteError
		if errors.As(err, &remote) {
			problem = remote.Problem
		} else if errors.Is(err, client.ErrIdentityMismatch) {
			problem = protocol.APIError{Code: "runner_identity_mismatch", Message: client.ErrIdentityMismatch.Error()}
		}
		encoder := newOutput(stderr, format, false)
		_ = encoder.Encode(guidedErrorResponse{Error: problem, Guidance: guidanceFor(err, problem)})
		return code
	}

	globals := flag.NewFlagSet("urbit-collector", flag.ContinueOnError)
	globals.SetOutput(io.Discard)
	globals.Usage = func() {}
	socket := globals.String("socket", "", "absolute path to the runner Unix socket")
	runnerName := globals.String("runner", "", "enrolled runner name (exclusive with --socket)")
	expectedRunner := globals.String("expected-runner-id", "", "optional identity from the selected UI snapshot; requires --runner")
	configDir := globals.String("config-dir", "", "private collector enrollment directory (default: XDG config/urbit-collector)")
	globals.StringVar(&format, "format", "json", "output format: json or text (before subcommand)")
	if err := globals.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			fmt.Fprint(stdout, `Usage: urbit-collector [--config-dir /private/directory] [--socket /absolute/path/runner.sock | --runner NAME] COMMAND

Start with help for offline task topics, or help TOPIC for a focused guide.

Commands:
  help [TOPIC]  Offline guidance in JSON (default) or --format text.
  project-diagnose PROJECT --member INSTANCE --operation STOP [--probe]
              Diagnose an exact interruption; --probe prepares a read-only review.
  project-reconcile-stop PROJECT --review FILE --request-id ID --confirm-action
              Verify stopped state and resolve its exact fence; never starts a ship.
  projects    Read selected runner project reservations; does not probe runtime.
  project-create  Create and boot a complete fresh fake network; use --help.
  project-add PROJECT  Add one fresh fake to an existing project; use --help.
  project-operate PROJECT ACTION --revision N --review-digest HASH --request-id ID --confirm-action
              Explicit initial project actions on a pinned operator runner; see --help.
  project-register --plan FILE --review-digest HASH --request-id ID --confirm-reservation
              Reserve reviewed fresh-fake membership only; requires pinned runner.
  project-recover  Explicit coordinated recovery, observation or continuation.
  project-recovery-source  Read saved recovery history and member receipt references.
  project-recovery-checkpoint  Read a saved recovery checkpoint; no effects.
  project-status  Read a selected project's saved operation history; no runtime probe.
  private-chain-inputs  Verify a reviewed local input bundle; executes/starts nothing.
  private-chain-register  Reserve a reviewed private-chain plan only; see --help.
  private-chain-projects  Read saved private-chain reservations; no runtime probe.
  private-chain-plan --label LABEL --foundation FILE --member INSTANCE:~SHIP:HTTP_PORT ... --shared-administration
  project-plan --label LABEL --member INSTANCE:~GALAXY:HTTP_PORT ... --shared-administration
              Review an offline fresh-fake project plan; reserves/starts nothing.
  enroll NAME --socket /absolute/path/runner.sock
  enroll NAME --ssh HOST_ALIAS [--ssh-config /absolute/config]
              Verify and save a named runner connection with its identity.
  runners     List saved connections without contacting runners.
  suggest-port
              Check an available HTTP port on the selected, identity-pinned runner host.
  import-sources
              List completed, runner-owned qualified fake-pier sources.
  import-fake INSTANCE --source-run RUN_ID --expected-digest HASH --http-port PORT
              --request-id ID --confirm-stopped [--label TEXT]
              Durably copy/register a qualified stopped fake; does not start it.
  runner-edit NAME --runner-id ID --revision N --name NEW_NAME
              (--socket /absolute/path | --ssh HOST_ALIAS [--ssh-config /absolute/config])
              Verify the same runner at a new endpoint and atomically update enrollment.
  runner-accept-mode NAME --runner-id ID --revision N --mode development-managed
              Explicitly accept mixed development mode at the same pinned endpoint.
  forget NAME --runner-id ID
              Remove only local enrollment, requiring its expected runner ID.
  inventory [--watch] [--interval 1s] [--control-stdin]
              Observe all enrolled runners; watch emits independent NDJSON updates.
  hello       Verify compatibility and show runner capabilities.
  host-check [--format json|text]
              Read cached native-package and live private-engine compatibility evidence.
              Requires operator or observer access; no local Docker is needed.
  login-code INSTANCE --revision N --container-id FULL_ID --reveal
              Operator-only secret response; requires pinned --runner/--expected-runner-id.
  snapshot    Show the current runner snapshot.
  app-policy  Read app commit/publication permissions and target identities.
  logs INSTANCE --revision N [--watch --interval 3s]
              Read a bounded operator-only runtime log tail from the pinned runner.
              Watch reuses one connection; JSON updates include tails or retry/stop errors.
  piers       Discover enrolled, moved and unenrolled piers (archive is excluded).
  storage-root-add NAME --path /absolute/host/directory --request-id ID
              Add an identity-pinned, runner-owned storage location.
  preview-pier --source /absolute/host/pier [--storage-root default]
  preview-import-restore INSTANCE --revision N
  restore-import INSTANCE --revision N --restore-digest HASH --request-id ID --confirm-restore
              Review a stopped source; --storage-root derives identity, destination and port.
  import-pier INSTANCE --source /absolute/host/pier --path DESTINATION
              --ship ~SHIP --fingerprint HASH --http-port PORT --request-id ID --confirm-stopped [--identify]
              Move a reviewed source into storage; --identify rechecks its detected identity/network.
  delete-pier INSTANCE --revision N --request-id ID --confirm-delete
              Permanently delete a stopped pier and its registration; retain audit history.
  create-ship --ship ~SHIP --key-file FILE --request-id ID --confirm-network
               [--http-port PORT --ames-port PORT --bootstrap bare|recommended --pill URL_OR_FILE]
              Derive instance/path, allocate omitted ports, and stage boot material.
              Blank pill uses the runtime canonical default; explicit Start boots it.
  enroll-pier INSTANCE --path RELATIVE --ship ~SHIP --fingerprint HASH
              --http-port PORT --request-id ID --confirm-stopped
              Enroll a discovered stopped pier without bootstrapping or starting it.
              Use --relink --revision N instead of --http-port after moving a registered pier.
  move-pier INSTANCE --path RELATIVE --revision N --request-id ID
               Move a stopped pier into the storage convention without replacing a destination.
  move-host INSTANCE --to-runner NAME --to-runner-id ID --to-instance ID
               --revision N --request-id ID [--http-port PORT --ames-port PORT]
               Transfer a cleanly stopped pier; permanently fence its source.
               Destination stays stopped. Continue interruptions with a new request ID.
  routine INSTANCE
              Read the selected instance's explicit UTC maintenance policy.
  routine-set INSTANCE --revision N --instance-revision N --enabled=true|false
              --action pack|meld --days 0,1,... --hour-utc N --minute-utc N
              --window-minutes N --stop-running=true|false --resume=true|false
              Save a revision-bound routine; no retroactive or immediate execution.
  create-fake INSTANCE --http-port PORT --request-id ID [--label TEXT]
               [--bootstrap bare|recommended --pill URL_OR_FILE]
               Register a fresh fake instance (does not start it).
  create-comet INSTANCE --http-port PORT --request-id ID --confirm-network [--label TEXT]
               [--bootstrap bare|recommended --pill URL_OR_FILE]
              Register a new comet; first explicit Start generates its identity.
  configure INSTANCE --revision N --http-port PORT --ames-port PORT --loom EXPONENT
              [--memory-gib 1..64] [--cpus 1..16] (stopped ship only; omitted=preserve)
              Replace HTTP/Ames/loom configuration; loom must be 30..34 (1–16 GiB).
              Native control is CLI-only; omit --native-control to preserve it.
  publish-ames INSTANCE --revision N --ames-port PORT --request-id ID --confirm-network
              Enable next-Start UDP publication for a stopped legacy live enrollment.
              Requires a pinned --runner/--expected-runner-id; leaves the ship stopped.
  operate INSTANCE start|stop|pack|meld|roll|inspect-epochs|recover-import --revision N --request-id ID
              Submit one operation; both flags are required.
  epoch-preview INSTANCE --revision N --expected-digest HASH --cutoff 0iEVENT
              Preview an oldest prefix from a recent stopped-pier inspection.
  epoch-prune INSTANCE --revision N --expected-digest HASH --cutoff 0iEVENT
              --request-id ID --confirm-history-loss
              Explicitly remove the selected oldest prefix, retaining newest two.
  watch [--interval 1s]
               Poll snapshots until canceled; minimum interval: 100ms.
  app-plugins
  app-ship-review --instance ID
  app-ship-approvals
  app-ship-approve --request-file FILE [--allow-owner-session]
  app-connections
  app-connection REQUEST_ID
               Inspect installed connection helpers and durable attempts (no ship IO).
  app-connect SHIP_NAME [selection flags] --approve-owner-session
  app-managed-connect [fleet and plugin selection flags] --approve-owner-session
               Approve an independent owner session for an exact installed helper.
  app-fleet-connect --request-file FILE --request-id ID
               Choose a verified URL under an existing standing ship/helper grant.
  app-fleet-reconnect --request-file FILE --request-id ID --previous-request-id ID --expected-revision N
  app-fleet-maintain REQUEST_ID --expected-revision N [--lan-profile ID]
  app-fleet-health REQUEST_ID --expected-revision N [--lan-profile ID]
               Check a fleet session without changing it or replaying application work.
  app-archive REQUEST_ID --expected-revision N
               Archive a fully closed attempt while retaining its replay receipt.
  app-disconnect REQUEST_ID --expected-revision N
  app-recover REQUEST_ID --expected-revision N
  app-reconcile REQUEST_ID --expected-revision N
               Revoke or recover only the selected application attempt; see --help.
  ship-enroll NAME --url ORIGIN --ship ~SHIP [--credentials secret-service|file]
  ships
  ship-login NAME --code-stdin
  ship-status NAME
  ship-scry NAME --app APP --path /PATH
  ship-watch NAME --app APP --path /PATH [--events N] [--duration 30s]
  ship-logout NAME
  ship-forget NAME --url EXPECTED_ORIGIN
               Manage independent, origin-bound Eyre application sessions.

Use --format text for readable tables, including watch output.
For host-check, --format json|text is accepted before or after the subcommand.
Package verification and guard repair are local root runner commands:
  urbit-runner verify-host-packages --acknowledge-local-verification [--fetch-missing]
  urbit-runner repair-engine-guard --acknowledge-host-changes [--fetch-missing]
These local helpers default to offline verification. --fetch-missing permits native
package download-only commands, never package installation, updates or key imports.
Use COMMAND --help for command flags and constraints.

`+scope)
			return 0
		}
		return fail(err, 2)
	}
	args = globals.Args()
	if format != "json" && format != "text" {
		return fail(errors.New("--format must be json or text"), 2)
	}
	if len(args) == 0 {
		return fail(errors.New("a subcommand is required; use help for task topics or --help for all commands"), 2)
	}
	command := args[0]
	args = args[1:]
	if command == "help" {
		return runTaskHelp(args, format, stdout, fail)
	}
	if command == "project-recover" {
		return runProjectRecover(ctx, args, *configDir, *socket, *runnerName, *expectedRunner, format, stdout, fail)
	}
	if command == "project-recovery-source" {
		return runProjectRecoverySource(ctx, args, *configDir, *socket, *runnerName, *expectedRunner, format, stdout, fail)
	}
	if command == "project-recovery-checkpoint" {
		return runProjectRecoveryCheckpoint(ctx, args, *configDir, *socket, *runnerName, *expectedRunner, format, stdout, fail)
	}
	if command == "project-add" {
		return runProjectAdd(ctx, args, *configDir, *socket, *runnerName, *expectedRunner, format, stdout, fail)
	}
	if command == "project-create" {
		return runProjectCreate(ctx, args, *configDir, *socket, *runnerName, *expectedRunner, format, stdout, fail)
	}
	if command == "project-operate" {
		return runProjectOperate(ctx, args, *configDir, *socket, *runnerName, *expectedRunner, format, stdout, fail)
	}
	if command == "project-diagnose" || command == "project-reconcile-stop" {
		return runProjectStopRecovery(ctx, command, args, *configDir, *socket, *runnerName, *expectedRunner, format, stdout, fail)
	}
	if command == "project-register" {
		return runProjectRegister(ctx, args, *configDir, *socket, *runnerName, *expectedRunner, format, stdout, fail)
	}
	if command == "private-chain-register" {
		return runPrivateChainRegister(ctx, args, *configDir, *socket, *runnerName, *expectedRunner, format, stdout, fail)
	}
	if command == "private-chain-projects" {
		return runPrivateChainProjects(ctx, args, *configDir, *socket, *runnerName, *expectedRunner, format, stdout, fail)
	}
	if command == "private-chain-inputs" {
		return runPrivateChainInputs(ctx, args, *socket != "" || *runnerName != "" || *expectedRunner != "", format, stdout, fail)
	}
	if command == "private-chain-plan" {
		return runPrivateChainPlan(args, *socket != "" || *runnerName != "" || *expectedRunner != "", format, stdout, fail)
	}
	if command == "project-plan" {
		return runProjectPlan(args, *socket != "" || *runnerName != "" || *expectedRunner != "", format, stdout, fail)
	}
	if slices.Contains([]string{"storage-root-add", "preview-pier", "import-pier", "delete-pier", "preview-import-restore", "restore-import"}, command) {
		return runStorage(ctx, command, args, *configDir, *socket, *runnerName, *expectedRunner, format, stdout, stderr, fail)
	}
	if *expectedRunner != "" && (*runnerName == "" || !validID(*expectedRunner)) {
		return fail(errors.New("--expected-runner-id requires --runner and a valid runner ID"), 2)
	}
	if command == "login-code" {
		return runLoginCode(ctx, args, *configDir, *socket, *runnerName, *expectedRunner, format, stdout, fail)
	}
	if command == "host-check" {
		return runHostCheck(ctx, args, *configDir, *socket, *runnerName, *expectedRunner, format, stdout, stderr)
	}
	if command == "logs" {
		return runLogs(ctx, args, *configDir, *socket, *runnerName, *expectedRunner, format, stdout, fail)
	}
	if command == "publish-ames" {
		return runPublishAmes(ctx, args, *configDir, *socket, *runnerName, *expectedRunner, format, stdout, fail)
	}
	if command == "move-host" {
		return runHandoff(ctx, args, *configDir, *socket, *runnerName, *expectedRunner, format, stdout, fail)
	}
	if command == "piers" || command == "enroll-pier" || command == "move-pier" {
		return runPiers(ctx, command, args, *configDir, *socket, *runnerName, *expectedRunner, format, stdout, fail)
	}
	if command == "create-ship" {
		return runKeyBoot(ctx, args, *configDir, *socket, *runnerName, *expectedRunner, format, stdout, stderr, fail)
	}
	if command == "routine" || command == "routine-set" {
		return runRoutine(ctx, command, args, *configDir, *socket, *runnerName, *expectedRunner, format, stdout, fail)
	}
	if command == "import-sources" || command == "import-fake" {
		return runImports(ctx, command, args, *configDir, *socket, *runnerName, *expectedRunner, format, stdout, fail)
	}
	if command == "app-fleet-connect" || command == "app-fleet-reconnect" {
		return runFleetApplication(ctx, command, args, *configDir, *socket, *runnerName, *expectedRunner, format, stdout, fail)
	}
	if command == "app-managed-connect" {
		return runManagedApplication(ctx, args, *configDir, *socket, *runnerName, *expectedRunner, format, stdout, fail)
	}
	if slices.Contains([]string{"app-ship-review", "app-ship-approvals", "app-ship-approve"}, command) {
		return runApplicationShipApproval(ctx, command, args, *configDir, *socket, *runnerName, *expectedRunner, format, stdout, fail)
	}
	if slices.Contains([]string{"app-plugins", "app-connections", "app-connection", "app-archive", "app-connect", "app-fleet-health", "app-fleet-maintain", "app-disconnect", "app-recover", "app-reconcile"}, command) {
		return runApplications(ctx, command, args, *configDir, *socket, *runnerName, format, stdout, fail)
	}
	if slices.Contains([]string{"ship-enroll", "ships", "ship-login", "ship-status", "ship-scry", "ship-watch", "ship-logout", "ship-forget"}, command) {
		return runShips(ctx, command, args, *configDir, *socket, *runnerName, format, os.Stdin, stdout, fail)
	}
	if command == "enroll" || command == "runner-edit" || command == "runner-accept-mode" || command == "runners" || command == "forget" || command == "inventory" {
		return runCollection(ctx, command, args, *configDir, *socket, *runnerName, format, stdout, fail)
	}
	flags := flag.NewFlagSet(command, flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	flags.Usage = func() {}
	var policyInstance, policyDesk string
	var revision uint64
	var httpPort, amesPort, loom uint
	var memoryGiB, cpuCores uint
	var memorySet, cpuSet bool
	var requestID string
	var label string
	var fakeShip, pierName string
	var bootstrap, pillSource string
	var runtimeProfile string
	var confirmRuntimeChange bool
	var pillSHA string
	var pillSize int64
	var pierPath string
	var fakeOptions bool
	var nativeControl, nativeControlSet, runtimeSettings bool
	var cutoff, digest string
	var confirmHistoryLoss bool
	var confirmNetwork bool
	var interval time.Duration
	usage := command
	switch command {
	case "hello", "snapshot", "suggest-port":
	case "app-policy":
		usage += " [--instance ID [--desk NAME]]\n\nRead saved app permissions and their source scopes. No permission edits or desk mutations. Requires app-development-policy-v2."
		flags.StringVar(&policyInstance, "instance", "", "optional managed instance or project member ID")
		flags.StringVar(&policyDesk, "desk", "", "optional Clay desk name without percent sign")
	case "project-status":
		usage += " PROJECT\n\nRead recent saved operations only; no runtime probe or changes. Requires project-saved-status-v1. A recorded running operation does not prove the ship is running. Interrupted actions need explicit recovery, never blind retry."
	case "projects":
		usage += "\n\nRead saved project identities and port reservations only; no live runtime probe or resource changes. Requires project-reservations-v1."
	case "create-fake", "create-comet":
		flags.StringVar(&runtimeProfile, "runtime-profile", "", "immutable reviewed runtime; omission retains official Vere 4.6")
		flags.UintVar(&memoryGiB, "memory-gib", 0, "container RAM ceiling in GiB (1..64); omitted=4")
		flags.UintVar(&cpuCores, "cpus", 0, "container CPU quota in whole cores (1..16); omitted=2")
		flags.UintVar(&loom, "loom", protocol.DefaultLoom, "loom byte exponent 30..34: 30=1 GiB, 31=2 GiB, 34=16 GiB address space; not resident memory or the separate container RAM limit (4 GiB by default). Installed local runtimes may declare a larger maximum, up to40")
		flags.BoolVar(&nativeControl, "native-control", false, "enable local-owner native control (default off)\n\n"+protocol.NativeControlWarning)
		usage += " INSTANCE --http-port PORT --request-id ID [--label TEXT]"
		flags.UintVar(&httpPort, "http-port", 0, "required loopback host HTTP port, 1024..65535")
		flags.StringVar(&requestID, "request-id", "", "required caller-chosen idempotency key")
		flags.StringVar(&label, "label", "", "optional display label")
		flags.StringVar(&pierPath, "pier-path", "", "permanent pier path, e.g. fakeships/project/zod/pier or livenet/comets/testing-comet-1/pier")
		flags.StringVar(&bootstrap, "bootstrap", "", "bare or recommended; recommended requires --pill")
		flags.StringVar(&pillSource, "pill", "", "Recommended Apps release URL (known S3 default is a frozen release alias), or explicit custom HTTPS URL/local file")
		flags.StringVar(&pillSHA, "pill-sha256", "", "trusted expected SHA-256 for a custom pill; requires --pill-size (built-in release is always pinned)")
		flags.Int64Var(&pillSize, "pill-size", 0, "trusted expected byte count for a custom pill; requires --pill-sha256")
		usage += " [--bootstrap bare|recommended --pill URL_OR_FILE]"
		if command == "create-fake" {

			flags.StringVar(&fakeShip, "ship", "~zod", "fake Urbit identity, e.g. ~bus (no real keys or Ames)")
			flags.StringVar(&pierName, "pier-name", "", "directory basename within instance storage; defaults to the instance name when options are supplied")
			usage += " [--ship ~SHIP --pier-name DIRECTORY] [--loom N] [--native-control]"
		}
		if command == "create-comet" {
			flags.BoolVar(&confirmNetwork, "confirm-network", false, "acknowledge internally generated comet identity and outbound networking on explicit Start")
			usage += " --confirm-network [--loom N] [--native-control]"
		}
	case "configure":
		usage += " INSTANCE --revision N --http-port PORT --ames-port PORT --loom EXPONENT [--memory-gib 1..64] [--cpus 1..16]"
		flags.StringVar(&runtimeProfile, "runtime-profile", "", "immutable runtime ID; omitted=preserve")
		flags.BoolVar(&confirmRuntimeChange, "confirm-runtime-change", false, "explicit stopped-ship runtime transition; preserve a pier backup before starting an untested build")
		flags.UintVar(&memoryGiB, "memory-gib", 0, "container RAM ceiling in GiB (1..64); stopped ship only; omitted=preserve, default=4")
		flags.UintVar(&cpuCores, "cpus", 0, "container CPU quota in whole cores (1..16); stopped ship only; omitted=preserve, default=2")
		flags.Uint64Var(&revision, "revision", 0, "required positive expected configuration revision")
		flags.UintVar(&httpPort, "http-port", 0, "required HTTP port, 1..65535")
		flags.UintVar(&amesPort, "ames-port", 0, "required Ames port, 1..65535")
		flags.UintVar(&loom, "loom", 0, "required loom byte exponent 30..34: 30=1 GiB, 31=2 GiB, 34=16 GiB address space; not resident memory or the separate container RAM limit (4 GiB by default). Installed local runtimes may declare a larger maximum, up to40")
		flags.BoolVar(&nativeControl, "native-control", false, "omitted=preserve existing setting; use =true/=false explicitly\n\n"+protocol.NativeControlWarning)
	case "operate":
		usage += " INSTANCE start|stop|pack|meld|roll|inspect-epochs|recover-import --revision N --request-id ID"
		flags.Uint64Var(&revision, "revision", 0, "required positive expected configuration revision")
		flags.StringVar(&requestID, "request-id", "", "required caller-chosen ID: [A-Za-z0-9_-], 1..64 characters")
	case "epoch-preview", "epoch-prune":
		usage += " INSTANCE --revision N --expected-digest HASH --cutoff 0iEVENT"
		flags.Uint64Var(&revision, "revision", 0, "required expected configuration revision")
		flags.StringVar(&digest, "expected-digest", "", "required inventory SHA-256 from the selected snapshot")
		flags.StringVar(&cutoff, "cutoff", "", "selected epoch and all older epochs; newest two are protected")
		if command == "epoch-prune" {
			usage = "epoch-prune INSTANCE --revision N --expected-digest HASH --cutoff 0iEVENT --request-id ID --confirm-history-loss"
			flags.StringVar(&requestID, "request-id", "", "required caller-chosen idempotency key")
			flags.BoolVar(&confirmHistoryLoss, "confirm-history-loss", false, "confirm irreversible removal of the selected epoch history")
		}
	case "watch":
		usage += " [--interval 1s]"
		flags.DurationVar(&interval, "interval", time.Second, "snapshot polling interval, at least 100ms; cancellation exits successfully")
	default:
		return fail(errors.New("unknown subcommand; use --help for usage"), 2)
	}

	var instanceID, kind string
	if command == "project-status" || command == "configure" || command == "operate" || command == "create-fake" || command == "create-comet" || command == "epoch-preview" || command == "epoch-prune" {
		if len(args) > 0 && args[0] != "--help" && args[0] != "-h" {
			instanceID, args = args[0], args[1:]
		}
		if command == "operate" && len(args) > 0 && args[0] != "--help" && args[0] != "-h" {
			kind, args = args[0], args[1:]
		}
	}
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			fmt.Fprintf(stdout, "Usage: urbit-collector --socket /absolute/path/runner.sock %s\n\n%s\n", usage, scope)
			flags.SetOutput(stdout)
			flags.PrintDefaults()
			return 0
		}
		return fail(err, 2)
	}
	if flags.NArg() != 0 {
		return fail(errors.New("unexpected trailing arguments; command flags must follow positional arguments"), 2)
	}
	flags.Visit(func(f *flag.Flag) {
		if f.Name == "memory-gib" {
			memorySet = true
		}
		if f.Name == "cpus" {
			cpuSet = true
		}
		if f.Name == "native-control" {
			nativeControlSet = true
		}
		if f.Name == "native-control" || f.Name == "loom" && command != "configure" {
			runtimeSettings = true
		}
		if f.Name == "ship" || f.Name == "pier-name" {
			fakeOptions = true
		}
	})
	if command == "project-status" && !validID(instanceID) {
		return fail(errors.New("project-status requires a valid project ID; use projects to read saved IDs"), 2)
	}
	if fakeOptions {
		if !strings.HasPrefix(fakeShip, "~") {
			fakeShip = "~" + fakeShip
		}
		if pierName == "" {
			pierName = instanceID
		}
		if !protocol.ValidFakeShip(fakeShip) || len(fakeShip) > 28 || !protocol.ValidPierName(pierName) {
			return fail(errors.New("require a valid fake Urbit name and a pier directory basename (letters, digits, hyphens, underscores; start with a letter or digit)"), 2)
		}
	}
	if (*socket == "") == (*runnerName == "") || (*socket != "" && !collection.ValidSocket(*socket)) || (*runnerName != "" && !validID(*runnerName)) {
		return fail(errors.New("select either --socket with an absolute clean path or --runner with an enrolled name before the subcommand"), 2)
	}
	if *configDir != "" && (!filepath.IsAbs(*configDir) || filepath.Clean(*configDir) != *configDir) {
		return fail(errors.New("--config-dir must be absolute and clean"), 2)
	}
	if command == "configure" || command == "operate" || command == "epoch-preview" || command == "epoch-prune" {
		if !validID(instanceID) {
			return fail(errors.New("instance ID is required: use 1..64 ASCII letters, digits, underscores, or hyphens"), 2)
		}
		if revision == 0 {
			return fail(errors.New("--revision is required and must be positive"), 2)
		}
	}
	switch command {
	case "create-fake", "create-comet":
		if (memorySet && (memoryGiB < 1 || memoryGiB > uint(protocol.MaxMemoryGiB))) || (cpuSet && (cpuCores < 1 || cpuCores > uint(protocol.MaxCPUCores))) {
			return fail(errors.New("--memory-gib must be 1..64 GiB; --cpus must be 1..16 cores"), 2)
		}
		if !validCreationLoom(loom, runtimeProfile) {
			return fail(errors.New("--loom must be in 30..34 (1–16 GiB), or within the selected local runtime maximum (at most40)"), 2)
		}
		if _, err := bootstrapChoice(bootstrap, pillSource); err != nil {
			return fail(err, 2)
		}
		if _, err := expectedPill(pillSource, pillSHA, pillSize); err != nil {
			return fail(err, 2)
		}
		if pierPath != "" && (!pierstore.ValidPath(pierPath) || (command == "create-fake" && pierstore.Kind(pierPath) != "fake") || (command == "create-comet" && pierstore.Kind(pierPath) != "comet")) {
			return fail(errors.New("invalid pier convention path for this ship type"), 2)
		}
		if !validID(instanceID) || !validID(requestID) || httpPort < 1024 || httpPort > 65535 {
			return fail(errors.New("create-fake requires valid instance/request IDs and --http-port in 1024..65535"), 2)
		}
		if command == "create-comet" && (!confirmNetwork || *runnerName == "" || *expectedRunner == "") {
			return fail(errors.New("create-comet requires a pinned --runner/--expected-runner-id and --confirm-network"), 2)
		}
	case "configure":
		if (memorySet && (memoryGiB < 1 || memoryGiB > uint(protocol.MaxMemoryGiB))) || (cpuSet && (cpuCores < 1 || cpuCores > uint(protocol.MaxCPUCores))) {
			return fail(errors.New("--memory-gib must be 1..64 GiB; --cpus must be 1..16 cores"), 2)
		}
		if httpPort == 0 || httpPort > 65535 || amesPort == 0 || amesPort > 65535 {
			return fail(errors.New("--http-port and --ames-port are required and must be in 1..65535"), 2)
		}
		if loom < protocol.MinLoom || loom > 40 || runtimeProfile != "" && !validCreationLoom(loom, runtimeProfile) {
			return fail(errors.New("--loom is required: 30..34 for bundled runtimes, up to the installed local runtime's declared maximum (at most 40)"), 2)
		}
		runtimeSettings = runtimeSettings || loom < 31 || loom > 33
	case "operate":
		if kind != "start" && kind != "stop" && kind != "pack" && kind != "meld" && kind != "roll" && kind != "inspect-epochs" && kind != "recover-import" {
			return fail(errors.New("operation must be start, stop, pack, meld, roll, inspect-epochs, or recover-import"), 2)
		}
		if kind == "recover-import" && (*runnerName == "" || *expectedRunner == "") {
			return fail(errors.New("recover-import requires a pinned --runner/--expected-runner-id"), 2)
		}
		if !validID(requestID) {
			return fail(errors.New("--request-id is required: use 1..64 ASCII letters, digits, underscores, or hyphens"), 2)
		}
	case "epoch-preview", "epoch-prune":
		if _, err := epochs.Number(cutoff); err != nil {
			return fail(err, 2)
		}
		if !epochs.ValidDigest(digest) {
			return fail(errors.New("--expected-digest requires the inventory SHA-256"), 2)
		}
		if command == "epoch-prune" && (!validID(requestID) || !confirmHistoryLoss) {
			return fail(errors.New("epoch-prune requires a request ID and --confirm-history-loss"), 2)
		}
	case "watch":
		if interval < 100*time.Millisecond {
			return fail(errors.New("--interval must be at least 100ms"), 2)
		}
	}

	var c *client.Client
	var identity *client.Identity
	if *runnerName != "" {
		registry, err := openRegistry(*configDir)
		if err != nil {
			return fail(err, 1)
		}
		entry, err := registry.Get(ctx, *runnerName)
		if err != nil {
			if command == "watch" && ctx.Err() != nil && errors.Is(err, ctx.Err()) {
				return 0
			}
			return fail(err, 1)
		}
		pin := entry.Identity()
		identity = &pin
		c = entry.Client(true)
	} else {
		c = client.New(*socket)
	}
	defer c.Close()
	hello, err := c.Hello(ctx)
	if err == nil && identity != nil {
		err = identity.Check(hello.RunnerID, hello.Mode)
	}
	if err == nil && *expectedRunner != "" && hello.RunnerID != *expectedRunner {
		err = client.ErrIdentityMismatch
	}
	if err != nil {
		if command == "watch" && ctx.Err() != nil && errors.Is(err, ctx.Err()) {
			return 0
		}
		return fail(err, 1)
	}
	if memoryGiB > uint(protocol.LegacyMaxMemoryGiB) && !slices.Contains(hello.Features, protocol.ExtendedContainerResourcesFeature) {
		return fail(errors.New("update this runner for container-resources-v2 before requesting more than 16 GiB"), 1)
	}
	if (memorySet || cpuSet) && !slices.Contains(hello.Features, protocol.ContainerResourcesFeature) {
		return fail(errors.New("update this runner for container-resources-v1 before changing resource limits"), 1)
	}
	if runtimeSettings && !slices.Contains(hello.Features, protocol.RuntimeSettingsFeature) {
		return fail(errors.New("update this runner for runtime-settings capability before changing loom/native control"), 1)
	}
	if command == "create-fake" || command == "create-comet" {
		ctx, err = creationContext(ctx, loom, hello)
		if err != nil {
			return fail(err, 1)
		}
	}
	if nativeControl && command != "create-fake" && !slices.Contains(hello.Features, protocol.NativeControlAllShipsFeature) {
		fake := false
		if command == "configure" {
			snapshot, err := checkedSnapshot(ctx, c, identity)
			if err != nil {
				return fail(err, 1)
			}
			for _, instance := range snapshot.Instances {
				if instance.ID == instanceID {
					fake = instance.Mode == "fake"
					break
				}
			}
		}
		if !fake {
			return fail(errors.New("update this runner for native-control-all-ships capability before enabling native control on a nonfake or unknown ship"), 1)
		}
	}
	encoder := newOutput(stdout, format, command == "watch")
	if pierPath != "" && !slices.Contains(hello.Features, "pier-storage") {
		return fail(errors.New("update this runner for convention-based pier storage"), 1)
	}
	var boot *protocol.Bootstrap
	if command == "create-fake" || command == "create-comet" {
		if command == "create-comet" && (hello.Mode != "development-managed" || hello.AccessRole != "operator" || !slices.Contains(hello.Features, "create-comet")) {
			return fail(errors.New("comet creation requires an operator and the explicit development-managed mode/capability"), 1)
		}
		if command == "create-fake" && !slices.Contains(hello.Features, "create-fake") {
			return fail(errors.New("this runner does not support create-fake"), 1)
		}
		supported := slices.Contains(hello.Features, "bootstrap-selection")
		if bootstrap != "" || pillSource != "" {
			if !supported || hello.AccessRole != "operator" {
				return fail(errors.New("bootstrap selection requires an updated operator runner"), 1)
			}
		}
		if supported {
			choice, _ := bootstrapChoice(bootstrap, pillSource)
			expected, _ := expectedPill(pillSource, pillSHA, pillSize)
			p, err := stageSelectedPillExpected(ctx, c, pillSource, expected)
			if err != nil {
				return fail(err, 1)
			}
			boot = &protocol.Bootstrap{Kind: choice, Pill: p}
		}
	}
	var result any
	switch command {
	case "hello":
		result = hello
	case "app-policy":
		var policy protocol.AppPolicyStatus
		policy, err = c.AppPolicy(ctx, client.Identity{RunnerID: hello.RunnerID, Mode: hello.Mode})
		result = policy
		if err == nil && (policyInstance != "" || policyDesk != "") {
			target := apppolicy.Target{InstanceID: policyInstance, Desk: policyDesk}
			if target.Validate() != nil || policyInstance == "" {
				return fail(errors.New("require a valid --instance and optional --desk"), 2)
			}
			found := false
			for _, item := range policy.Targets {
				if item.Target.InstanceID != policyInstance {
					continue
				}
				target = item.Target
				target.Desk = policyDesk
				found = true
				effective := policy.Policy.Effective(target)
				if !item.Ready {
					effective = apppolicy.Effective{CreateDesk: apppolicy.Decision{Value: apppolicy.Block, Source: "unresolved identity"}, Commit: apppolicy.Decision{Value: apppolicy.Block, Source: "unresolved identity"}, Publish: apppolicy.Decision{Value: apppolicy.Block, Source: "unresolved identity"}}
				}
				result = struct {
					protocol.AppPolicyStatus
					Target    apppolicy.Target    `json:"target"`
					Effective apppolicy.Effective `json:"effective"`
				}{policy, target, effective}
			}
			if !found {
				return fail(errors.New("instance is not in this runner's saved policy inventory"), 1)
			}
		}
	case "snapshot":
		result, err = checkedSnapshot(ctx, c, identity)
	case "project-status":
		result, err = c.ProjectStatus(ctx, client.Identity{RunnerID: hello.RunnerID, Mode: hello.Mode}, instanceID)
	case "projects":
		result, err = c.Projects(ctx, client.Identity{RunnerID: hello.RunnerID, Mode: hello.Mode})
	case "suggest-port":
		if *expectedRunner == "" || !slices.Contains(hello.Features, "host-port-suggestion") {
			return fail(errors.New("suggest-port requires a pinned runner with host-port-suggestion support"), 2)
		}
		var suggestion protocol.PortSuggestion
		suggestion, err = c.SuggestHTTPPort(ctx)
		if err == nil && (suggestion.RunnerID != hello.RunnerID || suggestion.HTTPPort < 1024 || suggestion.ContainerPort != 8080) {
			err = errors.New("invalid host port suggestion")
		}
		result = suggestion
	case "create-fake":
		if !slices.Contains(hello.Features, "create-fake") {
			return fail(errors.New("this runner does not support create-fake"), 1)
		}
		req := protocol.CreateFakeRequest{Bootstrap: boot, ID: instanceID, Label: label, RequestID: requestID, PierPath: pierPath, Config: protocol.Configuration{RuntimeProfile: runtimeProfile, HTTPPort: uint16(httpPort), AmesPort: 34343, Loom: uint8(loom), NativeControl: nativeControl, MemoryGiB: uint8(memoryGiB), CPUCores: uint8(cpuCores)}}
		if fakeOptions {
			if !slices.Contains(hello.Features, "fake-ship-options") {
				return fail(errors.New("update this runner to choose a fake identity and pier directory"), 1)
			}
			req.FakeShip, req.PierName = fakeShip, pierName
		}
		result, err = c.CreateFake(ctx, req)
	case "create-comet":
		if hello.Mode != "development-managed" || hello.AccessRole != "operator" || !slices.Contains(hello.Features, "create-comet") {
			return fail(errors.New("comet creation requires an operator and the explicit development-managed mode/capability"), 1)
		}
		result, err = c.CreateComet(ctx, protocol.CreateCometRequest{CreateFakeRequest: protocol.CreateFakeRequest{Bootstrap: boot, ID: instanceID, Label: label, RequestID: requestID, PierPath: pierPath, Config: protocol.Configuration{RuntimeProfile: runtimeProfile, HTTPPort: uint16(httpPort), AmesPort: 34343, Loom: uint8(loom), NativeControl: nativeControl, MemoryGiB: uint8(memoryGiB), CPUCores: uint8(cpuCores)}}, ConfirmNetwork: confirmNetwork})
	case "configure":
		result, err = c.Configure(ctx, instanceID, protocol.ConfigureRequest{
			ConfirmRuntimeChange:  confirmRuntimeChange,
			ExpectedRevision:      revision,
			PreserveNativeControl: !nativeControlSet,
			Config: protocol.Configuration{
				RuntimeProfile: runtimeProfile, HTTPPort: uint16(httpPort), AmesPort: uint16(amesPort), Loom: uint8(loom), NativeControl: nativeControl, MemoryGiB: uint8(memoryGiB), CPUCores: uint8(cpuCores),
			},
		})
	case "operate":
		if (kind == "pack" || kind == "meld" || kind == "roll") && !slices.Contains(hello.Features, "offline-"+kind) {
			return fail(fmt.Errorf("this runner does not support offline %s", kind), 1)
		}
		if kind == "recover-import" && (hello.AccessRole != "operator" || !slices.Contains(hello.Features, "recover-import")) {
			return fail(errors.New("import recovery requires an operator and an updated runner with recover-import capability"), 1)
		}
		if kind == "inspect-epochs" && !slices.Contains(hello.Features, "epoch-inventory") {
			return fail(errors.New("this runner does not support epoch inventory"), 1)
		}
		result, err = c.Operate(ctx, instanceID, protocol.OperationRequest{
			RequestID: requestID, Kind: kind, ExpectedRevision: revision,
		})
	case "epoch-preview":
		if !slices.Contains(hello.Features, "epoch-inventory") {
			return fail(errors.New("this runner does not support epoch inventory"), 1)
		}
		snapshot, readErr := checkedSnapshot(ctx, c, identity)
		if readErr != nil {
			return fail(readErr, 1)
		}
		if snapshot.RunnerID != hello.RunnerID || snapshot.Mode != hello.Mode {
			return fail(client.ErrIdentityMismatch, 1)
		}
		var selected *protocol.Instance
		for i := range snapshot.Instances {
			if snapshot.Instances[i].ID == instanceID {
				selected = &snapshot.Instances[i]
				break
			}
		}
		if selected == nil {
			return fail(errors.New("instance is absent from the snapshot"), 1)
		}
		if selected.Mode == "comet" && !slices.Contains(hello.Features, "comet-epochs") {
			return fail(errors.New("this runner does not support comet epoch previews"), 1)
		}
		if selected.ConfigRevision != revision || selected.ActiveOperationID != "" || selected.RecoveryRequired || selected.DesiredState != "stopped" || selected.ObservedState != "stopped" {
			return fail(errors.New("epoch preview requires the selected revision and a clean stopped instance without active work"), 1)
		}
		preview, planErr := epochs.Plan(selected.Epochs, cutoff, digest, time.Now().UTC())
		if planErr != nil {
			return fail(planErr, 1)
		}
		preview.RunnerID, preview.InstanceID, preview.ConfigRevision = snapshot.RunnerID, instanceID, revision
		prefixSupported := selected.Mode == "comet" && slices.Contains(hello.Features, "comet-prune-prefix") || selected.Mode != "comet" && slices.Contains(hello.Features, "epoch-prune-prefix")
		if prefixSupported {
			if _, scopeErr := epochs.PrunePlan(selected.Epochs, cutoff, digest, time.Now().UTC()); scopeErr == nil {
				preview.DeletionSupported = true
			}
		} else if selected.Mode != "comet" && slices.Contains(hello.Features, "epoch-prune-genesis") {
			if _, scopeErr := epochs.GenesisPlan(selected.Epochs, cutoff, digest, time.Now().UTC()); scopeErr == nil {
				preview.DeletionSupported = true
			}
		}
		result = preview
	case "epoch-prune":
		if !slices.Contains(hello.Features, "comet-prune-prefix") && !slices.Contains(hello.Features, "epoch-prune-prefix") && (!slices.Contains(hello.Features, "epoch-prune-genesis") || cutoff != "0i0") {
			return fail(errors.New("this runner does not support the requested prefix pruning scope"), 1)
		}
		result, err = c.Operate(ctx, instanceID, protocol.OperationRequest{RequestID: requestID, Kind: "prune-epochs", ExpectedRevision: revision, EpochCutoff: cutoff, InventoryDigest: digest, ConfirmHistoryLoss: confirmHistoryLoss})
	case "watch":
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			if ctx.Err() != nil {
				return 0
			}
			snapshot, err := checkedSnapshot(ctx, c, identity)
			if err != nil {
				if ctx.Err() != nil && errors.Is(err, ctx.Err()) {
					return 0
				}
				return fail(err, 1)
			}
			if err := encoder.Encode(snapshot); err != nil {
				return fail(err, 1)
			}
			select {
			case <-ctx.Done():
				return 0
			case <-ticker.C:
			}
		}
	}
	if err != nil {
		return fail(err, 1)
	}
	if configured, ok := result.(protocol.Instance); ok && command == "configure" {
		warnLoomMemory(stderr, configured.Config.Loom, configured.Config.MemoryGiB)
	}
	if command == "create-fake" || command == "create-comet" {
		warnLoomMemory(stderr, uint8(loom), uint8(memoryGiB))
	}
	if err := encoder.Encode(result); err != nil {
		return fail(err, 1)
	}
	return 0
}

func checkedSnapshot(ctx context.Context, c *client.Client, identity *client.Identity) (protocol.Snapshot, error) {
	snapshot, err := c.Snapshot(ctx)
	if err == nil && identity != nil {
		err = identity.Check(snapshot.RunnerID, snapshot.Mode)
	}
	return snapshot, err
}

func validID(id string) bool {
	if len(id) < 1 || len(id) > 64 {
		return false
	}
	for i := 0; i < len(id); i++ {
		b := id[i]
		if !((b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9') || b == '_' || b == '-') {
			return false
		}
	}
	return true
}
