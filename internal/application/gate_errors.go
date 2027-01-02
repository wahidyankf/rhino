package application

import (
	"errors"
)

// The static errors of the gate context. Each keeps the exact text that its callers print and match.
var (
	errAGroupedMutationMayRun         = errors.New("a grouped mutation may run only at pre-commit or pull-request")
	errNoIndexMutationBoundary        = errors.New("this entry point has no index mutation boundary")
	errNoReplayBoundary               = errors.New("this entry point has no disposable pull-request replay boundary")
	errThisTreeHasNoChanged           = errors.New("this tree has no changed-file range boundary")
	errThisTreeHasNoCommit            = errors.New("this tree has no commit-message range boundary")
	errNoIndexSnapshotBoundary        = errors.New("this tree has no Git index snapshot boundary")
	errNoRefResolutionBoundary        = errors.New("this tree has no Git ref-resolution boundary")
	errNoRegularIndexSnapshotBoundary = errors.New("this tree has no regular-file Git index snapshot boundary")
	errNoRegularRangeBoundary         = errors.New("this tree has no regular-file changed-file range boundary")
)
