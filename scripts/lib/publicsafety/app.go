package publicsafety

import (
	"context"
	"io"
	"strings"
)

// The exit statuses of the gate.
const (
	statusClean     = 0
	statusBlocked   = 1
	statusScanError = 2
)

// The two modes the thin shell wrappers name.
const (
	modeScreen = "leaf"
	modeGate   = "gate"
)

// modeArguments is how many arguments name a mode and its directory.
const modeArguments = 2

// scanError is a scan that cannot be trusted. Its text names what could not be
// trusted, never a value.
type scanError string

// Error returns the reason.
func (e scanError) Error() string { return string(e) }

// The refusals that any part of the gate can state.
const (
	errInterrupted scanError = "interrupted before the scan completed"
	errUnknownMode scanError = "unrecognized mode"
)

// Main runs one mode of the gate and returns its exit status. The arguments are
// the mode, the directory that holds the wrappers and the shape set, and then
// the screen's own arguments.
func Main(ctx context.Context, arguments []string, dependencies Dependencies) int {
	if len(arguments) < modeArguments {
		return refuse(dependencies, errUnknownMode)
	}
	mode, home := arguments[0], arguments[1]
	switch mode {
	case modeScreen:
		return screen(ctx, dependencies, home, arguments[2:])
	case modeGate:
		return gate(ctx, dependencies, home)
	default:
		return refuse(dependencies, errUnknownMode)
	}
}

// refuse reports a scan error. The status stands even when the line cannot be
// written.
func refuse(dependencies Dependencies, reason error) int {
	say(dependencies.Stderr, "[public-safety] blocked scan-error "+reason.Error())
	return statusScanError
}

// say writes each line and reports whether all of them were written.
func say(to io.Writer, lines ...string) bool {
	_, err := io.WriteString(to, strings.Join(lines, "\n")+"\n")
	return err == nil
}

// temporaryRoot is where the working directories go.
func temporaryRoot(dependencies Dependencies) string {
	if directory := dependencies.Getenv("TMPDIR"); directory != "" {
		return directory
	}
	return "/tmp"
}
