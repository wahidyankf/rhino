// Package runtime walks the repository read-only, never following links.
package runtime

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/wahidyankf/rhino/internal/application"
)

// TreeError aliases the consumer's read error so this adapter stays
// structurally compatible with the boundary it serves.
type TreeError = application.ReadError

// DiskTree reads the repository rooted at Dir.
type DiskTree struct {
	Dir string
}

// AtCurrentDirectory opens the working directory.
func AtCurrentDirectory() (*DiskTree, error) {
	dir, err := hostFiles.Getwd()
	if err != nil {
		return nil, fmt.Errorf("repository root could not be established: %w", err)
	}
	return &DiskTree{Dir: dir}, nil
}

// Root reports the root.
func (t *DiskTree) Root() string { return t.Dir }

// RootedAt re-roots at a directory. `--root` names the repository rather than a
// selection inside it, so any existing directory is accepted: one reached
// through `..`, one outside the working directory, or one named by an absolute
// path. A path that names nothing, or names a file, is refused.
//
//nolint:ireturn // RootedAt implements the Tree port, whose method returns a Tree.
func (t *DiskTree) RootedAt(path string) (application.Tree, error) {
	if strings.TrimSpace(path) == "" {
		return nil, errRootNamesNothing
	}
	candidate := path
	if !filepath.IsAbs(candidate) {
		// Not cleaned, unlike filepath.Join: a `..` below a working directory
		// reached through a link climbs from the link's target, as the operating
		// system resolves it, and a lexical fold would climb from the spelling.
		candidate = t.Dir + string(filepath.Separator) + path
	}
	info, err := hostFiles.Stat(candidate)
	if err != nil || !info.IsDir() {
		return nil, fmt.Errorf("`--root %s` %w", path, errNamesNothingUsable)
	}
	// The resolved directory is the repository the run reads, so every later
	// path is relative to it, whatever link or spelling named it.
	resolved, err := hostFiles.EvalSymlinks(candidate)
	if err != nil {
		return nil, fmt.Errorf("`--root %s` %w", path, errNamesNothingUsable)
	}
	return &DiskTree{Dir: resolved}, nil
}

// Files lists repository-relative regular files, excluding symlinks.
func (t *DiskTree) Files() []string {
	var out []string
	// An entry the walk cannot read is left out of the list: the port returns no
	// error here, and Read names an unreadable path when it is asked for one.
	walked := hostFiles.WalkDir(t.Dir, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return nil //nolint:nilerr // An entry the walk cannot read is skipped; the listing holds what it can read.
		}
		if entry.Type()&fs.ModeSymlink != 0 {
			if entry.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if entry.IsDir() {
			if entry.Name() == ".git" {
				return filepath.SkipDir
			}
			return nil
		}
		rel, err := filepath.Rel(t.Dir, path)
		if err != nil {
			return fmt.Errorf("%w", err)
		}
		out = append(out, filepath.ToSlash(rel))
		return nil
	})
	// The callback accepts every entry it can name, so a failed walk means the
	// walk produced a path outside t.Dir. That is a broken invariant: fail loudly.
	if walked != nil {
		panic("listing the tree broke its invariant: " + walked.Error())
	}
	sort.Strings(out)
	return out
}

// Read returns one file as text. Links are never followed.
func (t *DiskTree) Read(path string) (string, *TreeError) {
	if leavesRoot(path) {
		return "", &TreeError{Kind: application.ReadEscapes, Reason: "`" + path + "` escapes the repository root"}
	}
	// Every component is checked, the last included, before the file is
	// opened: the operating system would otherwise follow a directory link in
	// the middle of the path and read outside the repository.
	if t.PassesThroughLink(path) {
		return "", &TreeError{Kind: application.ReadEscapes, Reason: "`" + path + "` passes through a filesystem link"}
	}
	full := filepath.Join(t.Dir, filepath.FromSlash(path))
	if _, err := hostFiles.Lstat(full); err != nil {
		if os.IsNotExist(err) {
			return "", &TreeError{Kind: application.ReadMissing, Reason: path + ": no such file"}
		}
		// The path names something the repository cannot open: a blocked
		// parent, a denied component. Only an absent path is missing.
		return "", &TreeError{Kind: application.ReadUnreadable, Reason: path + ": " + err.Error()}
	}
	data, err := hostFiles.ReadFile(full)
	if err != nil {
		if os.IsNotExist(err) {
			return "", &TreeError{Kind: application.ReadMissing, Reason: path + ": no such file"}
		}
		return "", &TreeError{Kind: application.ReadUnreadable, Reason: path + ": " + err.Error()}
	}
	if !utf8.Valid(data) {
		return "", &TreeError{Kind: application.ReadNotText, Reason: path + ": holds no text"}
	}
	return string(data), nil
}

