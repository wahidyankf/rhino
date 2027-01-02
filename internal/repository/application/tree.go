package application

import "github.com/wahidyankf/rhino/internal/repository/domain"

// The kinds a ReadError carries.
const (
	ReadMissing    = "missing"
	ReadUnreadable = "unreadable"
	ReadNotText    = "not-text"
	ReadEscapes    = "escapes"
)

// ReadError is why one file could not be read, declared at this consumer.
// Kind is one of missing, unreadable, not-text, or escapes.
type ReadError struct {
	Kind   string
	Reason string
}

func (e *ReadError) Error() string { return e.Reason }

// Tree is the read-only repository this boundary needs. Disk and memory
// trees both satisfy it implicitly. Existence and link awareness live here,
// at the consuming layer, so a validator that resolves targets never reaches
// past this port into a filesystem adapter.
type Tree interface {
	Root() string
	Files() []string
	Read(path string) (string, *ReadError)
	RootedAt(path string) (Tree, error)
	// Children lists the direct children of a directory as repository-relative
	// paths: the files directly inside it and the subdirectories holding a
	// file at any depth. A subdirectory holding no file is not a child.
	Children(directory string) []string
	// IsDirectory reports whether path names a directory the tree holds, in
	// the file-list sense above: a directory holding no file answers false.
	IsDirectory(path string) bool
	// Exists reports whether path names a file or a directory the tree holds.
	Exists(path string) bool
	// PassesThroughLink reports whether reaching path crosses a filesystem
	// link at any component, the last included. A path behind a link is
	// outside what the repository holds, never missing from it.
	PassesThroughLink(path string) bool
	// Links lists every filesystem link the tree holds, with where its target
	// lies. A surface glob reads this list to decide what it reaches; nothing
	// else follows a link.
	Links() []domain.TreeLink
}
