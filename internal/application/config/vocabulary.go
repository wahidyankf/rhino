package config

import repository "github.com/wahidyankf/rhino/internal/repository/domain"

// The closed lifecycle surfaces, in the oracle's order.
const (
	SurfacePreCommit   = repository.SurfacePreCommit
	SurfaceCommitMsg   = repository.SurfaceCommitMsg
	SurfacePrePush     = repository.SurfacePrePush
	SurfacePullRequest = repository.SurfacePullRequest
	SurfaceMain        = repository.SurfaceMain
	SurfaceScheduled   = repository.SurfaceScheduled
	SurfaceManual      = repository.SurfaceManual
)

// The gate input kinds, and the generic sources that supply them.
const (
	InputFiles           = "files"
	InputRegularFiles    = "regular-files"
	InputCommitMessage   = "commit-message"
	InputCommitRange     = "commit-range"
	InputRepositoryState = "repository-state"

	SourceGitIndex        = "git-index"
	SourceHookMessageFile = "hook-message-file"
	SourcePushUpdates     = "push-updates"
	SourceExplicitRange   = "explicit-range"
	SourceCheckout        = "checkout"
)

// GateKindMutation is the kind of a gate whose child rewrites files.
const GateKindMutation = "mutation"

// The mapping keys more than one decoder reads.
const (
	keyName      = "name"
	keyWhenToUse = "when_to_use"
	keyPath      = "path"
)
