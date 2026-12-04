package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"syscall"

	"git.thechristophgroup.org/thelifeandtimes/omabit/internal/pierstore"
	"git.thechristophgroup.org/thelifeandtimes/omabit/internal/protocol"
)

func readBootKey(path string) (string, error) {
	return readBootKeyFile(path, false)
}

func readBootKeyInput(r io.Reader) (string, error) {
	b, err := io.ReadAll(io.LimitReader(r, protocol.MaxBootKeyBytes+1))
	key := strings.TrimSpace(string(b))
	if err != nil || len(b) > protocol.MaxBootKeyBytes || !protocol.ValidBootKey(key) {
		return "", errors.New("boot key must be a bounded 0w key; contents are never included in errors")
	}
	return key, nil
}

func readBootKeyFile(path string, secure bool) (string, error) {
	bad := errors.New("boot key must be an owned private regular file containing a bounded 0w key")
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return "", bad
	}
	defer f.Close()
	i, err := f.Stat()
	if err != nil {
		return "", bad
	}
	st, ok := i.Sys().(*syscall.Stat_t)
	if !ok || !i.Mode().IsRegular() || st.Uid != uint32(os.Geteuid()) || st.Nlink != 1 || i.Size() > protocol.MaxBootKeyBytes {
		return "", bad
	}
	if i.Mode().Perm()&0077 != 0 {
		if !secure {
			return "", errors.New("key file is readable by other users; run chmod 600 on the file, or use --secure-key-file to make this owned file private")
		}
		// Change the already checked descriptor, never reopen a path that may
		// have been replaced. Symlinks, foreign owners and hard links fail above.
		if err := f.Chmod(0600); err != nil {
			return "", errors.New("could not make the owned key file private")
		}
	}
	return readBootKeyInput(f)
}

