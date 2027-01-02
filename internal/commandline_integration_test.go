// Integration level: this file reads the real source tree, so the default build omits it (see .golangci.yml).

//go:build integration

package internal_test

import (
	"slices"
	"testing"
)

// The command line was application code, which the host and clock rules judge,
// before it moved to the platform and to its inbound adapter, layers that may
// reach the host. Only the file that owns the process streams and signals does:
// the parser, the router, and every renderer stay off the host and the clock.
func TestRealTreeCommandLineStaysOffTheHost(t *testing.T) {
	t.Parallel()
	const streamsFile = "internal/platform/cli/app.go"
	commandLine := []string{"internal/platform/cli", "internal/adapters/cli"}
	judged := map[string]bool{}
	for _, file := range moduleSources(t) {
		if file.test || file.path == streamsFile || !slices.Contains(commandLine, file.dir) {
			continue
		}
		judged[file.dir] = true
		for _, ref := range file.imports {
			if hostPackage(ref.path) {
				t.Errorf("%s:%d imports %s, which reaches the host", file.path, ref.line, ref.path)
			}
		}
		for _, read := range file.clock {
			t.Errorf("%s:%d reads the clock through time.%s", file.path, read.line, read.name)
		}
	}
	// Positive control: both directories of the command line were read.
	for _, directory := range commandLine {
		if !judged[directory] {
			t.Errorf("control: the walk judged no file of %s", directory)
		}
	}
}
