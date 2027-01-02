package application

import (
	"errors"
)

// The static errors of the toolchain context. Each keeps the exact text that its callers print and match.
var (
	errDeclaresNoProbeArgv                  = errors.New("declares no probe argv")
	errHasADuplicateOrInvalid               = errors.New("has a duplicate or invalid provision declaration")
	errHasAZeroTimeout                      = errors.New("has a zero timeout")
	errHasAnEmptyVersionConstraint          = errors.New("has an empty version constraint")
	errHasAnInvalidExecutable               = errors.New("has an invalid executable")
	errIdentifiersMustBeUniqueAnd           = errors.New("identifiers must be unique and non-empty")
	errMustDeclareBothParserAnd             = errors.New("must declare both parser and version, or neither")
	errNotAList                             = errors.New("not a list")
	errNoToolchainBoundary                  = errors.New("this entry point has no toolchain process boundary")
	errToolchainsEntriesNamesNoExecutable   = errors.New("toolchains.entries names no executable")
	errToolchainsEntriesNamesNoID           = errors.New("toolchains.entries names no id")
	errToolchainsEntriesNamesNoParser       = errors.New("toolchains.entries names no parser")
	errToolchainsEntriesNamesNoProbe        = errors.New("toolchains.entries names no probe")
	errToolchainsEntriesNamesNoRequired     = errors.New("toolchains.entries names no required value")
	errToolchainsEntriesNamesNoTimeout      = errors.New("toolchains.entries names no timeout")
	errToolchainsEntriesNamesNoVersion      = errors.New("toolchains.entries names no version")
	errToolchainsEntriesNamesUnknownKey     = errors.New("toolchains.entries names unknown key")
	errToolchainsEntriesNamesUnknownParser  = errors.New("toolchains.entries names unknown parser")
	errToolchainsProvisionNamesNoArguments  = errors.New("toolchains.provision names no arguments")
	errToolchainsProvisionNamesNoExecutable = errors.New("toolchains.provision names no executable")
	errToolchainsProvisionNamesNoPlatform   = errors.New("toolchains.provision names no platform")
	errToolchainsProvisionNamesNoProvision  = errors.New("toolchains.provision names no provision")
	errToolchainsProvisionNamesUnknownKey   = errors.New("toolchains.provision names unknown key")
)
