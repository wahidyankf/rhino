package runtime

import (
	"errors"
)

// The static errors of the host, used by more than one adapter. Each keeps the exact text that its callers print and match.
var (
	errCrossesASymbolicLink             = errors.New("crosses a symbolic link")
	errGitReturnedAMalformedRaw         = errors.New("git returned a malformed raw path header")
	errGitUtf8RawPathname               = errors.New("git returned a non-UTF-8 raw pathname")
	errGitReturnedARawRecord            = errors.New("git returned a raw record without a pathname")
	errGitReturnedATruncatedRaw         = errors.New("git returned a truncated raw path record")
	errGitReturnedAnEmptyRaw            = errors.New("git returned an empty raw path header")
	errGitReturnedAnEscapingChanged     = errors.New("git returned an escaping changed path")
	errGitReturnedAnUnsafeRepository    = errors.New("git returned an unsafe repository path")
	errGitRawFileMode                   = errors.New("git returned an unsupported raw file mode")
	errGitRawChangeStatus               = errors.New("git returned an unsupported raw change status")
	errGitReturnedInconsistentRawStatus = errors.New("git returned inconsistent raw status and file modes")
	errGitReturnedMalformedRawObject    = errors.New("git returned malformed raw object IDs")
	errIsNotARegularNon                 = errors.New("is not a regular non-link file")
	errTheRepositoryRootIsNot           = errors.New("the repository root is not a non-link directory")
)
