// Package outbound reaches the host for the repository kernel: the machine-local files of a checkout, read only.
package outbound

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"

	repositoryapp "github.com/wahidyankf/rhino/internal/repository/application"
	repository "github.com/wahidyankf/rhino/internal/repository/domain"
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

//nolint:ireturn // The opener seam returns the handle interface so a test double can stand in.
func (osLocalOpener) OpenLocal(path string) (localHandle, error) {
	//nolint:gosec // The path is the local file the configuration declares; reading it is the command's purpose.
	file, err := os.OpenFile(path, syscall.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, fmt.Errorf("%w", err)
	}
	return file, nil
}

// The local-file seams. Tests replace them with doubles.
//
//nolint:gochecknoglobals // Tests replace these seams with doubles; production never reassigns them.
var (
	hostLocalFiles  localOpener = osLocalOpener{}
	hostMachineName             = os.Hostname
)

// LocalFiles reads the machine-local files of a checkout on the host, and names this machine. It writes nothing and
// starts no process.
type LocalFiles struct{}

var _ repositoryapp.LocalFileSource = LocalFiles{}

// ReadRootFile reads one machine-local file at the repository root.
func (LocalFiles) ReadRootFile(root, name string) ([]byte, error) {
	return readLocalFile(filepath.Join(root, name), false)
}

// ReadPrimaryRootFile reads the machine-local file from the primary checkout of a linked worktree. It answers absent
// unless repository.LinkedPrimaryRoot recognises the worktree and the primary holds repo-config.yml. That file is
// checked by type alone, so its size never matters. The primary's file must be owned by the current user and must not
// be group- or other-writable.
func (LocalFiles) ReadPrimaryRootFile(root, name string) ([]byte, error) {
	primary, ok := primaryCheckout(root)
	if !ok || !regularFilePresent(filepath.Join(primary, "repo-config.yml")) {
		return nil, repositoryapp.ErrLocalFileMissing
	}
	return readLocalFile(filepath.Join(primary, name), true)
}

// regularFilePresent reports whether path opens as a regular file. It reads nothing, so no size limit applies.
func regularFilePresent(path string) bool {
	file, err := hostLocalFiles.OpenLocal(path)
	if err != nil {
		return false
	}
	defer func() { _ = file.Close() }() //nolint:errcheck // A read-only descriptor loses nothing when its close fails.
	info, err := file.Stat()
	if err != nil {
		return false
	}
	return info.Mode().IsRegular()
}

// primaryCheckout resolves the primary checkout from the worktree's .git file, the git directory's commondir, and its
// back-link. The worktree root is resolved through symbolic links first, because git writes its back-link from the
// resolved path. Every read is a plain file read: no git process starts.
func primaryCheckout(worktree string) (string, bool) {
	root := worktree
	if resolved, err := filepath.EvalSymlinks(worktree); err == nil {
		root = resolved
	}
	gitFile, err := readLocalFile(filepath.Join(root, ".git"), false)
	if err != nil {
		return "", false
	}
	return repository.LinkedPrimaryRoot(root, string(gitFile), readGitText)
}

// readGitText reads one small git administration file. An absent or unreadable file reports false.
func readGitText(file string) (string, bool) {
	data, err := readLocalFile(file, false)
	if err != nil {
		return "", false
	}
	return string(data), true
}

// readLocalFile reads one file at path. The open refuses a symbolic link and never blocks on a special file. The
// descriptor must be a regular file, and a primary read also needs the current user's ownership and no group or
// other write bit. The read stops one byte past the limit, so an oversized file is refused without being read whole.
func readLocalFile(path string, primary bool) ([]byte, error) {
	file, err := hostLocalFiles.OpenLocal(path)
	if err != nil {
		switch {
		case errors.Is(err, fs.ErrNotExist):
			return nil, repositoryapp.ErrLocalFileMissing
		case errors.Is(err, syscall.ELOOP):
			return nil, repositoryapp.ErrLocalFileUnsafe
		}
		return nil, repositoryapp.ErrLocalFileUnreadable
	}
	defer func() { _ = file.Close() }() //nolint:errcheck // A read-only descriptor loses nothing when its close fails.
	info, err := file.Stat()
	if err != nil {
		return nil, repositoryapp.ErrLocalFileUnreadable
	}
	if err = checkLocalFileInfo(info, primary); err != nil {
		return nil, err
	}
	data, err := io.ReadAll(io.LimitReader(file, repositoryapp.LocalFileLimit+1))
	if err != nil {
		return nil, repositoryapp.ErrLocalFileUnreadable
	}
	if len(data) > repositoryapp.LocalFileLimit {
		return nil, repositoryapp.ErrLocalFileTooLarge
	}
	return data, nil
}

// checkLocalFileInfo refuses a local file that is not regular or is too
// large; a primary one must also be the current user's and writable by no
// one else.
func checkLocalFileInfo(info fs.FileInfo, primary bool) error {
	switch {
	case !info.Mode().IsRegular():
		return repositoryapp.ErrLocalFileUnsafe
	case primary && !ownedByCurrentUser(info):
		return repositoryapp.ErrLocalFileNotOwned
	case primary && info.Mode().Perm()&0o022 != 0:
		return repositoryapp.ErrLocalFileWritable
	case info.Size() > repositoryapp.LocalFileLimit:
		return repositoryapp.ErrLocalFileTooLarge
	}
	return nil
}

// ownedByCurrentUser reports whether the file's owner is the user running RHINO.
func ownedByCurrentUser(info fs.FileInfo) bool {
	status, ok := info.Sys().(*syscall.Stat_t)
	return ok && status.Uid == uint32(os.Geteuid()) //nolint:gosec // A user ID is a 32-bit value on every supported platform.
}

// MachineHostname reports this machine's operating-system hostname. No environment variable overrides it.
func (LocalFiles) MachineHostname() (string, error) {
	return hostMachineName()
}
