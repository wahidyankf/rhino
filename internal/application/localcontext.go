package application

import (
	"errors"
	"strings"

	"github.com/wahidyankf/rhino/internal/application/config"
	repositoryapp "github.com/wahidyankf/rhino/internal/repository/application"
	repository "github.com/wahidyankf/rhino/internal/repository/domain"
)

// LocalFileLimit is the repository kernel's limit on a machine-local file, under the name this package's code uses.
const LocalFileLimit = repositoryapp.LocalFileLimit

// The refusals a machine-local file read can end with.
var (
	ErrLocalFileMissing    = repositoryapp.ErrLocalFileMissing
	ErrLocalFileUnsafe     = repositoryapp.ErrLocalFileUnsafe
	ErrLocalFileTooLarge   = repositoryapp.ErrLocalFileTooLarge
	ErrLocalFileUnreadable = repositoryapp.ErrLocalFileUnreadable
	ErrLocalFileNotOwned   = repositoryapp.ErrLocalFileNotOwned
	ErrLocalFileWritable   = repositoryapp.ErrLocalFileWritable
)

// The types below are the repository kernel's read ports that the context list holds.
type (
	// LocalFileReader reads a machine-local file at the repository root.
	LocalFileReader = repositoryapp.LocalFileReader
	// PrimaryLocalFileReader reads it from the primary checkout of a linked worktree.
	PrimaryLocalFileReader = repositoryapp.PrimaryLocalFileReader
)

// MachineIdentity answers the operating-system hostname of this machine, unchanged by any environment variable.
type MachineIdentity interface {
	MachineHostname() (string, error)
}

// ListContext reads the machine-local context that applies to this machine. With example set, it reads the
// tracked example file instead, so the same validation runs over it. The second result is false when there is
// no view: on a refusal, or when there is no local file, which is not an error.
func ListContext(document *config.Document, tree Tree, example bool) (ContextView, bool, *HarnessRefusal) {
	file, trackedExample, declared, err := document.LocalContextFiles()
	if err != nil {
		return ContextView{}, false, harnessFault(repository.ConfigUnusable, err.Error())
	}
	if !declared {
		return ContextView{}, false, harnessFault(repository.ConfigUndeclared,
			config.Path+": context is not declared, and RHINO holds no default for it")
	}
	name := file
	if example {
		name = trackedExample
	}
	identity, identified := tree.(MachineIdentity)
	data, found, refused := readContextFile(tree, name, example, identified)
	if !found {
		return ContextView{}, false, refused
	}
	local, err := config.DecodeLocalContext(name, data)
	if err != nil {
		return ContextView{}, false, harnessFault(repository.ConfigUnusable, err.Error())
	}
	host, err := identity.MachineHostname()
	if err != nil {
		return ContextView{}, false, harnessFault(repository.RepositoryUnusable,
			"context list refused: this machine's hostname cannot be read")
	}
	return selectContext(local, shortHostname(host)), true, nil
}

// readContextFile reads the context file, or its tracked example, from a
// tree that can name its machine. A missing local file lists no context, so
// found is false with no refusal; a missing example refuses.
func readContextFile(tree Tree, name string, example, identified bool) ([]byte, bool, *HarnessRefusal) {
	data, readable, err := readDeclaredLocalFile(tree, name, !example)
	if !readable || !identified {
		return nil, false, harnessFault(repository.RepositoryUnusable,
			"context list refused: this tree has no machine-local file boundary")
	}
	switch {
	case errors.Is(err, ErrLocalFileMissing) && example:
		return nil, false, harnessFault(repository.FileUnreadable, name+": the tracked example is absent")
	case errors.Is(err, ErrLocalFileMissing):
		return nil, false, nil
	case err != nil:
		return nil, false, harnessFault(repository.FileUnreadable, name+": "+localFileReason(err))
	}
	return data, true, nil
}

// ContextView is what one machine sees of a decoded local file.
type ContextView struct {
	Root     string
	Self     string
	Entries  []config.LocalContextEntry
	Machines []config.LocalMachine
}

// selectContext keeps the entries that apply to host. The machine that names host is this machine: it is
// reported as self and is never a dispatch target.
func selectContext(local *config.LocalContext, host string) ContextView {
	view := ContextView{Root: local.ProjectsRoot}
	for _, entry := range local.Contexts {
		if appliesTo(entry.Hosts, host) {
			view.Entries = append(view.Entries, entry)
		}
	}
	for _, machine := range local.Machines {
		if machine.Hostname != "" && strings.EqualFold(machine.Hostname, host) {
			if view.Self == "" {
				view.Self = machine.Name
			}
			continue
		}
		if appliesTo(machine.Hosts, host) {
			view.Machines = append(view.Machines, machine)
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
