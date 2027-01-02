// Transaction cleanup that more than one writing adapter uses.

package runtime

import (
	"errors"
	"fmt"
	"io/fs"
)

// finishStage removes the staging directory a transaction created. A failed
// removal is joined to the transaction's result, so a leftover is never silent.
func finishStage(failure error, stage string) error {
	removal := hostFiles.RemoveAll(stage)
	if removal == nil {
		return failure
	}
	return errors.Join(failure, fmt.Errorf("cannot remove staging directory `%s`: %w", stage, removal))
}

// finishStagedFile removes a temporary file that was not installed. A file that
// is already gone is the outcome the removal wants, so only a failed removal of
// a file that is still there is joined to the failure that left it behind.
func finishStagedFile(failure error, name string) error {
	removal := hostFiles.Remove(name)
	if removal == nil || errors.Is(removal, fs.ErrNotExist) {
		return failure
	}
	return errors.Join(failure, fmt.Errorf("cannot remove staging file `%s`: %w", name, removal))
}

// failWithRollback reports a failed transaction. A rollback that did not finish
// leaves the environment partly changed, so its failure is joined to the report.
func failWithRollback(failure, rollback error) error {
	if rollback == nil {
		return failure
	}
	return errors.Join(failure, fmt.Errorf("rollback incomplete, so the tree may be partly changed: %w", rollback))
}
