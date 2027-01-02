// Package host implements the public-safety gate's ports on this machine: the
// file system, Git, grep, the scanner, and the tools that bootstrap it.
package host

import (
	"io"
	"os"
	"runtime"

	"github.com/wahidyankf/rhino/scripts/lib/publicsafety"
)

// New returns the gate's dependencies on this machine. Programs inherit the
// process environment and run in the working directory the file system holds.
func New(stdout, stderr io.Writer) publicsafety.Dependencies {
	return assemble(realSystem(), os.Getenv, stdout, stderr)
}

// assemble wires the adapters over one system.
func assemble(calls system, getenv func(string) string, stdout, stderr io.Writer) publicsafety.Dependencies {
	directory := &workingDirectory{path: ""}
	runner := processes{directory: directory, system: calls}
	git := Git{diagnostics: stderr, processes: runner}
	return publicsafety.Dependencies{
		Files:   Files{directory: directory, system: calls},
		Listing: git,
		History: git,
		Matcher: Grep{processes: runner},
		Scanner: Scanner{processes: runner},
		Tools:   Tools{stdout: stdout, stderr: stderr, processes: runner},
		Getenv:  getenv,
		Stdout:  stdout,
		Stderr:  stderr,
		System:  runtime.GOOS,
		Machine: runtime.GOARCH,
	}
}
