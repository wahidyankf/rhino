package publicsafety_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"

	gate "github.com/wahidyankf/rhino/scripts/lib/publicsafety"
	"github.com/wahidyankf/rhino/scripts/lib/publicsafety/host"
	"github.com/wahidyankf/rhino/tests/bdd/publicsafety"
)

// The integration level runs the program's own use cases over this machine's
// adapters: real files, real Git, real grep, and a stub scanner. Only the
// download and the archive's digest are doubled, so no run reaches the network.
//
// @scenario specs/behaviours/public-safety.feature: *

func TestPublicSafetyFeature(t *testing.T) {
	t.Parallel()

	publicsafety.RunFeature(t, openLocal)
}

func TestPublicSafetyCases(t *testing.T) {
	t.Parallel()

	publicsafety.RunCases(t, openLocal)
}

const archiveName = "trufflehog.tar.gz"

// local is the integration level's driver.
type local struct {
	*publicsafety.Disk

	downloads int
	fault     string
	abandoned []*pause
}

func openLocal() (*local, error) {
	disk, err := publicsafety.NewDisk()
	if err != nil {
		return nil, err
	}
	return &local{Disk: disk, downloads: 0, fault: "", abandoned: nil}, nil
}

// pause is one run held between extraction and stamping.
type pause struct {
	extracted chan struct{}
	release   chan struct{}
	ended     chan struct{}
	cancel    context.CancelFunc
	result    publicsafety.Result
}

// held describes the paused run to the steps. Killing it leaves it where it
// is: it does nothing more, and cleans up nothing.
func (p *pause) held() publicsafety.Held {
	return publicsafety.Held{
		Release: func() (publicsafety.Result, error) {
			close(p.release)
			<-p.ended
			return p.result, nil
		},
		Kill: func() error { return nil },
		Terminate: func() (publicsafety.Result, error) {
			p.cancel()
			<-p.ended
			return p.result, nil
		},
	}
}

// options changes the dependencies of one run.
type options func(*gate.Dependencies)

// run runs the program in process, in the call's directory and environment.
func (l *local) run(
	ctx context.Context, call publicsafety.Call, hold func(context.Context) error, changes ...options,
) publicsafety.Result {
	var stdout, stderr bytes.Buffer
	dependencies := host.New(&stdout, &stderr)
	values := l.Environment(call)
	dependencies.Getenv = func(name string) string { return values[name] }
	directory := l.Path(call.Directory)
	dependencies.Files.Enter(directory)
	dependencies.Tools = &tools{Tools: dependencies.Tools, owner: l, directory: directory, hold: hold}
	for _, change := range changes {
		change(&dependencies)
	}
	status := gate.Main(ctx, l.Arguments(call), dependencies)
	return publicsafety.Result{Status: status, Stdout: stdout.String(), Stderr: stderr.String()}
}

// Run runs the program once.
func (l *local) Run(call publicsafety.Call) (publicsafety.Result, error) {
	return l.run(context.Background(), call, nil), nil
}

// tools doubles the download and the archive, and keeps the real digest of
// every other file.
type tools struct {
	gate.Tools

	owner     *local
	directory string
	hold      func(context.Context) error
}

func (t *tools) resolve(name string) string {
	if filepath.IsAbs(name) {
		return name
	}
	return filepath.Join(t.directory, name)
}

// Download records the attempt and writes bytes that are no archive.
func (t *tools) Download(_ context.Context, _, name string) error {
	t.owner.downloads++
	return os.WriteFile(t.resolve(name), []byte("not a real archive\n"), 0o600)
}

// Digest answers the approved digest for the archive alone.
func (t *tools) Digest(ctx context.Context, name string) (string, error) {
	if filepath.Base(name) != archiveName {
		return t.Tools.Digest(ctx, name)
	}
	if t.owner.fault == publicsafety.FaultDigest {
		return strings.Repeat("0", 64), nil
	}
	return publicsafety.ApprovedDigest(t.owner.Platform()), nil
}

