package cli

import (
	repository "github.com/wahidyankf/rhino/internal/repository/domain"
)

// Outcome is everything one invocation produces.
type Outcome struct {
	ExitCode int
	Stdout   string
	Stderr   string
}

// Clean reports checked-and-clean.
func Clean(stdout string) Outcome { return Outcome{ExitCode: 0, Stdout: stdout} }

// The exit statuses the contract names for a run that never reached a verdict.
const (
	// ExitRefused is the status for an unusable invocation, root, or configuration.
	ExitRefused = 2
	// ExitNotExecutable is the status for a required child that was found and
	// could not be executed.
	ExitNotExecutable = 126
	// ExitNotFound is the status for a required child that was not found.
	ExitNotFound = 127
)

// Refused reports an unusable invocation. Never 1.
func Refused(stderr string) Outcome { return Outcome{ExitCode: ExitRefused, Stderr: stderr} }

// RefuseWith renders with the closed code for the requested format.
func RefuseWith(format Format, code repository.ErrorCode, message string) Outcome {
	return Refused(Body(format, code, message))
}
