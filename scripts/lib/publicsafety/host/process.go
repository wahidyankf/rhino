package host

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strconv"
	"time"
)

const (
	// notStarted is the status of a program that could not be started.
	notStarted = 126
	// pipeGrace bounds the wait for a stopped program's output to close.
	pipeGrace = 5 * time.Second
)

// invocation is one run of a program. A nil stream is discarded, and no input
// is an empty one.
type invocation struct {
	program   string
	arguments []string
	input     string
	output    io.Writer
	errors    io.Writer
	// environment adds variables to the inherited environment.
	environment []string
}

// processes runs programs in the working directory.
type processes struct {
	directory *workingDirectory
	system    system
}

// exitStatus is the error a finished program returns.
type exitStatus interface {
	error
	ExitCode() int
}

// run runs one program to its end and returns its exit status. Cancelling ctx
// stops the program. A program that did not exit normally has a status that no
// caller accepts.
func (p processes) run(ctx context.Context, asked invocation) int {
	child := p.system.newCommand(ctx, asked.program, asked.arguments...)
	child.Dir = p.directory.path
	child.Stdin = bytes.NewBufferString(asked.input)
	child.Stdout = asked.output
	child.Stderr = asked.errors
	child.WaitDelay = pipeGrace
	if len(asked.environment) > 0 {
		child.Env = append(child.Environ(), asked.environment...)
	}
	err := p.system.run(child)
	if err == nil {
		return 0
	}
	var finished exitStatus
	if errors.As(err, &finished) && finished.ExitCode() > 0 {
		return finished.ExitCode()
	}
	return notStarted
}

// failure is a program that did not exit with status zero.
type failure struct {
	program string
	status  int
}

// Error names the program and its status, and no argument.
func (f failure) Error() string {
	return f.program + " exited " + strconv.Itoa(f.status)
}

// capture runs one program and returns its standard output.
func (p processes) capture(ctx context.Context, diagnostics io.Writer, program string, arguments ...string) ([]byte, error) {
	var output bytes.Buffer
	status := p.run(ctx, invocation{
		program: program, arguments: arguments, input: "", output: &output, errors: diagnostics, environment: nil,
	})
	if status != 0 {
		return nil, failure{program: program, status: status}
	}
	return output.Bytes(), nil
}
