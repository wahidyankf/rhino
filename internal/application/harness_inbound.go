// The output of the harness commands: each function runs one use case and
// renders what it returns in the format the invocation asked for.

package application

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/wahidyankf/rhino/internal/application/config"
	repository "github.com/wahidyankf/rhino/internal/repository/domain"
)

func harnessValidate(document *config.Document, tree Tree, format Format) Outcome {
	validation, refused := checkHarness(document, tree)
	if refused != nil {
		return renderHarnessRefusal(refused, format)
	}
	outcome := harnessClean(format, "canonical adapter validation is clean")
	if len(validation.differences) != 0 {
		outcome = harnessFindings(format, validation.differences)
	}
	return harnessAnnotated(outcome, nil, validation.notes)
}

func harnessGenerate(document *config.Document, tree Tree, adapters AdapterStore, models ModelResolver, localOnly bool, format Format) Outcome {
	annotations, refused := generateHarness(document, tree, adapters, models, localOnly)
	if refused != nil {
		return renderHarnessRefusal(refused, format)
	}
	outcome := harnessClean(format, "canonical adapter generation is current")
	return harnessAnnotated(outcome, annotations.warnings, annotations.notes)
}

// contextList prints the machine-local context that applies to this machine.
func contextList(document *config.Document, tree Tree, example bool, format Format) Outcome {
	view, found, refused := listContext(document, tree, example)
	switch {
	case refused != nil:
		return renderHarnessRefusal(refused, format)
	case !found:
		return contextNone(format)
	}
	return renderContext(view, format)
}

// renderHarnessRefusal renders a refused run after what it had already noted.
func renderHarnessRefusal(refused *harnessRefusal, format Format) Outcome {
	outcome := RefuseWith(format, refused.code, refused.message)
	return harnessAnnotated(outcome, refused.annotations.warnings, refused.annotations.notes)
}

// harnessAnnotated puts a run's warnings and notes ahead of its own standard error.
func harnessAnnotated(outcome Outcome, warnings, notes []string) Outcome {
	var out strings.Builder
	for _, warning := range warnings {
		out.WriteString("[harness-adapters] warning: " + warning + "\n")
	}
	for _, note := range notes {
		out.WriteString("[harness-adapters] note: " + note + "\n")
	}
	outcome.Stderr = out.String() + outcome.Stderr
	return outcome
}

// harnessClean renders a run with nothing to report.
func harnessClean(format Format, message string) Outcome {
	if format == JSON {
		return Clean(fmt.Sprintf("{\"schemaVersion\":1,\"command\":\"harness-adapters\",\"status\":\"clean\",\"message\":%s}\n",
			repository.Quote(message)))
	}
	return Clean("[harness-adapters] " + message + "\n")
}

// harnessFindings renders the differing adapters: exit status 1.
func harnessFindings(format Format, differences []string) Outcome {
	if format == JSON {
		quoted := make([]string, 0, len(differences))
		for _, difference := range differences {
			quoted = append(quoted, repository.Quote(difference))
		}
		return Outcome{ExitCode: 1, Stdout: fmt.Sprintf(
			"{\"schemaVersion\":1,\"command\":\"harness-adapters\",\"status\":\"findings\",\"findings\":[%s]}\n",
			strings.Join(quoted, ","))}
	}
	var out strings.Builder
	for _, difference := range differences {
		out.WriteString("[harness-adapters] " + difference + "\n")
	}
	return Outcome{ExitCode: 1, Stderr: out.String()}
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
		return RefuseWith(JSON, repository.RepositoryUnusable, "context list cannot render its listing")
	}
	return Clean(string(body) + "\n")
}

func nonNil(values []string) []string {
	if values == nil {
		return []string{}
	}
	return values
}