// FileMode returns the permission bits of the regular file a path names. A
// path that passes through a link refuses, as Read does, and nothing is followed.
func (t *DiskTree) FileMode(path string) (uint32, *TreeError) {
	if leavesRoot(path) || t.PassesThroughLink(path) {
		return 0, &TreeError{Kind: application.ReadEscapes, Reason: "`" + path + "` passes through a filesystem link"}
	}
	info, err := hostFiles.Lstat(filepath.Join(t.Dir, filepath.FromSlash(path)))
	if err != nil {
		if os.IsNotExist(err) {
			return 0, &TreeError{Kind: application.ReadMissing, Reason: path + ": no such file"}
		}
		return 0, &TreeError{Kind: application.ReadUnreadable, Reason: path + ": " + err.Error()}
	}
	return uint32(info.Mode().Perm()), nil
}

// Links lists every filesystem link under the root, with where its target
// lies. The walk finds links by their type and never follows one.
func (t *DiskTree) Links() []application.TreeLink {
	realRoot, err := hostFiles.EvalSymlinks(t.Dir)
	if err != nil {
		return nil
	}
	var out []application.TreeLink
	// An entry the walk cannot read is left out of the list, for the same reason
	// as Files: the port has no error to return.
	walked := hostFiles.WalkDir(t.Dir, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return nil //nolint:nilerr // An entry the walk cannot read is skipped; the listing holds what it can read.
		}
		if entry.Type()&fs.ModeSymlink != 0 {
			rel, relErr := filepath.Rel(t.Dir, path)
			if relErr != nil {
				return fmt.Errorf("%w", relErr)
			}
			out = append(out, classifyLink(filepath.ToSlash(rel), path, realRoot))
			return nil
		}
		if entry.IsDir() && entry.Name() == ".git" {
			return filepath.SkipDir
		}
		return nil
	})
	if walked != nil {
		panic("listing the links broke its invariant: " + walked.Error())
	}
	sort.Slice(out, func(left, right int) bool { return out[left].Path < out[right].Path })
	return out
}

// classifyLink resolves one link's target and names where it lies: inside the
// root with its repository-relative path, outside it, or nowhere.
func classifyLink(rel, full, realRoot string) application.TreeLink {
	target, err := hostFiles.Readlink(full)
	if err != nil {
		return application.TreeLink{Path: rel, Kind: application.LinkUnresolved, Target: ""}
	}
	if !filepath.IsAbs(target) {
		target = filepath.Join(filepath.Dir(full), target)
	}
	resolved, err := hostFiles.EvalSymlinks(target)
	if err != nil {
		return application.TreeLink{Path: rel, Kind: application.LinkUnresolved, Target: ""}
	}
	inside, err := filepath.Rel(realRoot, resolved)
	if err != nil || inside == ".." || strings.HasPrefix(inside, ".."+string(filepath.Separator)) {
		return application.TreeLink{Path: rel, Kind: application.LinkOutside, Target: ""}
	}
	if inside == "." {
		inside = ""
	}
	return application.TreeLink{Path: rel, Target: filepath.ToSlash(inside), Kind: application.LinkWithin}
}

// Children lists the direct children of a directory, derived from the file
// list: the files directly inside it and the subdirectories holding a file.
// A subdirectory holding no file is not a child.
func (t *DiskTree) Children(directory string) []string {
	return application.ChildrenOf(t.Files(), directory)
}

// IsDirectory reports whether path names a directory holding a file.
func (t *DiskTree) IsDirectory(path string) bool {
	return application.IsDirectoryOf(t.Files(), path)
}

