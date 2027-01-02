package application

import (
	"errors"
)

// The static errors of the configuration, used by more than one context. Each keeps the exact text that its callers print and match.
var (
	errNamesNo = errors.New("names no")
)
