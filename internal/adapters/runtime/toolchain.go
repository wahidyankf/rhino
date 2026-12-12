package runtime

import (
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/wahidyankf/rhino/internal/application"
)

// maxToolchainOutput caps one declared child's captured output, the way the
// oracle bounds it: a child that exceeds the bound yields no output at all.
const maxToolchainOutput = 64 * 1024

// DiskToolchainRunner starts declared toolchain probes and provision vectors
// as operating-system processes. Only toolchain validate and applied
// provision use it; tree validators never do.
//
// The child is started directly, never through a shell: a declared value
// holding a space or a metacharacter stays one argument. Standard input and
// diagnostics are discarded, and output past the bound, past the timeout, or
// outside text yields no output at all, only a reason.
type DiskToolchainRunner struct{}

// Run starts one declared vector and reports its status.
func (DiskToolchainRunner) Run(launch application.ToolchainLaunch) (application.ToolchainResult, error) {
	if strings.TrimSpace(launch.Executable) == "" || strings.HasPrefix(launch.Executable, "-") {
		return application.ToolchainResult{}, errTheDeclaredExecutableIsInvalid
	}
	command := hostCommands.Command(launch.Executable, launch.Arguments...)
	command.Stdin = nil
	command.Stderr = nil
	// Wait owns the copy from the child's output into the capture, so reaping
	// the child can never close a pipe under a reader. A grandchild that keeps
	// the output open gets one second after the child is reaped.
	command.WaitDelay = time.Second
	captured := boundedCapture{limit: maxToolchainOutput}
	command.Stdout = &captured
	if err := hostCommands.Start(command); err != nil {
		err = fmt.Errorf("could not start declared toolchain: %w", err)
		if status := startStatus(err); status != 0 {
			return application.ToolchainResult{}, &application.ChildStartError{Status: status, Err: err}
		}
		return application.ToolchainResult{}, err
	}
	// The wait error is discarded on purpose: the exit below is read from the
	// reaped process state, which reports a signal death and a nonzero status
	// alike. Only the reap is signalled.
	waited := make(chan struct{}, 1)
	go func() { _ = command.Wait(); waited <- struct{}{} }() //nolint:errcheck // The exit is read from the reaped process state.
	var timeout <-chan time.Time
	if launch.TimeoutSeconds != nil {
		//nolint:gosec // A timeout is seconds a person declares; only one beyond 292 years could wrap.
		timer := time.NewTimer(time.Duration(*launch.TimeoutSeconds) * time.Second)
		defer timer.Stop()
		timeout = timer.C
	}
	select {
	case <-timeout:
		if err := killFailure(command.Process.Kill()); err != nil {
			// A child that still runs cannot be reaped here, so the failure is
			// reported without waiting for it.
			return application.ToolchainResult{}, errors.Join(errTheDeclaredToolchainExceededIts, err)
		}
		// The timeout is the reported failure, so only the reap is awaited.
		<-waited
		return application.ToolchainResult{}, errTheDeclaredToolchainExceededIts
	case <-waited:
		return finishToolchain(command, &captured)
	}
}

func finishToolchain(command *exec.Cmd, captured *boundedCapture) (application.ToolchainResult, error) {
	if captured.total > maxToolchainOutput {
		return application.ToolchainResult{}, errTheDeclaredToolchainEmittedToo
	}
	state := command.ProcessState
	if state == nil || state.ExitCode() == -1 {
		return application.ToolchainResult{}, errTheDeclaredToolchainEndedBy
	}
	if !utf8.Valid(captured.kept) {
		return application.ToolchainResult{}, errTheDeclaredToolchainEmittedNon
	}
	return application.ToolchainResult{Code: state.ExitCode(), Stdout: string(captured.kept)}, nil
}