// Exists reports whether path names a file the tree can read or a directory
// the walk lists. An unreadable file reads as absent here, the way the
// oracle's existence check answers from a read: a target that cannot be
// opened is missing, not refused, at the resolving site.
func (t *DiskTree) Exists(path string) bool {
	if _, readErr := t.Read(path); readErr == nil {
		return true
	}
	if leavesRoot(path) {
		return false
	}
	full := filepath.Join(t.Dir, filepath.FromSlash(path))
	info, err := hostFiles.Lstat(full)
	if err != nil || !info.IsDir() {
		return false
	}
	prefix := strings.TrimSuffix(path, "/") + "/"
	for _, file := range t.Files() {
		if strings.HasPrefix(file, prefix) {
			return true
		}
	}
	return false
}

// PassesThroughLink reports whether any component of path, the last
// included, is a filesystem link. Answered from the link itself, never by
// following it.
func (t *DiskTree) PassesThroughLink(path string) bool {
	trimmed := strings.Trim(path, "/")
	if trimmed == "" || trimmed == "." {
		return false
	}
	current := t.Dir
	for segment := range strings.SplitSeq(trimmed, "/") {
		if segment == "" || segment == "." {
			continue
		}
		current = filepath.Join(current, segment)
		info, err := hostFiles.Lstat(current)
		if err != nil {
			return false
		}
		if info.Mode()&fs.ModeSymlink != 0 {
			return true
		}
	}
	return false
}

// IndexedFiles lists the staged paths from the Git index, never the mutable
// working tree, and includes a staged deletion. A tree with no Git snapshot
// capability must refuse rather than fall back to the file walk.
func (t *DiskTree) IndexedFiles() ([]string, error) {
	output, err := hostCommands.Output(hostCommands.Command("git", "-C", t.Dir, "diff", "--cached", "--name-only", "-z", "--"))
	return indexedNamePaths(output, err)
}

// IndexedPresentFiles lists the staged paths the index still holds after the
// change: every indexed path except a staged deletion. The staging guard reads
// it, so a commit that removes a tracked file is not refused for the removal.
func (t *DiskTree) IndexedPresentFiles() ([]string, error) {
	output, err := hostCommands.Output(hostCommands.Command("git", "-C", t.Dir, "diff", "--cached", "--name-only", "-z", "--diff-filter=d", "--"))
	return indexedNamePaths(output, err)
}

// indexedNamePaths reads the output of an index name query as sorted, unique,
// repository-relative paths, and refuses a failed query or an unusable name.
func indexedNamePaths(output []byte, err error) ([]string, error) {
	if err != nil {
		if exit, ok := errors.AsType[*exec.ExitError](err); ok {
			return nil, fmt.Errorf("%w %d", errGitRefusedTheIndexQuery, exit.ExitCode())
		}
		return nil, fmt.Errorf("%w: %s", errCouldNotReadTheGit, err.Error())
	}
	if !utf8.Valid(output) {
		return nil, errTheGitIndexContainsA
	}
	var paths []string
	for raw := range strings.SplitSeq(string(output), "\x00") {
		if raw == "" {
			continue
		}
		if !isRepositoryPath(raw) {
			return nil, fmt.Errorf("%w `%s`", errTheGitIndexReturnedAn, raw)
		}
		paths = append(paths, raw)
	}
	sort.Strings(paths)
	out := paths[:0]
	for _, path := range paths {
		if len(out) == 0 || out[len(out)-1] != path {
			out = append(out, path)
		}
	}
	return out, nil
}

// TrackedFiles lists every path the Git index tracks. It is a read-only name
// query: no content is read, and the working tree is never consulted.
func (t *DiskTree) TrackedFiles() ([]string, error) {
	output, err := hostCommands.Output(hostCommands.Command("git", "-C", t.Dir, "ls-files", "-z", "--"))
	if err != nil {
		return nil, gitNameQueryError("tracked", err)
	}
	return gitNamePaths("tracked", output)
}

// IgnoredFiles lists every path under the repository that Git ignores. It is a
// read-only name query: an ignored file is named, never opened.
func (t *DiskTree) IgnoredFiles() ([]string, error) {
	output, err := hostCommands.Output(hostCommands.Command("git", "-C", t.Dir, "ls-files", "--others", "--ignored", "--exclude-standard", "-z", "--"))
	if err != nil {
		return nil, gitNameQueryError("ignored", err)
	}
	return gitNamePaths("ignored", output)
}

