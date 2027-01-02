package application

import "errors"

// LocalFileLimit is the largest machine-local file the context list reads.
const LocalFileLimit = 64 * 1024

// The refusals a machine-local file read can end with. A missing file is not a refusal: the context list reports
// none and exits 0.
var (
	ErrLocalFileMissing    = errors.New("local file is absent")
	ErrLocalFileUnsafe     = errors.New("local file is not a regular file")
	ErrLocalFileTooLarge   = errors.New("local file is larger than the limit")
	ErrLocalFileUnreadable = errors.New("local file cannot be read")
	ErrLocalFileNotOwned   = errors.New("local file is not owned by the current user")
	ErrLocalFileWritable   = errors.New("local file is group- or other-writable")
)

// LocalFileReader is the read boundary the context list holds: one declared machine-local file at the repository
// root. Reads never follow a link.
type LocalFileReader interface {
	ReadLocalFile(name string) ([]byte, error)
}

// PrimaryLocalFileReader reads the declared machine-local file from the primary checkout of a linked worktree. It
// answers absent unless the worktree names a primary checkout that holds repo-config.yml, and it refuses a primary file
// that the current user does not own or that anyone but the owner can write.
type PrimaryLocalFileReader interface {
	ReadPrimaryLocalFile(name string) ([]byte, error)
}

// LocalFileSource reads the machine-local files of the checkout rooted at a directory, and names this machine. A
// tree that answers the reader ports holds one.
type LocalFileSource interface {
	ReadRootFile(root, name string) ([]byte, error)
	ReadPrimaryRootFile(root, name string) ([]byte, error)
	MachineHostname() (string, error)
}
