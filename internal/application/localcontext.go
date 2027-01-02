package application

import (
	"errors"
	"path"
	"strings"

	"github.com/wahidyankf/rhino/internal/application/config"
	"github.com/wahidyankf/rhino/internal/domain"
)

// LocalFileLimit is the largest machine-local file the context list reads.
const LocalFileLimit = 64 * 1024

// The refusals a machine-local file read can end with. A missing file is not a refusal: the context list reports
// none and exits 0.
var (
	ErrLocalFileMissing    = errors.New("local file is absent")
	ErrLocalFileUnsafe     = errors.New("local file is not a regular file")
	ErrLocalFileTooLarge   = errors.New("local file is larger than the limit")
	ErrLocalFileUnreadable = errors.New("local file cannot be read")
	ErrLocalFileNotOwned   = errors.New("local file is not owned by the current user")
	ErrLocalFileWritable   = errors.New("local file is group- or other-writable")
)

// LocalFileReader is the read boundary the context list holds: one declared machine-local file at the repository
// root. Reads never follow a link.
type LocalFileReader interface {
	ReadLocalFile(name string) ([]byte, error)
}

// PrimaryLocalFileReader reads the declared machine-local file from the primary checkout of a linked worktree. It
// answers absent unless the worktree names a primary checkout that holds repo-config.yml, and it refuses a primary file
// that the current user does not own or that anyone but the owner can write.
type PrimaryLocalFileReader interface {
	ReadPrimaryLocalFile(name string) ([]byte, error)
}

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

// MachineIdentity answers the operating-system hostname of this machine, unchanged by any environment variable.
type MachineIdentity interface {
	MachineHostname() (string, error)
}

// listContext reads the machine-local context that applies to this machine. With example set, it reads the
// tracked example file instead, so the same validation runs over it. The second result is false when there is
// no view: on a refusal, or when there is no local file, which is not an error.
func listContext(document *config.Document, tree Tree, example bool) (contextView, bool, *harnessRefusal) {
	file, trackedExample, declared, err := document.LocalContextFiles()
	if err != nil {
		return contextView{}, false, harnessFault(domain.ConfigUnusable, err.Error())
	}
	if !declared {
		return contextView{}, false, harnessFault(domain.ConfigUndeclared,
			config.Path+": context is not declared, and RHINO holds no default for it")
	}
	name := file
	if example {
		name = trackedExample
	}
	identity, identified := tree.(MachineIdentity)
	data, found, refused := readContextFile(tree, name, example, identified)
	if !found {
		return contextView{}, false, refused
	}
	local, err := config.DecodeLocalContext(name, data)
	if err != nil {
		return contextView{}, false, harnessFault(domain.ConfigUnusable, err.Error())
	}
	host, err := identity.MachineHostname()
	if err != nil {
		return contextView{}, false, harnessFault(domain.RepositoryUnusable,
			"context list refused: this machine's hostname cannot be read")
	}
	return selectContext(local, shortHostname(host)), true, nil
}

// readContextFile reads the context file, or its tracked example, from a
// tree that can name its machine. A missing local file lists no context, so
// found is false with no refusal; a missing example refuses.
func readContextFile(tree Tree, name string, example, identified bool) ([]byte, bool, *harnessRefusal) {
	data, readable, err := readDeclaredLocalFile(tree, name, !example)
	if !readable || !identified {
		return nil, false, harnessFault(domain.RepositoryUnusable,
			"context list refused: this tree has no machine-local file boundary")
	}
	switch {
	case errors.Is(err, ErrLocalFileMissing) && example:
		return nil, false, harnessFault(domain.FileUnreadable, name+": the tracked example is absent")
	case errors.Is(err, ErrLocalFileMissing):
		return nil, false, nil
	case err != nil:
		return nil, false, harnessFault(domain.FileUnreadable, name+": "+localFileReason(err))
	}
	return data, true, nil
}

// contextView is what one machine sees of a decoded local file.
type contextView struct {
	root     string
	self     string
	entries  []config.LocalContextEntry
	machines []config.LocalMachine
}

// selectContext keeps the entries that apply to host. The machine that names host is this machine: it is
// reported as self and is never a dispatch target.
func selectContext(local *config.LocalContext, host string) contextView {
	view := contextView{root: local.ProjectsRoot}
	for _, entry := range local.Contexts {
		if appliesTo(entry.Hosts, host) {
			view.entries = append(view.entries, entry)
		}
	}
	for _, machine := range local.Machines {
		if machine.Hostname != "" && strings.EqualFold(machine.Hostname, host) {
			if view.self == "" {
				view.self = machine.Name
			}
			continue
		}
		if appliesTo(machine.Hosts, host) {
			view.machines = append(view.machines, machine)
		}
	}
	return view
}

// appliesTo reports whether an entry limited to hosts applies to host. An entry with no hosts applies everywhere.
func appliesTo(hosts []string, host string) bool {
	if len(hosts) == 0 {
		return true
	}
	for _, listed := range hosts {
		if strings.EqualFold(listed, host) {
			return true
		}
	}
	return false
}

// shortHostname drops the domain from an operating-system hostname and lowers its case, the form every machine
// name is compared in.
func shortHostname(host string) string {
	if cut := strings.Index(host, "."); cut >= 0 {
		host = host[:cut]
	}
	return strings.ToLower(host)
}