// gitNameQueryError names a failed name query without printing its output.
func gitNameQueryError(what string, err error) error {
	if exit, ok := errors.AsType[*exec.ExitError](err); ok {
		return fmt.Errorf("git refused the %s %w %d", what, errNameQueryWithStatus, exit.ExitCode())
	}
	return fmt.Errorf("%w %s names from Git: %s", errCouldNotReadThe, what, err.Error())
}

// gitNamePaths parses a NUL-separated name list into sorted, unique
// repository-relative paths. A path that escapes the repository is refused.
func gitNamePaths(what string, output []byte) ([]string, error) {
	if !utf8.Valid(output) {
		return nil, fmt.Errorf("the %s %w", what, errNamesFromGitContainA)
	}
	var paths []string
	for raw := range strings.SplitSeq(string(output), "\x00") {
		if raw == "" {
			continue
		}
		if !isRepositoryPath(raw) {
			return nil, fmt.Errorf("the %s %w `%s`", what, errNamesFromGitReturnAn, raw)
		}
		paths = append(paths, raw)
	}
	sort.Strings(paths)
	out := paths[:0]
	for _, path := range paths {
		if len(out) == 0 || out[len(out)-1] != path {
			out = append(out, path)
		}
	}
	return out, nil
}

// IndexedRegularFiles selects regular-file destinations from the Git index
// snapshot. Raw Git metadata decides: destination modes 100644 and 100755
// are included, while symlinks, gitlinks, and deletions are excluded.
func (t *DiskTree) IndexedRegularFiles() ([]string, error) {
	output, err := hostCommands.Output(hostCommands.Command("git", "-C", t.Dir, "diff", "--cached", "--raw",
		"-z", "--no-renames", "--no-ext-diff", "--no-textconv", "--"))
	if err != nil {
		if exit, ok := errors.AsType[*exec.ExitError](err); ok {
			return nil, fmt.Errorf("%w %d", errGitRefusedTheRegularFile, exit.ExitCode())
		}
		return nil, fmt.Errorf("%w: %s", errReadIndexedRegularFiles, err.Error())
	}
	return regularFilePaths(output)
}

// ChangedFiles lists the repository-relative paths changed between two
// already validated immutable commits. A pull-request gate receives only
// that reviewed selection, never the complete checkout.
func (t *DiskTree) ChangedFiles(base, head string) ([]string, error) {
	output, err := hostCommands.Output(hostCommands.Command("git", "-C", t.Dir, "diff", "--name-only", "-z",
		"--no-renames", "--end-of-options", base+".."+head))
	if err != nil {
		if _, ok := errors.AsType[*exec.ExitError](err); ok {
			return nil, errGitRefusedTheDeclaredChanged
		}
		return nil, fmt.Errorf("%w: %s", errCouldNotReadChangedFiles, err.Error())
	}
	if !utf8.Valid(output) {
		return nil, errGitUtf8ChangedPath
	}
	var paths []string
	for raw := range strings.SplitSeq(string(output), "\x00") {
		if raw == "" {
			continue
		}
		if !gitRepositoryPath(raw) {
			return nil, fmt.Errorf("%w `%s`", errGitReturnedAnEscapingChanged, raw)
		}
		paths = append(paths, raw)
	}
	sort.Strings(paths)
	out := paths[:0]
	for _, path := range paths {
		if len(out) == 0 || out[len(out)-1] != path {
			out = append(out, path)
		}
	}
	return out, nil
}

// ChangedRegularFiles selects regular-file destinations changed between two
// already validated immutable commits, by the same recorded-mode rule the
// index snapshot uses.
func (t *DiskTree) ChangedRegularFiles(base, head string) ([]string, error) {
	output, err := hostCommands.Output(hostCommands.Command("git", "-C", t.Dir, "diff", "--raw", "-z",
		"--no-renames", "--no-ext-diff", "--no-textconv",
		"--end-of-options", base+".."+head, "--"))
	if err != nil {
		if _, ok := errors.AsType[*exec.ExitError](err); ok {
			return nil, errGitRefusedTheDeclaredRegular
		}
		return nil, fmt.Errorf("%w: %s", errReadRangeRegularFiles, err.Error())
	}
	return regularFilePaths(output)
}

