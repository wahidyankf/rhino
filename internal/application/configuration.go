package application

import (
	"github.com/wahidyankf/rhino/internal/application/config"
	repository "github.com/wahidyankf/rhino/internal/repository/domain"
)

// ReadConfiguration reads and parses the repository's configuration file, or
// returns the reason it is unusable. RHINO holds no defaults, so a missing file
// is a reason too.
func ReadConfiguration(tree Tree) (*config.Document, string) {
	text, readErr := tree.Read(config.Path)
	if readErr != nil {
		switch readErr.Kind {
		case ReadMissing:
			return nil, config.Path + ": no configuration file at line 1: RHINO holds no defaults, so every value it enforces has to be declared here"
		case ReadNotText:
			return nil, config.Path + ": holds no text"
		default:
			return nil, config.Path + ": cannot be read at line 1: " + readErr.Reason
		}
	}
	document, err := config.Parse(text)
	if err != nil {
		return nil, err.Error()
	}
	return document, ""
}

// decodeError is why a declared section cannot be used, under its closed code.
type decodeError struct {
	Code    repository.ErrorCode
	Message string
}

// Error is the reason the section cannot be used.
func (e *decodeError) Error() string { return e.Message }
