//go:build integration

package outbound

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	repositoryapp "github.com/wahidyankf/rhino/internal/repository/application"
)

// The local-file read against the real host: a link, a directory, a FIFO, a size boundary, and a missing file.
func TestReadLocalFileAgainstTheRealHost(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	tree := hostTree{dir: dir}
	writeLocal(t, dir, "agent-context.local.yml", "contexts: []\n")
	if data, err := tree.ReadLocalFile("agent-context.local.yml"); err != nil || string(data) != "contexts: []\n" {
		t.Fatalf("regular file = %q, %v", data, err)
	}
	expectLocalFault(t, tree, "absent.yml", repositoryapp.ErrLocalFileMissing)
	if err := os.Symlink(filepath.Join(dir, "agent-context.local.yml"), filepath.Join(dir, "linked.yml")); err != nil {
		t.Fatal(err)
	}
	expectLocalFault(t, tree, "linked.yml", repositoryapp.ErrLocalFileUnsafe)
	if err := os.Mkdir(filepath.Join(dir, "folder.yml"), 0o755); err != nil {
		t.Fatal(err)
	}
	expectLocalFault(t, tree, "folder.yml", repositoryapp.ErrLocalFileUnsafe)
	if err := syscall.Mkfifo(filepath.Join(dir, "pipe.yml"), 0o600); err != nil {
		t.Fatal(err)
	}
	expectLocalFault(t, tree, "pipe.yml", repositoryapp.ErrLocalFileUnsafe)
	writeLocal(t, dir, "exact.yml", strings.Repeat("a", repositoryapp.LocalFileLimit))
	if data, err := tree.ReadLocalFile("exact.yml"); err != nil || len(data) != repositoryapp.LocalFileLimit {
		t.Fatalf("file at the limit = %d bytes, %v", len(data), err)
	}
	writeLocal(t, dir, "over.yml", strings.Repeat("a", repositoryapp.LocalFileLimit+1))
	expectLocalFault(t, tree, "over.yml", repositoryapp.ErrLocalFileTooLarge)
	// A superuser reads a file whatever its mode, so the check needs another
	// user.
	if os.Geteuid() != 0 {
		writeLocal(t, dir, "locked.yml", "contexts: []\n")
		if err := os.Chmod(filepath.Join(dir, "locked.yml"), 0o000); err != nil {
			t.Fatal(err)
		}
		expectLocalFault(t, tree, "locked.yml", repositoryapp.ErrLocalFileUnreadable)
	}
}

// writeLocal writes one file into the test directory.
func writeLocal(t *testing.T, dir, name, body string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

// expectLocalFault fails unless reading the file refuses with the fault.
func expectLocalFault(t *testing.T, tree hostTree, name string, fault error) {
	t.Helper()
	if _, err := tree.ReadLocalFile(name); !errors.Is(err, fault) {
		t.Fatalf("%s error = %v, want %v", name, err, fault)
	}
}