// ResolveGitRef resolves a repository-declared comparison ref to one
// immutable commit, for a pre-push update that creates a new ref and
// supplies no remote base object.
func (t *DiskTree) ResolveGitRef(reference string) (string, error) {
	if reference == "" || strings.HasPrefix(reference, "-") || strings.ContainsAny(reference, " \t\n\r\v\f") {
		return "", errTheDeclaredFallbackRefIs
	}
	output, err := hostCommands.Output(hostCommands.Command("git", "-C", t.Dir, "rev-parse", "--verify",
		"--end-of-options", reference+"^{commit}"))
	if err != nil {
		if _, ok := errors.AsType[*exec.ExitError](err); ok {
			return "", errTheDeclaredFallbackRefDoes
		}
		return "", fmt.Errorf("%w: %s", errCouldNotResolveTheDeclared, err.Error())
	}
	if !utf8.Valid(output) {
		return "", errGitUtf8FallbackCommit
	}
	commit := strings.TrimSpace(string(output))
	if strings.ContainsFunc(commit, func(character rune) bool { return !isHexDigit(character) }) {
		return "", errGitReturnedAnInvalidFallback
	}
	return commit, nil
}

// isHexDigit reports whether a character is a hexadecimal digit of either
// case.
func isHexDigit(character rune) bool {
	return character >= '0' && character <= '9' || character >= 'a' && character <= 'f' || character >= 'A' && character <= 'F'
}

// CommitMessages reads the non-merge commit-message text for one already
// validated immutable range. A pull-request gate consumes the same semantic
// message input as the commit-msg hook, from the reviewed range instead.
func (t *DiskTree) CommitMessages(base, head string) (string, error) {
	output, err := hostCommands.Output(hostCommands.Command("git", "-C", t.Dir, "log", "--format=%B",
		"--no-merges", "--end-of-options", base+".."+head))
	if err != nil {
		if _, ok := errors.AsType[*exec.ExitError](err); ok {
			return "", errGitRefusedTheDeclaredCommit
		}
		return "", fmt.Errorf("%w: %s", errCouldNotReadCommitMessages, err.Error())
	}
	if !utf8.Valid(output) {
		return "", errGitReturnedNonUtf8
	}
	return string(output), nil
}

// HookMessageFile reads the one message file Git assigned to the current
// commit-msg hook. The supplied path must be Git's canonical
// COMMIT_EDITMSG; any other path is refused, never followed elsewhere.
func (t *DiskTree) HookMessageFile(path string) (string, *TreeError) {
	output, err := hostCommands.Output(hostCommands.Command("git", "-C", t.Dir, "rev-parse",
		"--path-format=absolute", "--git-path", "COMMIT_EDITMSG"))
	if err != nil {
		if _, ok := errors.AsType[*exec.ExitError](err); ok {
			return "", &TreeError{Kind: application.ReadUnreadable, Reason: "the Git hook message-file boundary is unavailable"}
		}
		return "", &TreeError{Kind: application.ReadUnreadable, Reason: "the Git hook message-file boundary is unavailable: " + err.Error()}
	}
	if !utf8.Valid(output) {
		return "", &TreeError{Kind: application.ReadUnreadable, Reason: "the Git hook message-file boundary returned a non-UTF-8 path"}
	}
	canonical := strings.TrimSpace(string(output))
	if !filepath.IsAbs(canonical) {
		return "", &TreeError{Kind: application.ReadUnreadable, Reason: "the Git hook message-file boundary returned a relative path"}
	}
	supplied := path
	if !filepath.IsAbs(supplied) {
		supplied = filepath.Join(t.Dir, filepath.FromSlash(path))
	}
	if supplied != canonical {
		return "", &TreeError{Kind: application.ReadUnreadable, Reason: "the supplied path is not Git's canonical COMMIT_EDITMSG"}
	}
	data, err := hostFiles.ReadFile(canonical)
	if err != nil {
		if os.IsNotExist(err) {
			return "", &TreeError{Kind: application.ReadMissing, Reason: path + ": no such file"}
		}
		return "", &TreeError{Kind: application.ReadUnreadable, Reason: path + ": " + err.Error()}
	}
	if !utf8.Valid(data) {
		return "", &TreeError{Kind: application.ReadNotText, Reason: path + ": holds no text"}
	}
	return string(data), nil
}

// gitRepositoryPath reports whether a Git-returned path stays inside the
// repository: non-empty, never absolute, and no empty, current, or parent
// segment. A record Git cannot place inside the root is refused rather than
// projected into a child.
func gitRepositoryPath(path string) bool {
	if path == "" || strings.HasPrefix(path, "/") {
		return false
	}
	for segment := range strings.SplitSeq(path, "/") {
		if segment == "" || segment == "." || segment == ".." {
			return false
		}
	}
	return true
}

