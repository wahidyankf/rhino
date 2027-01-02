package application

import (
	"errors"
)

// The static errors of the environment context. Each keeps the exact text that its callers print and match.
var (
	errAllowlistsRequireUniqueExactRule         = errors.New("allowlists require unique exact rule, path, key, reason, owner, and ISO expiry")
	errContractKeysMustBeUnique                 = errors.New("contract keys must be unique valid environment names")
	errContractPathsMustBeExact                 = errors.New("contract paths must be exact repository-relative files")
	errDetectorSourcePathsMustBe                = errors.New("detector source paths must be exact and unique per language")
	errEachDetectorRequiresOneOr                = errors.New("each detector requires one or more exact source paths")
	errEnvironmentAllowlistsNamesNoAllowlists   = errors.New("environment.allowlists names no allowlists")
	errEnvironmentAllowlistsNamesNoRule         = errors.New("environment.allowlists names no rule, path, key, reason, owner, and expiry")
	errEnvironmentAllowlistsNamesUnknownKey     = errors.New("environment.allowlists names unknown key")
	errEnvironmentContractsNamesNoContracts     = errors.New("environment.contracts names no contracts")
	errEnvironmentContractsNamesNoPath          = errors.New("environment.contracts names no path")
	errEnvironmentContractsNamesUnknownKey      = errors.New("environment.contracts names unknown key")
	errEnvironmentDetectorsNamesNoDetectors     = errors.New("environment.detectors names no detectors")
	errEnvironmentDetectorsNamesNoLanguage      = errors.New("environment.detectors names no language")
	errEnvironmentDetectorsNamesUnknownKey      = errors.New("environment.detectors names unknown key")
	errEnvironmentDetectorsNamesUnknownLanguage = errors.New("environment.detectors names unknown language")
	errEnvironmentExamplesNamesNoExamples       = errors.New("environment.examples names no examples")
	errEnvironmentExamplesNamesNoSource         = errors.New("environment.examples names no source and target")
	errEnvironmentExamplesNamesUnknownKey       = errors.New("environment.examples names unknown key")
	errEnvironmentStagedNamesNoStaged           = errors.New("environment.staged names no staged policy")
	errEnvironmentStagedNamesUnknownKey         = errors.New("environment.staged names unknown key")
	errInvalidPathPattern                       = errors.New("invalid path pattern")
	errNamesNoPaths                             = errors.New("names no paths")
)
