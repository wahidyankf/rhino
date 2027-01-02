package publicsafety

import (
	"context"
	"io"
)

// Inspector reads what is on the file system. A relative name resolves against
// the working directory.
type Inspector interface {
	// Readable reports whether this user may read name.
	Readable(name string) bool
	// Executable reports whether this user may execute name.
	Executable(name string) bool
	// Exists reports whether name is there.
	Exists(name string) bool
	// Read returns the content of the file name.
	Read(name string) ([]byte, error)
}

// Workspace changes the file system: the working files, the scanner cache, and
// the working directory.
type Workspace interface {
	// Enter makes directory the working directory of every later call.
	Enter(directory string)
	// Write creates or replaces the file name.
	Write(name string, data []byte) error
	// MakeDirectories creates name and every missing parent.
	MakeDirectories(name string) error
	// MakeTemporary creates a new directory under parent from pattern.
	MakeTemporary(parent, pattern string) (string, error)
	// MakeExecutable adds the execute bits to name.
	MakeExecutable(name string) error
	// Rename moves from onto to in one step, and fails when to holds entries.
	Rename(from, to string) error
	// ClearEmpty removes name only when it is an empty directory.
	ClearEmpty(name string) bool
	// RemoveAll removes name and everything below it.
	RemoveAll(name string) error
}

// Files is the file system port.
type Files interface {
	Inspector
	Workspace
}

// Listing asks Git about the working repository.
type Listing interface {
	// Toplevel returns the root of the repository that holds directory.
	Toplevel(ctx context.Context, directory string) (string, error)
	// Tracked returns the tracked names, each ended by a zero byte.
	Tracked(ctx context.Context) ([]byte, error)
	// Staged returns the staged names, from the root of the repository, each
	// ended by a zero byte.
	Staged(ctx context.Context) ([]byte, error)
	// StagedContent returns what the index holds for the file name.
	StagedContent(ctx context.Context, name string) ([]byte, error)
	// CurrentRef returns the branch name, or the short commit on no branch.
	CurrentRef(ctx context.Context) (string, error)
}

// Comparison names what one commit changed. A merge commit is compared with
// the automatic merge of its parents; any other commit with Parent.
type Comparison struct {
	Commit string
	Parent string
	Merge  bool
}

// History reads the commits of one range.
type History interface {
	// Commits returns the range's commit IDs, oldest first.
	Commits(ctx context.Context, base, head string) (string, error)
	// Messages returns the range's commit messages.
	Messages(ctx context.Context, base, head string) (string, error)
	// EmptyTree returns the ID of the empty tree.
	EmptyTree(ctx context.Context) (string, error)
	// Resolve returns the object revision names, when there is one.
	Resolve(ctx context.Context, revision string) (string, bool)
	// Changes returns the NUL-separated name-status records of a comparison.
	Changes(ctx context.Context, comparison Comparison) ([]byte, error)
	// Additions returns the zero-context patch of one file of a comparison.
	Additions(ctx context.Context, comparison Comparison, from, to string) ([]byte, error)
	// Blob returns the content of the file name in commit.
	Blob(ctx context.Context, commit, name string) ([]byte, error)
}

// Matcher reads POSIX extended regular expressions as grep -E reads them, over
// bytes: no content is binary, and none is skipped.
type Matcher interface {
	// Usable reports whether pattern is a usable expression.
	Usable(ctx context.Context, pattern string) bool
	// Matches reports whether a line of text matches pattern.
	Matches(ctx context.Context, pattern, text string) (bool, error)
	// Lines returns the line number of every line of the file name that matches.
	Lines(ctx context.Context, pattern, name string) ([]string, error)
}

// Scanner runs the credential scanner at program over directory, offline and
// without verification, and returns its records and exit status. Nothing the
// scanner writes to its standard error is kept.
type Scanner interface {
	Scan(ctx context.Context, program, directory string) (records []byte, status int)
}

// Tools are the three steps that bootstrap the pinned scanner.
type Tools interface {
	// Download fetches url into the file name.
	Download(ctx context.Context, url, name string) error
	// Extract unpacks the scanner from archive into directory.
	Extract(ctx context.Context, archive, directory string) error
	// Digest returns the SHA-256 digest of the file name, in hexadecimal.
	Digest(ctx context.Context, name string) (string, error)
}

// Dependencies is everything the gate reaches outside itself.
type Dependencies struct {
	Files   Files
	Listing Listing
	History History
	Matcher Matcher
	Scanner Scanner
	Tools   Tools
	// Getenv returns one environment variable, or an empty string.
	Getenv func(name string) string
	Stdout io.Writer
	Stderr io.Writer
	// System and Machine name the host as the Go toolchain does.
	System  string
	Machine string
}
