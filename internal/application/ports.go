// The ports and values the use cases and their callers share.

package application

import (
	"github.com/wahidyankf/rhino/internal/application/config"
	repositoryapp "github.com/wahidyankf/rhino/internal/repository/application"
	repository "github.com/wahidyankf/rhino/internal/repository/domain"
)

// Version identity, stamped at release time via ldflags.
//
//nolint:gochecknoglobals // The release build stamps these with -ldflags -X, which needs package variables.
var (
	Version = "v0.0.0-dev"
	Commit  = "0000000000000000000000000000000000000000"
)

// The types below are the repository kernel's, under the names this package's code uses.
type (
	// ReadError is why one file could not be read.
	ReadError = repositoryapp.ReadError
	// Tree is the read-only repository the use cases need.
	Tree = repositoryapp.Tree
	// TreeLink is one filesystem link of a tree.
	TreeLink = repository.TreeLink
)

// The three places a link's target can lie.
const (
	LinkWithin     = repository.LinkWithin
	LinkOutside    = repository.LinkOutside
	LinkUnresolved = repository.LinkUnresolved
)

// GateLaunch is what one gate child is asked to do: the declared vector,
// the repository root it runs in, the surface that selected it, the update
// records a push surface hands its children, and the projected
// environment. It mirrors the oracle's Launch: surface, stdin, and
// environment travel with the vector instead of being inherited by
// accident.
type GateLaunch struct {
	Argv        []string
	Directory   string
	Surface     string
	Stdin       *string
	Environment map[string]string
}

// Launcher starts one declared gate child. The process entry point supplies
// the operating-system launcher; tests supply a recorder.
type Launcher interface {
	Launch(launch GateLaunch) Launched
}

// Launched is what one child run produced.
type Launched struct {
	Code          int
	NotFound      bool
	NotExecutable bool
	Refused       string
}

// Surfaces returns the closed lifecycle surface set.
func Surfaces() []string {
	return []string{config.SurfacePreCommit, config.SurfaceCommitMsg, config.SurfacePrePush, config.SurfacePullRequest, config.SurfaceMain, config.SurfaceScheduled, config.SurfaceManual}
}
