package host

import (
	"context"
	"io"
	"slices"
	"strings"

	"github.com/wahidyankf/rhino/scripts/lib/publicsafety"
)

const gitProgram = "git"

// Git asks the repository in the working directory. Diagnostics of the
// commands that may fail for a reason the caller needs go to diagnostics.
type Git struct {
	diagnostics io.Writer
	processes   processes
}

// text runs one Git command and returns its output without the final line
// breaks.
func (g Git) text(ctx context.Context, diagnostics io.Writer, arguments ...string) (string, error) {
	output, err := g.processes.capture(ctx, diagnostics, gitProgram, arguments...)
	return strings.TrimRight(string(output), "\n"), err
}

// Toplevel returns the root of the repository that holds directory.
func (g Git) Toplevel(ctx context.Context, directory string) (string, error) {
	return g.text(ctx, nil, "-C", directory, "rev-parse", "--show-toplevel")
}

// Tracked returns the tracked names. Line output would quote an unusual name,
// and the quoted form names no file, so the names are NUL-terminated.
func (g Git) Tracked(ctx context.Context) ([]byte, error) {
	return g.processes.capture(ctx, nil, gitProgram, "ls-files", "-z")
}

// publishedChanges selects the changes that publish content or a name: added,
// copied, modified, renamed, and type changed, such as a link that becomes a
// regular file.
const publishedChanges = "--diff-filter=ACMRT"

// Staged returns the staged names, NUL-terminated. The whole index is listed
// from the root, whatever diff.relative says, because StagedContent reads names
// from there.
func (g Git) Staged(ctx context.Context) ([]byte, error) {
	return g.processes.capture(ctx, nil, gitProgram,
		"diff", "--cached", "--name-only", "-z", "--no-relative", publishedChanges)
}

// StagedContent returns what the index holds for name. Git's diagnostic is
// dropped, because it would name a file that nothing has screened yet.
func (g Git) StagedContent(ctx context.Context, name string) ([]byte, error) {
	return g.processes.capture(ctx, nil, gitProgram, "cat-file", "blob", ":0:"+name)
}

// CurrentRef returns the branch name, or the short commit on no branch.
func (g Git) CurrentRef(ctx context.Context) (string, error) {
	name, err := g.text(ctx, nil, "symbolic-ref", "--quiet", "--short", "HEAD")
	if err == nil {
		return name, nil
	}
	return g.text(ctx, g.diagnostics, "rev-parse", "--short", "HEAD")
}

// Commits returns the range's commit IDs, oldest first.
func (g Git) Commits(ctx context.Context, base, head string) (string, error) {
	return g.text(ctx, g.diagnostics, "rev-list", "--reverse", base+".."+head)
}

// Messages returns the range's commit messages.
func (g Git) Messages(ctx context.Context, base, head string) (string, error) {
	return g.text(ctx, g.diagnostics, "log", "--format=%B", base+".."+head)
}

// EmptyTree returns the ID of the empty tree.
func (g Git) EmptyTree(ctx context.Context) (string, error) {
	return g.text(ctx, g.diagnostics, "hash-object", "-t", "tree", "/dev/null")
}

// Resolve returns the object revision names, when there is one.
func (g Git) Resolve(ctx context.Context, revision string) (string, bool) {
	object, err := g.text(ctx, g.diagnostics, "rev-parse", "--quiet", "--verify", revision)
	return object, err == nil
}

// comparisonArguments starts the diff command of a comparison.
func comparisonArguments(comparison publicsafety.Comparison, options ...string) []string {
	command := []string{"diff", comparison.Parent, comparison.Commit}
	if comparison.Merge {
		command = []string{"show", "--format=", "--remerge-diff", comparison.Commit}
	}
	return slices.Concat(command, options)
}

// Changes returns the name-status records of a comparison.
func (g Git) Changes(ctx context.Context, comparison publicsafety.Comparison) ([]byte, error) {
	return g.processes.capture(ctx, g.diagnostics, gitProgram,
		comparisonArguments(comparison, "-M", "--name-status", "-z", publishedChanges)...)
}

// Additions returns the zero-context patch of one file of a comparison.
func (g Git) Additions(ctx context.Context, comparison publicsafety.Comparison, from, to string) ([]byte, error) {
	return g.processes.capture(ctx, g.diagnostics, gitProgram,
		comparisonArguments(comparison, "-M", "-U0", "--no-color", "--no-ext-diff", "--no-textconv",
			"--", ":(literal)"+from, ":(literal)"+to)...)
}

// Blob returns the content of the file name in commit.
func (g Git) Blob(ctx context.Context, commit, name string) ([]byte, error) {
	return g.processes.capture(ctx, g.diagnostics, gitProgram, "cat-file", "blob", commit+":"+name)
}
