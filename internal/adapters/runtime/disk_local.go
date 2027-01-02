// The machine-local reads of the disk tree, answered by the repository kernel's reader.

package runtime

import (
	"errors"

	repositoryapp "github.com/wahidyankf/rhino/internal/repository/application"
)

// errNoLocalFileSource is why a tree that holds no local-file source cannot name its machine.
var errNoLocalFileSource = errors.New("no machine-local file source is wired")

// ReadLocalFile reads one machine-local file at the repository root. A tree with no source refuses.
func (t *DiskTree) ReadLocalFile(name string) ([]byte, error) {
	if t.Local == nil {
		return nil, repositoryapp.ErrLocalFileUnreadable
	}
	return t.Local.ReadRootFile(t.Dir, name)
}

// ReadPrimaryLocalFile reads the primary checkout's copy of a machine-local file. A tree with no source refuses.
func (t *DiskTree) ReadPrimaryLocalFile(name string) ([]byte, error) {
	if t.Local == nil {
		return nil, repositoryapp.ErrLocalFileUnreadable
	}
	return t.Local.ReadPrimaryRootFile(t.Dir, name)
}

// MachineHostname reports this machine's operating-system hostname.
func (t *DiskTree) MachineHostname() (string, error) {
	if t.Local == nil {
		return "", errNoLocalFileSource
	}
	return t.Local.MachineHostname()
}