// DiskEnvironmentStore is the only write boundary environment init, backup,
// and restore hold. It stages every byte before installing, and preserves an
// overwritten target until its replacement is durable.
type DiskEnvironmentStore struct{}

// Create installs declared targets that do not exist yet.
func (DiskEnvironmentStore) Create(root string, files []application.EnvironmentFile) error {
	seen := make(map[string]bool, len(files))
	contents := make(map[string]string, len(files))
	for _, file := range files {
		if seen[file.Path] {
			return fmt.Errorf("%w `%s`", errDuplicateEnvironmentTarget, file.Path)
		}
		seen[file.Path] = true
		contents[file.Path] = file.Contents
	}
	return installEnvironmentFiles(root, contents)
}

// Restore installs declared targets, replacing existing ones only when each
// file was planned with replacement authorized.
func (DiskEnvironmentStore) Restore(root string, files []application.EnvironmentRestoreFile) error {
	desired := make(map[string]restoreDesired, len(files))
	for _, file := range files {
		if _, ok := desired[file.Path]; ok {
			return fmt.Errorf("%w `%s`", errDuplicateEnvironmentTarget, file.Path)
		}
		desired[file.Path] = restoreDesired{contents: file.Contents, replace: file.Replace}
	}
	return restoreEnvironmentFiles(root, desired)
}

// restoreDesired is one staged restore: the backup bytes and whether an
// existing target may be replaced by them.
type restoreDesired struct {
	contents string
	replace  bool
}

func environmentRoot(root string) error {
	info, err := hostFiles.Lstat(root)
	if err != nil {
		return fmt.Errorf("%w: %s", errCannotInspectEnvironmentRoot, err.Error())
	}
	if !info.IsDir() || info.Mode()&fs.ModeSymlink != 0 {
		return errTheRepositoryRootIsNot
	}
	return nil
}

func installEnvironmentFiles(root string, files map[string]string) (err error) {
	ordered, err := orderedEnvironmentTargets(root, files)
	if err != nil {
		return err
	}
	stage, err := hostFiles.MkdirTemp(root, ".rhino-environment-transaction-*")
	if err != nil {
		return fmt.Errorf("%w: %s", errCannotStageEnvironmentTransaction, err.Error())
	}
	defer func() { err = finishStage(err, stage) }()
	for _, path := range ordered {
		if err := stageEnvironmentFile(stage, path, files[path]); err != nil {
			return err
		}
	}
	var installed []string
	for _, path := range ordered {
		if err := installEnvironmentFile(root, stage, path); err != nil {
			return failWithRollback(err, removeEnvironmentFiles(root, installed))
		}
		installed = append(installed, path)
	}
	return nil
}

// installEnvironmentFile moves one staged file to a target that must not
// exist yet.
func installEnvironmentFile(root, stage, path string) error {
	target := filepath.Join(root, filepath.FromSlash(path))
	if err := hostFiles.MkdirAll(filepath.Dir(target), directoryMode); err != nil {
		return fmt.Errorf("%w `%s`: %s", errCannotCreateEnvironmentParent, path, err.Error())
	}
	if err := ensureEnvironmentPathIsSafe(root, path); err != nil {
		return err
	}
	if _, err := hostFiles.Lstat(target); err == nil {
		return fmt.Errorf("%w `%s` already exists", errEnvironmentTarget, path)
	}
	if err := hostFiles.Rename(filepath.Join(stage, filepath.FromSlash(path)), target); err != nil {
		return fmt.Errorf("%w `%s`: %s", errCannotInstallEnvironmentTarget, path, err.Error())
	}
	return nil
}

// finishStage removes the staging directory a transaction created. A failed
// removal is joined to the transaction's result, so a leftover is never silent.
func finishStage(failure error, stage string) error {
	removal := hostFiles.RemoveAll(stage)
	if removal == nil {
		return failure
	}
	return errors.Join(failure, fmt.Errorf("cannot remove staging directory `%s`: %w", stage, removal))
}

