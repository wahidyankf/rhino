// Tree reads that more than one context uses.

package application

import (
	"strings"

	repository "github.com/wahidyankf/rhino/internal/repository/domain"
)

// ruleFault is why the wiring rules cannot read the tree, with its closed code.
type ruleFault struct {
	code   repository.ErrorCode
	reason string
}

// readRuleFile reads one file the wiring rules name, refusing one that holds
// no text or cannot be read.
func readRuleFile(tree Tree, path string) (string, *ruleFault) {
	text, readErr := tree.Read(path)
	if readErr == nil {
		return text, nil
	}
	if readErr.Kind == ReadNotText {
		return "", &ruleFault{code: repository.FileUnreadable, reason: path + ": holds no text"}
	}
	return "", &ruleFault{code: repository.FileUnreadable, reason: path + ": " + readErr.Reason}
}

// directoryPrefix is the repository-relative prefix of a directory's files, with
// a trailing slash; the repository root has the empty prefix.
func directoryPrefix(directory string) string {
	trimmed := strings.TrimSuffix(strings.TrimPrefix(directory, "./"), "/")
	if trimmed == "" || trimmed == "." {
		return ""
	}
	return trimmed + "/"
}
