package runtime

import (
	"errors"
)

// The static errors of the inspected tree and those more than one context returns. Each keeps the exact text that its
// callers print and match.
var (
	errCouldNotReadChangedFiles     = errors.New("could not read changed files for the declared range")
	errCouldNotReadCommitMessages   = errors.New("could not read commit messages for the declared range")
	errReadIndexedRegularFiles      = errors.New("could not read regular files from the Git index")
	errReadRangeRegularFiles        = errors.New("could not read regular files for the declared Git range")
	errCouldNotReadThe              = errors.New("could not read the")
	errCouldNotReadTheGit           = errors.New("could not read the Git index")
	errCouldNotResolveTheDeclared   = errors.New("could not resolve the declared fallback ref")
	errGitRefusedTheDeclaredChanged = errors.New("git refused the declared changed-file range")
	errGitRefusedTheDeclaredCommit  = errors.New("git refused the declared commit-message range")
	errGitRefusedTheDeclaredRegular = errors.New("git refused the declared regular-file range")
	errGitRefusedTheIndexQuery      = errors.New("git refused the index query with status")
	errGitRefusedTheRegularFile     = errors.New("git refused the regular-file index query with status")
	errGitUtf8ChangedPath           = errors.New("git returned a non-UTF-8 changed path")
	errGitUtf8FallbackCommit        = errors.New("git returned a non-UTF-8 fallback commit")
	errGitReturnedAnInvalidFallback = errors.New("git returned an invalid fallback commit")
	errGitReturnedNonUtf8           = errors.New("git returned non-UTF-8 commit-message text")
	errNameQueryWithStatus          = errors.New("name query with status")
	errNamesFromGitContainA         = errors.New("names from Git contain a non-UTF-8 path")
	errNamesFromGitReturnAn         = errors.New("names from Git return an escaping path")
	errNamesNothingUsable           = errors.New("names nothing usable")
	errRootNamesNothing             = errors.New("`--root` names nothing")
	errTheDeclaredFallbackRefDoes   = errors.New("the declared fallback ref does not resolve to a commit")
	errTheDeclaredFallbackRefIs     = errors.New("the declared fallback ref is invalid")
	errTheGitIndexContainsA         = errors.New("the Git index contains a non-UTF-8 path")
	errTheGitIndexReturnedAn        = errors.New("the Git index returned an escaping path")
)
