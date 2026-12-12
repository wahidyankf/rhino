package application

import (
	"encoding/json"
	"errors"
	"fmt"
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

// contextList prints the machine-local context that applies to this machine. With example set, it reads the
// tracked example file instead, so the same validation runs over it.
func contextList(document *config.Document, tree Tree, example bool, format Format) Outcome {
	file, trackedExample, declared, err := document.LocalContextFiles()
	if err != nil {
		return RefuseWith(format, domain.ConfigUnusable, err.Error())
	}
	if !declared {
		return RefuseWith(format, domain.ConfigUndeclared,
			config.Path+": context is not declared, and RHINO holds no default for it")
	}
	name := file
	if example {
		name = trackedExample
	}
	identity, identified := tree.(MachineIdentity)
	data, done := readContextFile(tree, name, example, identified, format)
	if done != nil {
		return *done
	}
	local, err := config.DecodeLocalContext(name, data)
	if err != nil {
		return RefuseWith(format, domain.ConfigUnusable, err.Error())
	}
	host, err := identity.MachineHostname()
	if err != nil {
		return RefuseWith(format, domain.RepositoryUnusable,
			"context list refused: this machine's hostname cannot be read")
	}
	return renderContext(selectContext(local, shortHostname(host)), format)
}

// readContextFile reads the context file, or its tracked example, from a
// tree that can name its machine. A missing local file lists no context; a
// missing example refuses. The outcome is non-nil when the listing ends
// here.
func readContextFile(tree Tree, name string, example, identified bool, format Format) ([]byte, *Outcome) {
	data, readable, err := readDeclaredLocalFile(tree, name, !example)
	if !readable || !identified {
		return nil, new(RefuseWith(format, domain.RepositoryUnusable,
			"context list refused: this tree has no machine-local file boundary"))
	}
	switch {
	case errors.Is(err, ErrLocalFileMissing) && example:
		return nil, new(RefuseWith(format, domain.FileUnreadable, name+": the tracked example is absent"))
	case errors.Is(err, ErrLocalFileMissing):
		return nil, new(contextNone(format))
	case err != nil:
		return nil, new(RefuseWith(format, domain.FileUnreadable, name+": "+localFileReason(err)))
	}
	return data, nil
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

const contextReminder = "reminder: an entry with access read_only is for reading; never write to its path."

// renderContext prints one listing as text or as the schema-1 JSON document.
func renderContext(view contextView, format Format) Outcome {
	if format == JSON {
		return contextJSON(view)
	}
	var out strings.Builder
	fmt.Fprintf(&out, "projects_root: %s\n", valueOrNone(view.root))
	fmt.Fprintf(&out, "self: %s\n", valueOrNone(view.self))
	if len(view.entries) == 0 {
		out.WriteString("contexts: none\n")
	} else {
		out.WriteString("contexts:\n")
	}
	for _, entry := range view.entries {
		fmt.Fprintf(&out, "- %s [%s]\n", entry.Name, entry.Access)
		fmt.Fprintf(&out, "  when_to_use: %s\n", entry.WhenToUse)
		fmt.Fprintf(&out, "  path: %s\n", entry.Path)
		for _, note := range entry.Notes {
			fmt.Fprintf(&out, "  note: %s\n", note)
		}
	}
	if len(view.machines) == 0 {
		out.WriteString("machines: none\n")
	} else {
		out.WriteString("machines:\n")
	}
	for _, machine := range view.machines {
		fmt.Fprintf(&out, "- %s\n", machine.Name)
		fmt.Fprintf(&out, "  when_to_use: %s\n", machine.WhenToUse)
		fmt.Fprintf(&out, "  ssh: %s\n", machine.SSH)
		fmt.Fprintf(&out, "  path: %s\n", machine.Path)
		for _, note := range machine.Notes {
			fmt.Fprintf(&out, "  note: %s\n", note)
		}
	}
	out.WriteString(contextReminder + "\n")
	return Clean(out.String())
}

func valueOrNone(value string) string {
	if value == "" {
		return "none"
	}
	return value
}

// contextNone reports a missing local file, which is not an error.
func contextNone(format Format) Outcome {
	if format == JSON {
		return contextJSON(contextView{})
	}
	return Clean("context: none\n")
}

// contextDocument is the schema-1 JSON listing. Every list is present, empty when it has no entry.
type contextDocument struct {
	Command       string        `json:"command"`
	Contexts      []contextItem `json:"contexts"`
	Machines      []machineItem `json:"machines"`
	ProjectsRoot  string        `json:"projectsRoot"`
	SchemaVersion int           `json:"schemaVersion"`
	Self          string        `json:"self"`
	Status        string        `json:"status"`
}

type contextItem struct {
	Access    string   `json:"access"`
	Name      string   `json:"name"`
	Notes     []string `json:"notes"`
	Path      string   `json:"path"`
	WhenToUse string   `json:"whenToUse"`
}

type machineItem struct {
	Name      string   `json:"name"`
	Notes     []string `json:"notes"`
	Path      string   `json:"path"`
	SSH       string   `json:"ssh"`
	WhenToUse string   `json:"whenToUse"`
}

// contextJSON renders the listing as one JSON document. A view with no entries and no root is the none status.
func contextJSON(view contextView) Outcome {
	document := contextDocument{
		Command:       commandContextList,
		Contexts:      []contextItem{},
		Machines:      []machineItem{},
		ProjectsRoot:  view.root,
		SchemaVersion: 1,
		Self:          view.self,
		Status:        "listed",
	}
	if view.root == "" && view.self == "" && len(view.entries) == 0 && len(view.machines) == 0 {
		document.Status = "none"
	}
	for _, entry := range view.entries {
		document.Contexts = append(document.Contexts, contextItem{
			Access: entry.Access, Name: entry.Name, Notes: nonNil(entry.Notes),
			Path: entry.Path, WhenToUse: entry.WhenToUse,
		})
	}
	for _, machine := range view.machines {
		document.Machines = append(document.Machines, machineItem{
			Name: machine.Name, Notes: nonNil(machine.Notes), Path: machine.Path,
			SSH: machine.SSH, WhenToUse: machine.WhenToUse,
		})
	}
	body, err := json.Marshal(document)
	if err != nil {
		return RefuseWith(JSON, domain.RepositoryUnusable, "context list cannot render its listing")
	}
	return Clean(string(body) + "\n")
}

func nonNil(values []string) []string {
	if values == nil {
		return []string{}
	}
	return values
}
