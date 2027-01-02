// Package cli adapts operating-system streams and signals to the application.
package cli

import (
	"context"
	"errors"
	"io"
	"os"
	"os/signal"
	"runtime"
	"slices"
	"syscall"

	"github.com/wahidyankf/rhino/internal/application"
	repository "github.com/wahidyankf/rhino/internal/repository/domain"
)

// SignalContext returns a context cancelled by interrupt or termination. Its
// cancellation cause names the signal, so the CLI boundary reports the status
// for the signal that ended the run. The caller owns the stop function and must
// defer it.
func SignalContext(parent context.Context) (context.Context, context.CancelFunc) {
	return signalContext(parent, osSignals{})
}

// signalSource delivers operating-system signals to a channel, and stops that
// delivery. The operating system is the production source; tests substitute one.
type signalSource interface {
	Notify(channel chan<- os.Signal, signals ...os.Signal)
	Stop(channel chan<- os.Signal)
}

// osSignals forwards to the operating system's signal delivery.
type osSignals struct{}

func (osSignals) Notify(channel chan<- os.Signal, signals ...os.Signal) {
	signal.Notify(channel, signals...)
}

func (osSignals) Stop(channel chan<- os.Signal) { signal.Stop(channel) }

// signalContext is SignalContext over an explicit signal source.
func signalContext(parent context.Context, source signalSource) (context.Context, context.CancelFunc) {
	ctx, cancel := context.WithCancelCause(parent)
	signals := make(chan os.Signal, 1)
	source.Notify(signals, os.Interrupt, syscall.SIGTERM)
	go func() {
		select {
		case received := <-signals:
			if sig, ok := received.(syscall.Signal); ok {
				cancel(signalCauseError(sig))
			} else {
				cancel(context.Canceled)
			}
		case <-ctx.Done():
		}
	}()
	return ctx, func() {
		source.Stop(signals)
		cancel(nil)
	}
}

// orDefault returns value, or fallback when value is the zero value.
func orDefault[T comparable](value, fallback T) T {
	var zero T
	if value == zero {
		return fallback
	}
	return value
}

// signalCauseError is the cancellation cause of a run ended by a signal.
type signalCauseError syscall.Signal

func (c signalCauseError) Error() string { return syscall.Signal(c).String() + " signal received" }

// Application wires one invocation to its streams.
type Application struct {
	Version string
	Commit  string
	Stdin   io.Reader
	Stdout  io.Writer
	Stderr  io.Writer
	// Launcher starts declared gate children; nil refuses dispatch honestly.
	Launcher application.Launcher
	// Environment holds the write boundary only init, backup, and restore
	// reach; nil fails those operations closed, never the reads.
	Environment application.EnvironmentStore
	// Toolchains holds the process boundary only toolchain validate and
	// applied provision reach; nil fails closed through the same findings
	// and refusals an unwired entry point reports.
	Toolchains application.ToolchainRunner
	// Adapters holds the write boundary only adapter generation reaches;
	// nil fails closed, never the reads validation performs.
	Adapters application.AdapterStore
	// Models holds the process boundary only adapter generation reaches;
	// nil resolves through fallbacks with warnings, the way an unwired
	// entry point reports.
	Models application.ModelResolver
	// Mutations holds the process and write boundary only gate dispatch of a
	// `type: mutation` gate reaches; nil fails every mutation closed.
	Mutations application.MutationRunner
	// Vault holds the provider boundary only env pull, push, and diff reach;
	// nil refuses those commands before any write.
	Vault application.SecretVault
	// VaultFiles holds the local write boundary only env pull reaches; nil
	// refuses a pull before any write.
	VaultFiles application.VaultFileStore
	// Repository opens the repository an invocation runs in: the process
	// working directory in production, which the composition root wires. nil
	// refuses every command with rhino.repository.unusable rather than reach
	// past this port to the file system.
	Repository func() (application.Tree, error)
}

// Run executes args and returns the process exit code.
func (app Application) Run(ctx context.Context) int {
	return app.RunArgs(ctx, os.Args[1:])
}

