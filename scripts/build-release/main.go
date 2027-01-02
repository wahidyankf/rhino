// Package main builds the release archives and their checksums for one pinned commit:
//
//	go run ./scripts/build-release <version> <commit> <output-dir>
//
// It refuses a checkout that is not clean or whose HEAD is not that commit. It builds with the Go release that go.mod
// names, CGO disabled, and the identity stamped by the linker, and it writes each archive with the Go archiver under
// scripts/release-archive, built from the same checkout by the same Go release. So neither the build's time nor the
// host's tar and gzip reach the archive bytes. HUP, INT, or TERM stops the running program, removes the work
// directory, and ends the run with 128 plus the signal's number.
package main

import (
	"errors"
	"io"
	"os"
	"syscall"
)

// The statuses a run ends with when no program it started gave one.
const (
	statusFailed      = 1
	statusNotRunnable = 126
	statusNotFound    = 127
	signalStatusBase  = 128
)

func main() {
	os.Exit(execute(os.Args[1:], realSystem(), os.Stdout, os.Stderr))
}

// execute runs one release build on a host and returns its exit status.
func execute(arguments []string, host system, stdout, stderr io.Writer) int {
	signals := make(chan os.Signal, 1)
	host.notify(signals, syscall.SIGHUP, syscall.SIGINT, syscall.SIGTERM)
	defer host.stop(signals)

	build := &builder{host: host, signals: signals, received: 0, stdout: stdout, stderr: stderr}
	err := build.release(arguments)
	// A signal decides the status, whatever the step it stopped went on to report.
	if build.interrupted() {
		return signalStatusBase + int(build.received)
	}
	if err == nil {
		return 0
	}
	return build.report(err)
}

// report says why a run failed, unless the program that failed has already said it, and returns the run's status.
func (b *builder) report(err error) int {
	status, reason := statusFailed, "build-release: "+err.Error()
	var (
		refused refusalError
		child   childError
	)
	switch {
	case errors.As(err, &refused):
		reason = string(refused)
	case errors.As(err, &child):
		status = child.status
		if child.unstarted == nil {
			return status
		}
		reason = "build-release: " + child.unstarted.Error()
	}
	say(b.stderr, reason)
	return status
}

// say writes one line. The exit status carries the outcome, so a stream that refuses the line changes nothing.
func say(to io.Writer, line string) {
	if _, err := io.WriteString(to, line+"\n"); err != nil {
		return
	}
}
