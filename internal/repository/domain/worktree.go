package domain

import (
	"path"
	"strings"
)

// LinkedPrimaryRoot names the primary checkout a linked worktree belongs to. It reports false when the worktree is not
// a linked worktree that RHINO can recognise. worktree is the absolute worktree root, gitFile the text of its .git
// file, and readText reads a file by path, reporting false when the file is absent.
//
// The layout git writes is recognised only when every link agrees: the .git file names <common>/worktrees/<name>; the
// common directory's base name is .git; the git directory's commondir names that common directory; and the git
// directory's back-link names <worktree>/.git. Each link may be absolute or relative, as git writes it with
// --relative-paths. A bare repository in a directory not named .git, a separate git directory not named .git, a
// submodule, or a link that does not agree fails one of these checks, so no file is read from it. A bare repository
// cloned into a directory named .git passes them: its parent directory then counts as the primary checkout.
func LinkedPrimaryRoot(worktree, gitFile string, readText func(file string) (string, bool)) (string, bool) {
	if !path.IsAbs(worktree) {
		return "", false
	}
	gitdir, ok := linkedGitDir(worktree, gitFile)
	if !ok {
		return "", false
	}
	common, ok := linkedCommonDir(gitdir, readText)
	if !ok || !linksBack(worktree, gitdir, readText) {
		return "", false
	}
	return path.Dir(common), true
}

// absoluteUnder resolves a path against a base unless it is already
// absolute.
func absoluteUnder(base, name string) string {
	if !path.IsAbs(name) {
		name = path.Join(base, name)
	}
	return path.Clean(name)
}

// linkedGitDir reads the git directory a worktree's .git file names; it has
// to sit in a worktrees directory.
func linkedGitDir(worktree, gitFile string) (string, bool) {
	const prefix = "gitdir:"
	line := strings.TrimSpace(gitFile)
	if !strings.HasPrefix(line, prefix) {
		return "", false
	}
	gitdir := strings.TrimSpace(strings.TrimPrefix(line, prefix))
	if gitdir == "" {
		return "", false
	}
	gitdir = absoluteUnder(worktree, gitdir)
	if path.Base(path.Dir(gitdir)) != "worktrees" {
		return "", false
	}
	return gitdir, true
}

// linkedCommonDir reads the common directory the git directory names; it has
// to be the .git directory that holds the worktrees directory.
func linkedCommonDir(gitdir string, readText func(file string) (string, bool)) (string, bool) {
	text, found := readText(path.Join(gitdir, "commondir"))
	if !found {
		return "", false
	}
	common := strings.TrimSpace(text)
	if common == "" {
		return "", false
	}
	common = absoluteUnder(gitdir, common)
	if path.Base(common) != ".git" || path.Dir(path.Dir(gitdir)) != common {
		return "", false
	}
	return common, true
}

// linksBack reports whether the git directory's back-link names the
// worktree. git worktree --relative-paths writes it relative to the git
// directory.
func linksBack(worktree, gitdir string, readText func(file string) (string, bool)) bool {
	back, found := readText(path.Join(gitdir, "gitdir"))
	return found && absoluteUnder(gitdir, strings.TrimSpace(back)) == path.Join(worktree, ".git")
}
