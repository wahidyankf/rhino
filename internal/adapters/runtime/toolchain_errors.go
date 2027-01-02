package runtime

import (
	"errors"
)

// The static errors of the toolchain context. Each keeps the exact text that its callers print and match.
var (
	errTheDeclaredExecutableIsInvalid  = errors.New("the declared executable is invalid")
	errTheDeclaredToolchainEmittedNon  = errors.New("the declared toolchain emitted non-text output")
	errTheDeclaredToolchainEmittedToo  = errors.New("the declared toolchain emitted too much output")
	errTheDeclaredToolchainEndedBy     = errors.New("the declared toolchain ended by signal")
	errTheDeclaredToolchainExceededIts = errors.New("the declared toolchain exceeded its timeout")
)
