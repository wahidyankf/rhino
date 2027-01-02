package application

import (
	"errors"
)

// The static errors of the inspected tree and those more than one context returns. Each keeps the exact text that its
// callers print and match.
var (
	errHoldsNoText                = errors.New("holds no text")
	errMustBeRelativeToThe        = errors.New("must be relative to the repository root")
	errUnterminatedCharacterClass = errors.New("unterminated character class")
)

// reasonError is a refusal whose whole text is composed where it is found,
// such as a path followed by the reason a reader gave for it. It carries no
// cause: the text is the contract, and callers print it unchanged.
type reasonError string

func (e reasonError) Error() string { return string(e) }