// finishStagedFile removes a temporary file that was not installed. A file that
// is already gone is the outcome the removal wants, so only a failed removal of
// a file that is still there is joined to the failure that left it behind.
func finishStagedFile(failure error, name string) error {
	removal := hostFiles.Remove(name)
	if removal == nil || errors.Is(removal, fs.ErrNotExist) {
		return failure
	}
	return errors.Join(failure, fmt.Errorf("cannot remove staging file `%s`: %w", name, removal))
}

// failWithRollback reports a failed transaction. A rollback that did not finish
// leaves the environment partly changed, so its failure is joined to the report.
func failWithRollback(failure, rollback error) error {
	if rollback == nil {
		return failure
	}
	return errors.Join(failure, fmt.Errorf("rollback incomplete, so the tree may be partly changed: %w", rollback))
}

func restoreEnvironmentFiles(root string, files map[string]restoreDesired) (err error) {
	ordered, err := orderedEnvironmentTargets(root, files)
	if err != nil {
		return err
	}
	stage, err := hostFiles.MkdirTemp(root, ".rhino-environment-transaction-*")
	if err != nil {
		return fmt.Errorf("%w: %s", errCannotStageEnvironmentTransaction, err.Error())
	}
	defer func() { err = finishStage(err, stage) }()
	desired := filepath.Join(stage, "desired")
	if err := hostFiles.Mkdir(desired, directoryMode); err != nil {
		return fmt.Errorf("%w: %s", errCannotStageEnvironmentRestore, err.Error())
	}
	for _, path := range ordered {
		if err := stageEnvironmentFile(desired, path, files[path].contents); err != nil {
			return err
		}
	}
	backups := filepath.Join(stage, "backups")
	if err := hostFiles.Mkdir(backups, directoryMode); err != nil {
		return fmt.Errorf("%w: %s", errCannotPrepareEnvironmentRollback, err.Error())
	}
	restore := &environmentRestore{root: root, desired: desired, backups: backups, files: files, done: nil}
	for index, path := range ordered {
		if err := restore.install(index, path); err != nil {
			return err
		}
	}
	return nil
}

// orderedEnvironmentTargets checks the environment root, and returns the
// target paths in order once every one is a normal path.
func orderedEnvironmentTargets[V any](root string, files map[string]V) ([]string, error) {
	if environmentErr := environmentRoot(root); environmentErr != nil {
		return nil, environmentErr
	}
	ordered := slices.Sorted(maps.Keys(files))
	for _, path := range ordered {
		if !isNormalPath(path) {
			return nil, fmt.Errorf("%w `%s`", errInvalidEnvironmentTarget, path)
		}
	}
	return ordered, nil
}

// environmentRestore installs staged environment files, preserving each
// target it replaces so a failure can roll every install back.
type environmentRestore struct {
	root    string
	desired string
	backups string
	files   map[string]restoreDesired
	done    []restoredTarget
}

// restoredTarget is one installed target and the backup of what it
// replaced, if anything.
type restoredTarget struct {
	target string
	backup string
}

// rollback removes every installed target, newest first, and returns each
// backup.
func (restore *environmentRestore) rollback() error {
	var failures []error
	for _, done := range slices.Backward(restore.done) {
		failures = append(failures, hostFiles.Remove(done.target))
		if done.backup != "" {
			failures = append(failures, hostFiles.Rename(done.backup, done.target))
		}
	}
	return errors.Join(failures...)
}

// install installs one staged file. A target that is a link or a
// directory, or that exists when the restore may not replace it, rolls the
// restore back.
func (restore *environmentRestore) install(index int, path string) error {
	target := filepath.Join(restore.root, filepath.FromSlash(path))
	if err := hostFiles.MkdirAll(filepath.Dir(target), directoryMode); err != nil {
		return failWithRollback(fmt.Errorf("%w `%s`: %s", errCannotCreateEnvironmentParent, path, err.Error()), restore.rollback())
	}
	if err := ensureEnvironmentPathIsSafe(restore.root, path); err != nil {
		return failWithRollback(err, restore.rollback())
	}
	backup, err := restore.preserve(index, path, target)
	if err != nil {
		return failWithRollback(err, restore.rollback())
	}
	if err := hostFiles.Rename(filepath.Join(restore.desired, filepath.FromSlash(path)), target); err != nil {
		var undo error
		if backup != "" {
			undo = hostFiles.Rename(backup, target)
		}
		return failWithRollback(fmt.Errorf("%w `%s`: %s", errCannotRestoreEnvironmentTarget, path, err.Error()),
			errors.Join(undo, restore.rollback()))
	}
	restore.done = append(restore.done, restoredTarget{target: target, backup: backup})
	return nil
}

