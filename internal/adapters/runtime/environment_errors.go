package runtime

import (
	"errors"
)

// The static errors of the environment context. Each keeps the exact text that its callers print and match.
var (
	errAlreadyExists                     = errors.New("already exists")
	errCannotClose                       = errors.New("cannot close")
	errCannotCreateEnvironmentParent     = errors.New("cannot create environment parent")
	errCannotCreateEnvironmentStage      = errors.New("cannot create environment stage")
	errCannotCreateTheParentOf           = errors.New("cannot create the parent of")
	errCannotInspectEnvironmentRoot      = errors.New("cannot inspect environment root")
	errCannotInstall                     = errors.New("cannot install")
	errCannotInstallEnvironmentTarget    = errors.New("cannot install environment target")
	errCannotOpen                        = errors.New("cannot open")
	errCannotPrepareEnvironmentRollback  = errors.New("cannot prepare environment rollback")
	errCannotPreserveEnvironmentTarget   = errors.New("cannot preserve environment target")
	errCannotRestoreEnvironmentTarget    = errors.New("cannot restore environment target")
	errCannotSetTheModeOf                = errors.New("cannot set the mode of")
	errCannotStage                       = errors.New("cannot stage")
	errCannotStageEnvironmentRestore     = errors.New("cannot stage environment restore")
	errCannotStageEnvironmentTarget      = errors.New("cannot stage environment target")
	errCannotStageEnvironmentTransaction = errors.New("cannot stage environment transaction")
	errCannotSync                        = errors.New("cannot sync")
	errCannotSyncEnvironmentStage        = errors.New("cannot sync environment stage")
	errCannotWrite                       = errors.New("cannot write")
	errCannotWriteEnvironmentStage       = errors.New("cannot write environment stage")
	errDuplicateEnvironmentTarget        = errors.New("duplicate environment target")
	errEnvironmentTarget                 = errors.New("environment target")
	errInvalidEnvironmentTarget          = errors.New("invalid environment target")
	errInvalidTarget                     = errors.New("invalid target")
	errIsADirectory                      = errors.New("is a directory")
	errTrailingContentAfterTheJSON       = errors.New("trailing content after the JSON value")
)