func runKeyBoot(ctx context.Context, args []string, dir, socket, runner, expected, format string, out, stderr io.Writer, fail func(error, int) int) int {
	var req protocol.CreateShipRequest
	var file, pillSource, bootstrap string
	var pillSHA string
	var pillSize int64
	var port, ames, loom, memoryGiB, cpuCores uint
	var memorySet, cpuSet bool
	var native, runtimeSettings, keyStdin, secureKeyFile bool
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		req.ID, args = args[0], args[1:]
	}
	f := flag.NewFlagSet("create-ship", flag.ContinueOnError)
	f.SetOutput(io.Discard)
	f.StringVar(&req.Ship, "ship", "", "expected owned Urbit identity")
	f.StringVar(&req.PierPath, "pier-path", "", "convention-relative livenet destination")
	f.StringVar(&req.RequestID, "request-id", "", "actor-scoped request identity")
	f.StringVar(&req.Label, "label", "", "instance label")
	f.StringVar(&req.Config.RuntimeProfile, "runtime-profile", "", "immutable reviewed runtime; omission retains official Vere 4.6")
	f.StringVar(&file, "key-file", "", "private local boot key file; contents never enter command arguments")
	f.BoolVar(&keyStdin, "key-stdin", false, "read a pasted boot key privately from standard input")
	f.BoolVar(&secureKeyFile, "secure-key-file", false, "make the selected owned regular key file private before reading it")
	f.UintVar(&port, "http-port", 0, "host loopback HTTP port")
	f.UintVar(&ames, "ames-port", 0, "host Ames UDP port; zero/omitted chooses automatically")
	f.UintVar(&memoryGiB, "memory-gib", 0, "container RAM ceiling in GiB (1..64); omitted=4")
	f.UintVar(&cpuCores, "cpus", 0, "container CPU quota in whole cores (1..16); omitted=2")
	f.UintVar(&loom, "loom", protocol.DefaultLoom, "loom byte exponent 30..34: 30=1 GiB, 31=2 GiB, 34=16 GiB address space; not resident memory or the separate container RAM limit (4 GiB by default). Installed local runtimes may declare a larger maximum, up to40")
	f.BoolVar(&native, "native-control", false, "enable local-owner native control (default off)\n\n"+protocol.NativeControlWarning)
	f.StringVar(&pillSource, "pill", "", "Recommended Apps release URL (known S3 default is a frozen release alias), or explicit custom HTTPS URL/local file; blank uses Vere canonical default")
	f.StringVar(&pillSHA, "pill-sha256", "", "trusted expected SHA-256 for a custom pill; requires --pill-size (built-in release is always pinned)")
	f.Int64Var(&pillSize, "pill-size", 0, "trusted expected byte count for a custom pill; requires --pill-sha256")
	f.StringVar(&bootstrap, "bootstrap", "", "bare or recommended; recommended requires --pill")
	f.BoolVar(&req.ConfirmNetwork, "confirm-network", false, "boot a real networked identity on explicit Start")
	if err := f.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			fmt.Fprintln(out, "Usage: urbit-collector --runner NAME --expected-runner-id ID create-ship --ship ~SHIP (--key-file FILE [--secure-key-file] | --key-stdin) --request-id ID --confirm-network [--http-port PORT --ames-port PORT --bootstrap bare|recommended --pill URL_OR_FILE]\nInstance name and tier path are derived; omitted ports are allocated atomically. Bare uses Vere's canonical default; recommended requires a selected pill.")
			f.SetOutput(out)
			f.PrintDefaults()
			return 0
		}
		return fail(errors.New("invalid key-boot arguments"), 2)
	}
	f.Visit(func(flag *flag.Flag) {
		if flag.Name == "memory-gib" {
			memorySet = true
		}
		if flag.Name == "cpus" {
			cpuSet = true
		}
		if flag.Name == "loom" || flag.Name == "native-control" {
			runtimeSettings = true
		}
	})
	if (memorySet && (memoryGiB < 1 || memoryGiB > uint(protocol.MaxMemoryGiB))) || (cpuSet && (cpuCores < 1 || cpuCores > uint(protocol.MaxCPUCores))) {
		return fail(errors.New("--memory-gib must be 1..64 GiB; --cpus must be 1..16 cores"), 2)
	}
	if !validCreationLoom(loom, req.Config.RuntimeProfile) {
		return fail(errors.New("--loom must be in 30..34 (1–16 GiB), or within the selected local runtime maximum (at most40)"), 2)
	}
	req.Ship = strings.TrimSpace(req.Ship)
	if !strings.HasPrefix(req.Ship, "~") {
		req.Ship = "~" + req.Ship
	}
	if message := protocol.ShipNameProblem(req.Ship); message != "" {
		return fail(errors.New(message), 2)
	}
	class := protocol.ShipClass(req.Ship)
	derived := strings.TrimPrefix(req.Ship, "~")
	if req.ID == "" {
		req.ID = derived
	}
	if req.PierPath == "" {
		req.PierPath = "livenet/" + map[string]string{"galaxy": "galaxies", "star": "stars", "planet": "planets", "moon": "moons"}[class] + "/" + derived + "/" + derived
	}
	if (file == "") == !keyStdin || keyStdin && secureKeyFile {
		return fail(errors.New("choose exactly one of --key-file or --key-stdin; --secure-key-file applies only to a file"), 2)
	}
	if f.NArg() != 0 {
		return fail(errors.New("unexpected trailing key-boot arguments"), 2)
	}
	if socket != "" || !validID(runner) || !validID(expected) {
		return fail(errors.New("select an enrolled runner and its expected runner ID"), 2)
	}
	if class == "comet" {
		return fail(errors.New("use New comet to generate a comet identity; key boot accepts galaxies, stars, planets and moons"), 2)
	}
	if !validID(req.ID) || req.ID != derived {
		return fail(errors.New("instance name must be the Urbit ID without ~"), 2)
	}
	if !validID(req.RequestID) {
		return fail(errors.New("key boot requires a valid request ID"), 2)
	}
	if pierstore.Kind(req.PierPath) != class {
		return fail(fmt.Errorf("pier path must match the %s tier", class), 2)
	}
	if port != 0 && port < 1024 || port > 65535 || ames != 0 && ames < 1024 || ames > 65535 {
		return fail(errors.New("HTTP/Ames ports must be automatic (zero/omitted) or 1024–65535"), 2)
	}
	if !req.ConfirmNetwork {
		return fail(errors.New("key boot requires --confirm-network"), 2)
	}
	if _, err := bootstrapChoice(bootstrap, pillSource); err != nil {
		return fail(err, 2)
	}
	expectedPill, err := expectedPill(pillSource, pillSHA, pillSize)
	if err != nil {
		return fail(err, 2)
	}
	r, err := openRegistry(dir)
	if err != nil {
		return fail(err, 1)
	}
	entry, err := r.Get(ctx, runner)
	if err != nil {
		return fail(err, 1)
	}
	if entry.RunnerID != expected {
		return fail(errors.New("runner selection changed"), 1)
	}
	c := entry.Client(true)
	defer c.Close()
	h, err := c.Hello(ctx)
	if err != nil {
		return fail(err, 1)
	}
	if h.AccessRole != "operator" || !slices.Contains(h.Features, "key-boot-options") {
		return fail(errors.New("runner requires operator key-boot capability"), 1)
	}
	if memoryGiB > uint(protocol.LegacyMaxMemoryGiB) && !slices.Contains(h.Features, protocol.ExtendedContainerResourcesFeature) {
		return fail(errors.New("update this runner for container-resources-v2 before requesting more than 16 GiB"), 1)
	}
	if (memorySet || cpuSet) && !slices.Contains(h.Features, protocol.ContainerResourcesFeature) {
		return fail(errors.New("update this runner for container-resources-v1 before changing resource limits"), 1)
	}
	if runtimeSettings && !slices.Contains(h.Features, protocol.RuntimeSettingsFeature) {
		return fail(errors.New("update this runner for runtime-settings capability before changing loom/native control"), 1)
	}
	ctx, err = creationContext(ctx, loom, h)
	if err != nil {
		return fail(err, 1)
	}
	if native && !slices.Contains(h.Features, protocol.NativeControlAllShipsFeature) {
		return fail(errors.New("update this runner for native-control-all-ships capability before enabling native control"), 1)
	}
	warnLoomMemory(stderr, uint8(loom), uint8(memoryGiB))
	if keyStdin {
		req.Key, err = readBootKeyInput(os.Stdin)
	} else {
		req.Key, err = readBootKeyFile(file, secureKeyFile)
	}
	if err != nil {
		return fail(err, 2)
	}
	req.Pill, err = stageSelectedPillExpected(ctx, c, pillSource, expectedPill)
	if err != nil {
		return fail(err, 1)
	}
	req.Config = protocol.Configuration{RuntimeProfile: req.Config.RuntimeProfile, HTTPPort: uint16(port), AmesPort: uint16(ames), Loom: uint8(loom), NativeControl: native, MemoryGiB: uint8(memoryGiB), CPUCores: uint8(cpuCores)}
	op, err := c.CreateShip(ctx, req)
	req.Key = ""
	if err != nil {
		return fail(err, 1)
	}
	if err := newOutput(out, format, false).Encode(op); err != nil {
		return fail(errors.New("could not write registration result"), 1)
	}
	return 0
}