// The exit statuses the process boundary itself reports.
const (
	// interruptedExit is 128+SIGINT. It is the status for a run cancelled by a
	// context that names no signal.
	interruptedExit = 130
	// signalExitBase is added to a signal number to give the status of a run
	// that signal ended.
	signalExitBase = 128
	// closedPipeExit is the status a shell reports for SIGPIPE.
	closedPipeExit = 141
)

// cancelledExit is the status for a run a signal ended: 128 plus the signal
// number, so an interrupt is 130 and a termination is 143.
func cancelledExit(ctx context.Context) int {
	if cause, ok := errors.AsType[signalCauseError](context.Cause(ctx)); ok {
		return signalExitBase + int(cause)
	}
	return interruptedExit
}

// RunArgs executes explicit args and returns the process exit code. The caller
// passes a context; a nil context is a programming error, as in the standard library.
func (app Application) RunArgs(ctx context.Context, args []string) int {
	stdin := orDefault(app.Stdin, io.Reader(os.Stdin))
	stdout := orDefault(app.Stdout, io.Writer(os.Stdout))
	stderr := orDefault(app.Stderr, io.Writer(os.Stderr))
	if app.Version != "" {
		application.Version = app.Version
	}
	if app.Commit != "" {
		application.Commit = app.Commit
	}

	parsed, refusal := application.Parse(args)
	format := application.Text
	if refusal == nil && parsed.Run != nil {
		format = parsed.Run.Format
	}
	stdinText, unreadable := readInvocationStdin(parsed, refusal, stdin)
	if unreadable != "" {
		return emit(stdout, stderr, application.RefuseWith(format,
			repository.InputUnreadable, "standard input could not be read: "+unreadable))
	}

	open := app.Repository
	if open == nil {
		open = unwiredRepository
	}
	tree, err := open()
	if err != nil {
		return emit(stdout, stderr, application.RefuseWith(format,
			repository.RepositoryUnusable, err.Error()))
	}
	ports := application.VaultPorts{Vault: app.Vault, Files: app.VaultFiles}
	outcome := application.ExecuteWithVault(tree, args, stdinText, app.Launcher, app.Environment, app.Toolchains, app.Adapters, app.Models, app.Mutations, ports, runtime.GOOS)
	if ctx.Err() != nil {
		return cancelledExit(ctx)
	}
	return emit(stdout, stderr, outcome)
}

// readInvocationStdin reads standard input once, before the repository
// opens, when the parsed command reads push updates or a `-` file from it.
// A read that fails returns its reason.
func readInvocationStdin(parsed application.Parsed, refusal *application.RefusalError, stdin io.Reader) (*string, string) {
	if refusal != nil || parsed.Run == nil {
		return nil, ""
	}
	if !parsed.Run.PushUpdatesStdin && !hasStdinFile(parsed.Run.Files) {
		return nil, ""
	}
	text, err := io.ReadAll(stdin)
	if err != nil {
		return nil, err.Error()
	}
	value := string(text)
	return &value, ""
}

// errRepositoryUnwired is why an Application without a Repository refuses.
var errRepositoryUnwired = errors.New("no repository is wired in this invocation")

// unwiredRepository stands in for a nil Repository: it opens nothing.
//
//nolint:ireturn // It fills the Repository slot, whose type returns the Tree port.
func unwiredRepository() (application.Tree, error) {
	return nil, errRepositoryUnwired
}

func hasStdinFile(files []string) bool {
	return slices.Contains(files, "-")
}

// emit writes both streams and maps a closed reader to 141, the status a
// shell reports for SIGPIPE, rather than to a finding or a crash.
func emit(stdout, stderr io.Writer, outcome application.Outcome) int {
	if _, err := io.WriteString(stdout, outcome.Stdout); err != nil && isClosedPipe(err) {
		return closedPipeExit
	} else if err != nil {
		return application.ExitRefused
	}
	if _, err := io.WriteString(stderr, outcome.Stderr); err != nil && isClosedPipe(err) {
		return closedPipeExit
	} else if err != nil {
		return application.ExitRefused
	}
	return outcome.ExitCode
}

func isClosedPipe(err error) bool {
	return errors.Is(err, syscall.EPIPE)
}