// preserve moves an existing target aside and names its backup; a target
// that is absent needs none.
func (restore *environmentRestore) preserve(index int, path, target string) (string, error) {
	info, err := hostFiles.Lstat(target)
	if err == nil {
		return restore.preserveExisting(index, path, target, info)
	}
	return "", nil
}

// preserveExisting moves an existing regular target aside, when the restore
// may replace it.
func (restore *environmentRestore) preserveExisting(index int, path, target string, info fs.FileInfo) (string, error) {
	if info.Mode()&fs.ModeSymlink != 0 || info.IsDir() {
		return "", fmt.Errorf("environment target `%s` %w", path, errIsNotARegularNon)
	}
	if !restore.files[path].replace {
		return "", fmt.Errorf("%w `%s` already exists", errEnvironmentTarget, path)
	}
	backup := filepath.Join(restore.backups, strconv.Itoa(index))
	if err := hostFiles.Rename(target, backup); err != nil {
		return "", fmt.Errorf("%w `%s`: %s", errCannotPreserveEnvironmentTarget, path, err.Error())
	}
	return backup, nil
}

func stageEnvironmentFile(stage, path, contents string) error {
	staged := filepath.Join(stage, filepath.FromSlash(path))
	if err := hostFiles.MkdirAll(filepath.Dir(staged), directoryMode); err != nil {
		return fmt.Errorf("%w `%s`: %s", errCannotStageEnvironmentTarget, path, err.Error())
	}
	file, err := hostFiles.OpenFile(staged, os.O_WRONLY|os.O_CREATE|os.O_EXCL, privateFileMode)
	if err != nil {
		return fmt.Errorf("%w `%s`: %s", errCannotCreateEnvironmentStage, path, err.Error())
	}
	if _, err := file.WriteString(contents); err != nil {
		return errors.Join(fmt.Errorf("%w `%s`: %s", errCannotWriteEnvironmentStage, path, err.Error()), file.Close())
	}
	if err := file.Sync(); err != nil {
		return errors.Join(fmt.Errorf("%w `%s`: %s", errCannotSyncEnvironmentStage, path, err.Error()), file.Close())
	}
	return file.Close()
}

func removeEnvironmentFiles(root string, installed []string) error {
	var failures []error
	for _, i := range slices.Backward(installed) {
		if err := hostFiles.Remove(filepath.Join(root, filepath.FromSlash(i))); err != nil {
			failures = append(failures, err)
		}
	}
	return errors.Join(failures...)
}

// ensureEnvironmentPathIsSafe refuses a target crossing a filesystem link,
// checked component by component from the link itself, never by following it.
func ensureEnvironmentPathIsSafe(root, relative string) error {
	current := root
	for segment := range strings.SplitSeq(relative, "/") {
		current = filepath.Join(current, segment)
		if info, err := hostFiles.Lstat(current); err == nil && info.Mode()&fs.ModeSymlink != 0 {
			return fmt.Errorf("environment target `%s` %w", relative, errCrossesASymbolicLink)
		}
	}
	return nil
}

func isNormalPath(path string) bool {
	trimmed := strings.Trim(path, "/")
	if trimmed == "" {
		return false
	}
	for segment := range strings.SplitSeq(trimmed, "/") {
		if segment == "" || segment == "." || segment == ".." || strings.ContainsRune(segment, '\\') {
			return false
		}
	}
	return true
}

func isRepositoryPath(path string) bool {
	if strings.HasPrefix(path, "/") || strings.TrimSpace(path) == "" {
		return false
	}
	depth := 0
	for segment := range strings.SplitSeq(path, "/") {
		switch segment {
		case "..":
			depth--
		case ".", "":
		default:
			depth++
		}
		if depth < 0 {
			return false
		}
	}
	return true
}

func leavesRoot(path string) bool {
	if strings.HasPrefix(path, "/") || strings.TrimSpace(path) == "" {
		return true
	}
	depth := 0
	for segment := range strings.SplitSeq(path, "/") {
		switch segment {
		case "..":
			depth--
		case ".", "":
		default:
			depth++
		}
		if depth < 0 {
			return true
		}
	}
	return false
}
