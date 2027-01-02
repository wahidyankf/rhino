package publicsafety_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/wahidyankf/rhino/tests/bdd/publicsafety"
)

// The fake tools stand in for the download, the archive, and its digest, so no
// run reaches the network. Each answers only the call the program makes, and
// hands every other call to the real tool. The key tools only record that they
// were run.
func fakeTools() map[string]string {
	digest := `name=${0##*/}
last=""
for argument; do last=$argument; done
case $last in
*/trufflehog.tar.gz) printf '%s  %s\n' "$FAKE_DIGEST" "$last"; exit 0 ;;
esac
exec env PATH="$FAKE_ORIG_PATH" "$name" "$@"
`
	sentinel := `printf 'attempt\n' >>"$FAKE_STATE/keys"
exit 99
`
	return map[string]string{
		"curl": `printf 'download\n' >>"$FAKE_STATE/downloads"
out=""
while [[ $# -gt 0 ]]; do
	if [[ $1 == -o ]]; then out=${2:-}; shift; fi
	shift
done
[[ -n $out ]] || exit 2
printf 'not a real archive\n' >"$out"
`,
		"tar": `if [[ $1 != -xzf || $3 != -C || $5 != trufflehog ]]; then
	exec env PATH="$FAKE_ORIG_PATH" tar "$@"
fi
case ${FAKE_FAULT:-} in
tar-fail) printf 'partial' >"$4/trufflehog"; exit 1 ;;
dangling) ln -s "$FAKE_STATE/absent" "$4/trufflehog"; exit 0 ;;
esac
cp "$FAKE_STUB" "$4/trufflehog" || exit 1
[[ -n ${FAKE_HOLD:-} ]] || exit 0
printf 'extracted\n' >"$FAKE_HOLD.extracted"
# Held here until released, or until the run that started this one is gone.
for ((i = 0; i < 600; i++)); do
	[[ -e $FAKE_HOLD.release ]] && exit 0
	kill -0 "$PPID" 2>/dev/null || exit 1
	sleep 0.1
done
exit 1
`,
		"shasum":     digest,
		"sha256sum":  digest,
		"openssl":    sentinel,
		"ssh-keygen": sentinel,
	}
}

const (
	fakeBin   = "fake-bin"
	fakeState = "fake-state"
)

// built is the end-to-end level's driver.
type built struct {
	*publicsafety.Disk

	fault string
	holds int
	runs  []*process
}

func openBuilt() (*built, error) {
	disk, err := publicsafety.NewDisk()
	if err != nil {
		return nil, err
	}
	for name, body := range fakeTools() {
		path := fakeBin + "/" + name
		if err := disk.Write(path, "#!/usr/bin/env bash\n"+body); err != nil {
			return nil, err
		}
		if err := os.Chmod(disk.Path(path), 0o755); err != nil {
			return nil, err
		}
	}
	if err := disk.Write(fakeState+"/README", "the fake tools record here\n"); err != nil {
		return nil, err
	}
	return &built{Disk: disk, fault: "", holds: 0, runs: nil}, nil
}

// process is one started run of the built program.
type process struct {
	command *exec.Cmd
	stdout  bytes.Buffer
	stderr  bytes.Buffer
	ended   chan struct{}
	release string
	owner   *built
}

// start runs the built program for a call, with extra variables.
func (b *built) start(ctx context.Context, call publicsafety.Call, extra map[string]string) (*process, error) {
	stub, err := b.Scanner(publicsafety.ScannerNormal)
	if err != nil {
		return nil, err
	}
	values := b.Environment(call)
	digest := publicsafety.ApprovedDigest(b.Platform())
	if b.fault == publicsafety.FaultDigest {
		digest = strings.Repeat("0", 64)
	}
	maps.Copy(values, map[string]string{
		"FAKE_STATE": b.Path(fakeState), "FAKE_STUB": stub, "FAKE_DIGEST": digest, "FAKE_FAULT": b.fault,
		"FAKE_ORIG_PATH": values["PATH"], "PATH": b.Path(fakeBin) + string(os.PathListSeparator) + values["PATH"],
		"GIT_CONFIG_GLOBAL": os.DevNull, "GIT_CONFIG_NOSYSTEM": "1",
	})
	maps.Copy(values, extra)
	run := &process{command: nil, ended: make(chan struct{}), release: "", owner: b}
	run.command = exec.CommandContext(ctx, programName, b.Arguments(call)...)
	run.command.Dir = b.Path(call.Directory)
	run.command.Env = publicsafety.List(values)
	run.command.Stdout = &run.stdout
	run.command.Stderr = &run.stderr
	run.command.WaitDelay = 10 * time.Second
	if err := run.command.Start(); err != nil {
		return nil, fmt.Errorf("start the program: %w", err)
	}
	go func() {
		// The exit status is read from the process state.
		if err := run.command.Wait(); err != nil {
			run.stderr.WriteString("")
		}
		close(run.ended)
	}()
	b.runs = append(b.runs, run)
	return run, nil
}

