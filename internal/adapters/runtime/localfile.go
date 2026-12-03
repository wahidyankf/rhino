package runtime

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"

	"github.com/wahidyankf/rhino/internal/application"
)

// localHandle is one opened machine-local file: its metadata and its bytes.
type localHandle interface {
	Stat() (fs.FileInfo, error)
	io.Reader
	Close() error
}

// localOpener opens one machine-local file. The open refuses a symbolic link at the path and never blocks on a
// special file. It is a seam, so unit tests stand in for the host.
type localOpener interface {
	OpenLocal(path string) (localHandle, error)
}

// osLocalOpener opens the file on the host with O_NOFOLLOW and O_NONBLOCK, the only flags the local-file read adds.
type osLocalOpener struct{}

func (osLocalOpener) OpenLocal(path string) (localHandle, error) {
	file, err := os.OpenFile(path, syscall.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	return file, nil
}

var (
	hostLocalFiles  localOpener            = osLocalOpener{}
	hostMachineName func() (string, error) = os.Hostname
)

// ReadLocalFile reads one machine-local file at the repository root. A link at the path is unsafe, a missing file
// is absent, and the descriptor is then checked as a regular file. The read stops one byte past the limit, so an
// oversized file is refused without being read whole.
func (t *DiskTree) ReadLocalFile(name string) ([]byte, error) {
	file, err := hostLocalFiles.OpenLocal(filepath.Join(t.Dir, name))
	if err != nil {
		switch {
		case errors.Is(err, fs.ErrNotExist):
			return nil, application.ErrLocalFileMissing
		case errors.Is(err, syscall.ELOOP):
			return nil, application.ErrLocalFileUnsafe
		}
		return nil, application.ErrLocalFileUnreadable
	}
	defer func() { _ = file.Close() }()
	info, err := file.Stat()
	if err != nil {
		return nil, application.ErrLocalFileUnreadable
	}
	if !info.Mode().IsRegular() {
		return nil, application.ErrLocalFileUnsafe
	}
	if info.Size() > application.LocalFileLimit {
		return nil, application.ErrLocalFileTooLarge
	}
	data, err := io.ReadAll(io.LimitReader(file, application.LocalFileLimit+1))
	if err != nil {
		return nil, application.ErrLocalFileUnreadable
	}
	if len(data) > application.LocalFileLimit {
		return nil, application.ErrLocalFileTooLarge
	}
	return data, nil
}

// MachineHostname reports this machine's operating-system hostname. No environment variable overrides it.
func (t *DiskTree) MachineHostname() (string, error) {
	return hostMachineName()
}
