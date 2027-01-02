package cli

import (
	"context"
	"errors"
	"io"
	"os"
	"strings"
	"syscall"
	"testing"

	repositoryapp "github.com/wahidyankf/rhino/internal/repository/application"
)

// fakeSignals is a signalSource whose deliveries the test makes by hand.
type fakeSignals struct {
	channel chan<- os.Signal
	stopped bool
}

func (f *fakeSignals) Notify(channel chan<- os.Signal, _ ...os.Signal) { f.channel = channel }

func (f *fakeSignals) Stop(channel chan<- os.Signal) { f.stopped = channel == f.channel }

// otherSignal is an os.Signal that is not a syscall.Signal.
type otherSignal string

func (o otherSignal) Signal()        {}
func (o otherSignal) String() string { return string(o) }

func TestSignalContextCancelsWithTheDeliveredSignal(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		signal    os.Signal
		wantCause error
	}{
		{name: "interrupt", signal: syscall.SIGINT, wantCause: signalCauseError(syscall.SIGINT)},
		{name: "termination", signal: syscall.SIGTERM, wantCause: signalCauseError(syscall.SIGTERM)},
		{name: "other signal", signal: otherSignal("custom"), wantCause: context.Canceled},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			source := &fakeSignals{}
			ctx, stop := SignalContextFrom(context.Background(), source)
			source.channel <- test.signal
			<-ctx.Done()
			if cause := context.Cause(ctx); !errors.Is(cause, test.wantCause) {
				t.Fatalf("cause = %v, want %v", cause, test.wantCause)
			}
			stop()
			if !source.stopped || ctx.Err() == nil {
				t.Fatal("stop did not release the signal source and cancel the context")
			}
		})
	}
}

func TestSignalContextEndsWhenTheParentEnds(t *testing.T) {
	t.Parallel()

	source := &fakeSignals{}
	parent, cancelParent := context.WithCancel(context.Background())
	ctx, stop := SignalContextFrom(parent, source)
	cancelParent()
	<-ctx.Done()
	if cause := context.Cause(ctx); !errors.Is(cause, context.Canceled) {
		t.Fatalf("cause = %v, want the parent's cancellation", cause)
	}
	stop()
	if !source.stopped {
		t.Fatal("stop did not release the signal source")
	}
}

func TestOrDefaultKeepsTheCallersValueOrTheFallback(t *testing.T) {
	t.Parallel()

	var nilWriter io.Writer
	if got := orDefault(nilWriter, io.Discard); got != io.Discard {
		t.Fatalf("orDefault(nil) = %v, want the fallback", got)
	}
	if got := orDefault[io.Writer](io.Discard, os.Stdout); got != io.Discard {
		t.Fatalf("orDefault(value) = %v, want the value", got)
	}
}

// refusingTree is a repository that cannot be established.
//
//nolint:ireturn // It fills the Repository slot, whose type returns the Tree port.
func refusingTree() (repositoryapp.Tree, error) {
	return nil, errors.New("no repository here")
}

func TestRunArgsRefusesWhenTheRepositoryCannotBeEstablished(t *testing.T) {
	t.Parallel()

	var stdout, stderr strings.Builder
	app := Application{Stdout: &stdout, Stderr: &stderr, Repository: refusingTree}
	if code := app.RunArgs(context.Background(), []string{"version"}); code == 0 {
		t.Fatal("a run with no repository exited 0")
	}
	if !strings.Contains(stdout.String()+stderr.String(), "no repository here") {
		t.Fatalf("the refusal omitted the cause: stdout %q stderr %q", stdout.String(), stderr.String())
	}
}

func TestRunArgsRefusesWhenNoRepositoryIsWired(t *testing.T) {
	t.Parallel()

	var stdout, stderr strings.Builder
	app := Application{Stdout: &stdout, Stderr: &stderr}
	if code := app.RunArgs(context.Background(), []string{"version"}); code != 2 {
		t.Fatalf("a run with no repository wired exited %d, want 2", code)
	}
	if want := "rhino: no repository is wired in this invocation\n"; stderr.String() != want {
		t.Fatalf("stderr = %q, want %q", stderr.String(), want)
	}
	stderr.Reset()
	app.RunArgs(context.Background(), []string{"repo-config", "validate", "--output", "json"})
	if !strings.Contains(stderr.String(), `"code":"rhino.repository.unusable"`) {
		t.Fatalf("the JSON refusal omitted the code: %q", stderr.String())
	}
}

// unreadable is a standard input whose every read fails.
type unreadable struct{}

func (unreadable) Read([]byte) (int, error) { return 0, errInjected }

var errInjected = errors.New("injected read failure")

