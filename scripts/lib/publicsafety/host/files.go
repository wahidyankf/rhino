package host

import (
	"fmt"
	"io/fs"
	"path/filepath"
)

// The access(2) modes.
const (
	executeAccess = 0x1
	readAccess    = 0x4
)

const (
	privateFile   fs.FileMode = 0o600
	directoryMode fs.FileMode = 0o755
	executeBits   fs.FileMode = 0o111
)

// workingDirectory is the directory that relative names and child processes
// resolve against. Empty means the process's own.
type workingDirectory struct {
	path string
}

// Files is the file system of this machine.
type Files struct {
	directory *workingDirectory
	system    system
}

// resolve joins a relative name to the working directory without cleaning it.
func (f Files) resolve(name string) string {
	if f.directory.path == "" || name == "" || filepath.IsAbs(name) {
		return name
	}
	return f.directory.path + "/" + name
}

// Enter makes directory the working directory of every later call.
func (f Files) Enter(directory string) {
	f.directory.path = f.resolve(directory)
}

// Readable reports whether this user may read name.
func (f Files) Readable(name string) bool {
	return f.system.access(f.resolve(name), readAccess) == nil
}

// Executable reports whether this user may execute name.
func (f Files) Executable(name string) bool {
	return f.system.access(f.resolve(name), executeAccess) == nil
}

// Exists reports whether name is there.
func (f Files) Exists(name string) bool {
	_, err := f.system.stat(f.resolve(name))
	return err == nil
}

// Read returns the content of the file name.
func (f Files) Read(name string) ([]byte, error) {
	content, err := f.system.readFile(f.resolve(name))
	if err != nil {
		return nil, fmt.Errorf("read: %w", err)
	}
	return content, nil
}

// Write creates or replaces the file name, readable by this user only.
func (f Files) Write(name string, data []byte) error {
	if err := f.system.writeFile(f.resolve(name), data, privateFile); err != nil {
		return fmt.Errorf("write: %w", err)
	}
	return nil
}

// MakeDirectories creates name and every missing parent.
func (f Files) MakeDirectories(name string) error {
	if err := f.system.mkdirAll(f.resolve(name), directoryMode); err != nil {
		return fmt.Errorf("make directories: %w", err)
	}
	return nil
}

// MakeTemporary creates a new private directory under parent.
func (f Files) MakeTemporary(parent, pattern string) (string, error) {
	directory, err := f.system.mkdirTemp(f.resolve(parent), pattern)
	if err != nil {
		return "", fmt.Errorf("make temporary directory: %w", err)
	}
	return directory, nil
}

// MakeExecutable adds the execute bits to name.
func (f Files) MakeExecutable(name string) error {
	resolved := f.resolve(name)
	info, err := f.system.stat(resolved)
	if err != nil {
		return fmt.Errorf("make executable: %w", err)
	}
	if err := f.system.chmod(resolved, info.Mode().Perm()|executeBits); err != nil {
		return fmt.Errorf("make executable: %w", err)
	}
	return nil
}

// Rename moves from onto to in one step, and fails when to holds entries.
func (f Files) Rename(from, to string) error {
	if err := f.system.rename(f.resolve(from), f.resolve(to)); err != nil {
		return fmt.Errorf("rename: %w", err)
	}
	return nil
}

// ClearEmpty removes name only when it is an empty directory.
func (f Files) ClearEmpty(name string) bool {
	return f.system.rmdir(f.resolve(name)) == nil
}

// RemoveAll removes name and everything below it.
func (f Files) RemoveAll(name string) error {
	if err := f.system.removeAll(f.resolve(name)); err != nil {
		return fmt.Errorf("remove: %w", err)
	}
	return nil
}