// Extract places a stub scanner, or meets the fault.
func (t *tools) Extract(ctx context.Context, _, directory string) error {
	program := filepath.Join(t.resolve(directory), "trufflehog")
	switch t.owner.fault {
	case publicsafety.FaultExtraction:
		return errors.Join(os.WriteFile(program, []byte("partial"), 0o600), errors.New("the extraction failed"))
	case publicsafety.FaultDangling:
		return os.Symlink(filepath.Join(t.owner.Root(), "absent"), program)
	}
	stub, err := t.owner.Scanner(publicsafety.ScannerNormal)
	if err != nil {
		return err
	}
	content, err := os.ReadFile(stub)
	if err != nil {
		return err
	}
	if err := os.WriteFile(program, content, 0o600); err != nil {
		return err
	}
	if t.hold == nil {
		return nil
	}
	return t.hold(ctx)
}

// Hold starts a run and returns once it has extracted the scanner.
func (l *local) Hold(call publicsafety.Call) (publicsafety.Held, error) {
	ctx, cancel := context.WithCancel(context.Background())
	held := &pause{
		extracted: make(chan struct{}), release: make(chan struct{}), ended: make(chan struct{}),
		cancel: cancel, result: publicsafety.Result{Status: 0, Stdout: "", Stderr: ""},
	}
	stop := func(ctx context.Context) error {
		close(held.extracted)
		select {
		case <-held.release:
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	go func() {
		held.result = l.run(ctx, call, stop)
		close(held.ended)
	}()
	l.abandoned = append(l.abandoned, held)
	select {
	case <-held.extracted:
		return held.held(), nil
	case <-held.ended:
		return publicsafety.Held{}, fmt.Errorf("the held run ended first: %s", held.result.Output())
	}
}

// racing publishes another run's entry just before this run renames its own.
type racing struct {
	gate.Files

	first func()
}

// Rename runs the winner once, and then renames.
func (r *racing) Rename(from, target string) error {
	if r.first != nil {
		first := r.first
		r.first = nil
		first()
	}
	return r.Files.Rename(from, target)
}

// Race runs a call whose publish a complete run wins.
func (l *local) Race(call publicsafety.Call) (publicsafety.Result, publicsafety.Result, error) {
	var winner publicsafety.Result
	loser := l.run(context.Background(), call, nil, func(dependencies *gate.Dependencies) {
		dependencies.Files = &racing{Files: dependencies.Files, first: func() {
			winner = l.run(context.Background(), call, nil)
		}}
	})
	return loser, winner, nil
}

// Fault makes later runs meet a fault.
func (l *local) Fault(kind string) { l.fault = kind }

// Downloads counts the downloads started so far.
func (l *local) Downloads() (int, error) { return l.downloads, nil }

// Interrupt cancels a run while its scanner is running.
func (l *local) Interrupt(call publicsafety.Call) (publicsafety.Result, error) {
	program, err := l.Scanner(publicsafety.ScannerWait)
	if err != nil {
		return publicsafety.Result{}, err
	}
	call.Environment["PUBLIC_SAFETY_SCANNER"] = program
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	ended := make(chan struct{})
	var result publicsafety.Result
	go func() {
		result = l.run(ctx, call, nil)
		close(ended)
	}()
	waitErr := l.WaitFor(publicsafety.WaitingScanner, ended)
	cancel()
	<-ended
	if waitErr != nil {
		return result, waitErr
	}
	return result, l.scannerGone()
}

// scannerGone fails when the waiting scanner survived its run.
func (l *local) scannerGone() error {
	content, err := os.ReadFile(l.Path(publicsafety.WaitingScanner))
	if err != nil {
		return err
	}
	process, err := strconv.Atoi(strings.TrimSpace(string(content)))
	if err != nil {
		return err
	}
	if syscall.Kill(process, 0) == nil {
		return errors.New("the interrupted scanner survived")
	}
	return nil
}

// KeyAttempts counts nothing here: a run in this process cannot be watched
// through PATH. The end-to-end level watches the key tools.
func (l *local) KeyAttempts() (int, error) { return 0, nil }

// Wiring checks the repository's own declaration.
func (l *local) Wiring() error { return publicsafety.CheckWiring(publicsafety.RepositoryFile) }

// Close stops every run still held, and removes the scenario's directory.
func (l *local) Close() error {
	for _, held := range l.abandoned {
		held.cancel()
		<-held.ended
	}
	return l.Disk.Close()
}