func TestRunArgsRefusesAnUnreadableStandardInput(t *testing.T) {
	t.Parallel()

	var stdout, stderr strings.Builder
	app := Application{Stdin: unreadable{}, Stdout: &stdout, Stderr: &stderr, Repository: refusingTree}
	code := app.RunArgs(context.Background(), []string{"gate", "run", "--surface", "pre-push", "--push-updates-stdin"})
	if code == 0 || !strings.Contains(stdout.String()+stderr.String(), "standard input could not be read") {
		t.Fatalf("exit %d, stdout %q, stderr %q; want an unreadable-input refusal", code, stdout.String(), stderr.String())
	}
	fileCode := app.RunArgs(context.Background(), []string{"md", "mermaid", "validate", "--file", "-"})
	if fileCode == 0 || !strings.Contains(stdout.String()+stderr.String(), "standard input could not be read") {
		t.Fatalf("--file - exit %d; want an unreadable-input refusal", fileCode)
	}
}

func TestRunArgsReadsStandardInputBeforeTheRepository(t *testing.T) {
	t.Parallel()

	var stdout, stderr strings.Builder
	app := Application{
		Stdin:      strings.NewReader("ref\n"),
		Stdout:     &stdout,
		Stderr:     &stderr,
		Repository: refusingTree,
	}
	code := app.RunArgs(context.Background(), []string{"gate", "run", "--surface", "pre-push", "--push-updates-stdin"})
	if code == 0 || strings.Contains(stdout.String()+stderr.String(), "could not be read") {
		t.Fatalf("exit %d with output %q %q; want the repository refusal after a clean read", code, stdout.String(), stderr.String())
	}
}

func TestRunArgsUsesTheProcessStreamsWhenNoneAreGiven(t *testing.T) {
	t.Parallel()

	code := Application{Repository: refusingTree}.RunArgs(context.Background(), []string{"version"})
	if code == 0 {
		t.Fatal("a run with no repository and no stream exited 0")
	}
}

// rootlessTree stands for a repository that no route of these tests reads.
//
//nolint:ireturn // It fills the Repository slot, whose type returns the Tree port.
func rootlessTree() (repositoryapp.Tree, error) { return struct{ repositoryapp.Tree }{}, nil }

func TestVersionRouteReportsTheIdentityItWasGiven(t *testing.T) {
	t.Parallel()

	routes := Routes{"version": VersionRoute("v9.9.9", "abc1234")}
	var text, document strings.Builder
	app := Application{Stdout: &text, Stderr: io.Discard, Repository: rootlessTree, Routes: routes}
	if code := app.RunArgs(context.Background(), []string{"version"}); code != 0 || text.String() != "v9.9.9\n" {
		t.Fatalf("version exited %d with %q", code, text.String())
	}
	app.Stdout = &document
	app.RunArgs(context.Background(), []string{"version", "--json"})
	if want := "{\"schemaVersion\":1,\"version\":\"v9.9.9\",\"commit\":\"abc1234\"}\n"; document.String() != want {
		t.Fatalf("version --json = %q, want %q", document.String(), want)
	}
}

func TestDispatchPanicsOnACommandNoRouteRuns(t *testing.T) {
	t.Parallel()

	var recovered any
	func() {
		defer func() { recovered = recover() }()
		Dispatch(nil, []string{"version"}, nil, Routes{})
	}()
	if recovered != "unrouted command category `version`" {
		t.Fatalf("recovered %v, want the unrouted command", recovered)
	}
}

func TestRunRunsWithTheProcessArguments(t *testing.T) {
	t.Parallel()

	app := Application{Stdout: io.Discard, Stderr: io.Discard, Repository: refusingTree}
	if got, want := app.Run(context.Background()), app.RunArgs(context.Background(), os.Args[1:]); got != want {
		t.Fatalf("Run = %d, RunArgs(os.Args) = %d", got, want)
	}
}

// failingWriter fails every write with err.
type failingWriter struct{ err error }

func (f failingWriter) Write([]byte) (int, error) { return 0, f.err }

func TestEmitMapsWriteFailuresToTheirStatuses(t *testing.T) {
	t.Parallel()

	outcome := Outcome{ExitCode: 0, Stdout: "out\n", Stderr: "err\n"}
	tests := []struct {
		name   string
		stdout io.Writer
		stderr io.Writer
		want   int
	}{
		{name: "all written", stdout: io.Discard, stderr: io.Discard, want: 0},
		{name: "stdout closed", stdout: failingWriter{syscall.EPIPE}, stderr: io.Discard, want: 141},
		{name: "stdout broken", stdout: failingWriter{errInjected}, stderr: io.Discard, want: 2},
		{name: "stderr closed", stdout: io.Discard, stderr: failingWriter{syscall.EPIPE}, want: 141},
		{name: "stderr broken", stdout: io.Discard, stderr: failingWriter{errInjected}, want: 2},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			if got := emit(test.stdout, test.stderr, outcome); got != test.want {
				t.Fatalf("emit = %d, want %d", got, test.want)
			}
		})
	}
}
