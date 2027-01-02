package runtime

import (
	"errors"
)

// The static errors of the gate context. Each keeps the exact text that its callers print and match.
var (
	errCouldNotBeStarted               = errors.New("could not be started")
	errCouldNotBeStartedNo             = errors.New("could not be started: No such file or directory")
	errCouldNotCreateAtomicReplacement = errors.New("could not create atomic replacement")
	errCouldNotCreateIndexSnapshot     = errors.New("could not create index snapshot")
	errCouldNotCreatePullRequest       = errors.New("could not create pull-request snapshot")
	errCouldNotFlushAtomicReplacement  = errors.New("could not flush atomic replacement")
	errCouldNotInspect                 = errors.New("could not inspect")
	errCouldNotInspectSelectedIndex    = errors.New("could not inspect selected index path")
	errCouldNotRead                    = errors.New("could not read")
	errCouldNotReadSnapshot            = errors.New("could not read snapshot")
	errCouldNotReadSnapshotReplacement = errors.New("could not read snapshot replacement")
	errCouldNotReplaceWorkingTree      = errors.New("could not replace working-tree file")
	errCouldNotSetAtomicReplacement    = errors.New("could not set atomic replacement mode")
	errCouldNotSynchronizeDeleted      = errors.New("could not synchronize deleted")
	errCouldNotWriteAtomicReplacement  = errors.New("could not write atomic replacement")
	errDisappearedWhileItWasInspected  = errors.New("disappeared while it was inspected")
	errGitCommandFailedWithStatus      = errors.New("git command failed with status")
	errGitCouldNotStart                = errors.New("git could not start")
	errIsAbsentFromTheGit              = errors.New("is absent from the Git index")
	errSnapshotContainsAnEscapingPath  = errors.New("snapshot contains an escaping path")
	errSnapshotPathLeavesItsRoot       = errors.New("snapshot path leaves its root")
	errTheMutatorPathCannotBe          = errors.New("the mutator PATH cannot be represented safely")
	errWasEndedByASignal               = errors.New("was ended by a signal")
)
