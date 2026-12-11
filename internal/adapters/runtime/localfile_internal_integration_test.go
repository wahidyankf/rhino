//go:build integration

package runtime

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/wahidyankf/rhino/internal/application"
)

// The local-file read against the real host: a link, a directory, a FIFO, a size boundary, and a missing file.
func TestReadLocalFileAgainstTheRealHost(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	tree := &DiskTree{Dir: dir}
	write := func(name, body string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("agent-context.local.yml", "contexts: []\n")
	if data, err := tree.ReadLocalFile("agent-context.local.yml"); err != nil || string(data) != "contexts: []\n" {
		t.Fatalf("regular file = %q, %v", data, err)
	}
	if _, err := tree.ReadLocalFile("absent.yml"); !errors.Is(err, application.ErrLocalFileMissing) {
		t.Fatalf("missing file error = %v", err)
	}
	if err := os.Symlink(filepath.Join(dir, "agent-context.local.yml"), filepath.Join(dir, "linked.yml")); err != nil {
		t.Fatal(err)
	}
	if _, err := tree.ReadLocalFile("linked.yml"); !errors.Is(err, application.ErrLocalFileUnsafe) {
		t.Fatalf("link error = %v", err)
	}
	if err := os.Mkdir(filepath.Join(dir, "folder.yml"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := tree.ReadLocalFile("folder.yml"); !errors.Is(err, application.ErrLocalFileUnsafe) {
		t.Fatalf("directory error = %v", err)
	}
	if err := syscall.Mkfifo(filepath.Join(dir, "pipe.yml"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := tree.ReadLocalFile("pipe.yml"); !errors.Is(err, application.ErrLocalFileUnsafe) {
		t.Fatalf("FIFO error = %v", err)
	}
	write("exact.yml", strings.Repeat("a", application.LocalFileLimit))
	if data, err := tree.ReadLocalFile("exact.yml"); err != nil || len(data) != application.LocalFileLimit {
		t.Fatalf("file at the limit = %d bytes, %v", len(data), err)
	}
	write("over.yml", strings.Repeat("a", application.LocalFileLimit+1))
	if _, err := tree.ReadLocalFile("over.yml"); !errors.Is(err, application.ErrLocalFileTooLarge) {
		t.Fatalf("oversized error = %v", err)
	}
	if os.Geteuid() != 0 {
		write("locked.yml", "contexts: []\n")
		if err := os.Chmod(filepath.Join(dir, "locked.yml"), 0o000); err != nil {
			t.Fatal(err)
		}
		if _, err := tree.ReadLocalFile("locked.yml"); !errors.Is(err, application.ErrLocalFileUnreadable) {
			t.Fatalf("unreadable error = %v", err)
		}
	}
}