// runDeadline bounds one run of the built program.
const runDeadline = time.Minute

// finish waits for the run and returns how it ended.
func (p *process) finish() (publicsafety.Result, error) {
	select {
	case <-p.ended:
	case <-time.After(runDeadline):
		return publicsafety.Result{}, errors.Join(errors.New("the run did not end in time"), p.kill())
	}
	return publicsafety.Result{
		Status: p.command.ProcessState.ExitCode(), Stdout: p.stdout.String(), Stderr: p.stderr.String(),
	}, nil
}

// release lets a held run finish.
func (p *process) letGo() (publicsafety.Result, error) {
	if err := p.owner.Write(p.release, "release\n"); err != nil {
		return publicsafety.Result{}, err
	}
	return p.finish()
}

// kill ends the run at once, so that it cleans up nothing.
func (p *process) kill() error {
	if err := p.command.Process.Kill(); err != nil && !errors.Is(err, os.ErrProcessDone) {
		return err
	}
	<-p.ended
	return nil
}

// terminate sends the termination signal.
func (p *process) terminate() (publicsafety.Result, error) {
	if err := p.command.Process.Signal(syscall.SIGTERM); err != nil {
		return publicsafety.Result{}, err
	}
	return p.finish()
}

// Run runs the program once.
func (b *built) Run(call publicsafety.Call) (publicsafety.Result, error) {
	run, err := b.start(context.Background(), call, nil)
	if err != nil {
		return publicsafety.Result{}, err
	}
	return run.finish()
}

// Hold starts a run and returns once it has extracted the scanner.
func (b *built) Hold(call publicsafety.Call) (publicsafety.Held, error) {
	b.holds++
	marker := fakeState + "/hold-" + strconv.Itoa(b.holds)
	run, err := b.start(context.Background(), call, map[string]string{"FAKE_HOLD": b.Path(marker)})
	if err != nil {
		return publicsafety.Held{}, err
	}
	run.release = marker + ".release"
	held := publicsafety.Held{Release: run.letGo, Kill: run.kill, Terminate: run.terminate}
	return held, b.WaitFor(marker+".extracted", run.ended)
}

// Race holds one run, lets a second complete and publish, and releases the
// first, which then finds the winner's entry.
func (b *built) Race(call publicsafety.Call) (publicsafety.Result, publicsafety.Result, error) {
	held, err := b.Hold(call)
	if err != nil {
		return publicsafety.Result{}, publicsafety.Result{}, err
	}
	winner, err := b.Run(call)
	if err != nil {
		return publicsafety.Result{}, winner, err
	}
	loser, err := held.Release()
	return loser, winner, err
}

// Fault makes later runs meet a fault.
func (b *built) Fault(kind string) { b.fault = kind }

// lines counts the lines of a file the fake tools record in.
func (b *built) lines(name string) (int, error) {
	files, err := b.Tree(fakeState + "/" + name)
	if err != nil {
		return 0, err
	}
	return strings.Count(files["."], "\n"), nil
}

// Downloads counts the downloads started so far.
func (b *built) Downloads() (int, error) { return b.lines("downloads") }

// KeyAttempts counts the runs of a key tool.
func (b *built) KeyAttempts() (int, error) { return b.lines("keys") }

// Interrupt terminates a run while its scanner is running.
func (b *built) Interrupt(call publicsafety.Call) (publicsafety.Result, error) {
	program, err := b.Scanner(publicsafety.ScannerWait)
	if err != nil {
		return publicsafety.Result{}, err
	}
	call.Environment["PUBLIC_SAFETY_SCANNER"] = program
	run, err := b.start(context.Background(), call, nil)
	if err != nil {
		return publicsafety.Result{}, err
	}
	if waited := b.WaitFor(publicsafety.WaitingScanner, run.ended); waited != nil {
		return publicsafety.Result{}, waited
	}
	result, err := run.terminate()
	if err != nil {
		return result, err
	}
	content, err := os.ReadFile(b.Path(publicsafety.WaitingScanner))
	if err != nil {
		return result, err
	}
	scanner, err := strconv.Atoi(strings.TrimSpace(string(content)))
	if err != nil {
		return result, err
	}
	if syscall.Kill(scanner, 0) == nil {
		return result, errors.New("the interrupted scanner survived")
	}
	return result, nil
}

// Wiring checks the repository's own declaration.
func (b *built) Wiring() error { return publicsafety.CheckWiring(publicsafety.RepositoryFile) }

// Close stops every run still going, and removes the scenario's directory.
func (b *built) Close() error {
	var failed error
	for _, run := range b.runs {
		failed = errors.Join(failed, run.kill())
	}
	return errors.Join(failed, b.Disk.Close())
}
