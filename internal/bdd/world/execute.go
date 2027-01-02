// Package world holds what the test suites share: it runs one invocation through
// the routes the command serves, with the ports a test chooses.
package world

import (
	"runtime"

	"github.com/wahidyankf/rhino/internal/adapters/cli"
	"github.com/wahidyankf/rhino/internal/application"
	platformcli "github.com/wahidyankf/rhino/internal/platform/cli"
	repositoryapp "github.com/wahidyankf/rhino/internal/repository/application"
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
		ports.Version, ports.Commit = application.Version, application.Commit
	}
	return platformcli.Dispatch(tree, args, stdin, cli.Routes(ports))
}
