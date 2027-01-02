// Package world holds what the test suites share: it runs one invocation through
// the routes the command serves, with the ports a test chooses.
package world

import (
	"runtime"
	"strings"

	"github.com/wahidyankf/rhino/internal/adapters/cli"
	platformcli "github.com/wahidyankf/rhino/internal/platform/cli"
	repositoryapp "github.com/wahidyankf/rhino/internal/repository/application"
)

// The release identity a run reports when the test names none: the one a build
// carries before a release stamps it.
const (
	developmentVersion = "v0.0.0-dev"
	commitLength       = 40
)

// Ports are the boundaries one invocation runs with. The zero value wires none
// of them, so every command that writes or starts a process fails closed.
type Ports = cli.Ports

// Execute runs one invocation against tree. A test that names no platform runs
// on the host's, and one that names no release identity gets this build's.
func Execute(tree repositoryapp.Tree, args []string, stdin *string, ports Ports) platformcli.Outcome {
	if ports.Platform == "" {
		ports.Platform = runtime.GOOS
	}
	if ports.Version == "" {
		ports.Version, ports.Commit = developmentVersion, strings.Repeat("0", commitLength)
	}
	return platformcli.Dispatch(tree, args, stdin, cli.Routes(ports))
}
