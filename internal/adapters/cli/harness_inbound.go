// The output of the harness commands: each function runs one use case and
// renders what it returns in the format the invocation asked for.

package cli

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/wahidyankf/rhino/internal/application"
	"github.com/wahidyankf/rhino/internal/application/config"
	platformcli "github.com/wahidyankf/rhino/internal/platform/cli"
	repositoryapp "github.com/wahidyankf/rhino/internal/repository/application"
	repository "github.com/wahidyankf/rhino/internal/repository/domain"
)

func harnessValidate(document *config.Document, tree repositoryapp.Tree, format platformcli.Format) platformcli.Outcome {
	validation, refused := application.CheckHarness(document, tree)
	if refused != nil {
		return renderHarnessRefusal(refused, format)
	}
	outcome := harnessClean(format, "canonical adapter validation is clean")
	if len(validation.Differences) != 0 {
		outcome = harnessFindings(format, validation.Differences)
	}
	return harnessAnnotated(outcome, nil, validation.Notes)
}

func harnessGenerate(document *config.Document, tree repositoryapp.Tree, adapters application.AdapterStore, models application.ModelResolver, localOnly bool, format platformcli.Format) platformcli.Outcome {
	annotations, refused := application.GenerateHarness(document, tree, adapters, models, localOnly)
	if refused != nil {
		return renderHarnessRefusal(refused, format)
	}
	outcome := harnessClean(format, "canonical adapter generation is current")
	return harnessAnnotated(outcome, annotations.Warnings, annotations.Notes)
}

// contextList prints the machine-local context that applies to this machine.
func contextList(document *config.Document, tree repositoryapp.Tree, example bool, format platformcli.Format) platformcli.Outcome {
	view, found, refused := application.ListContext(document, tree, example)
	switch {
	case refused != nil:
		return renderHarnessRefusal(refused, format)
	case !found:
		return contextNone(format)
	}
	return renderContext(view, format)
}

// renderHarnessRefusal renders a refused run after what it had already noted.
func renderHarnessRefusal(refused *application.HarnessRefusal, format platformcli.Format) platformcli.Outcome {
	outcome := platformcli.RefuseWith(format, refused.Code, refused.Message)
	return harnessAnnotated(outcome, refused.Annotations.Warnings, refused.Annotations.Notes)
}

// harnessAnnotated puts a run's warnings and notes ahead of its own standard error.
func harnessAnnotated(outcome platformcli.Outcome, warnings, notes []string) platformcli.Outcome {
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
func harnessClean(format platformcli.Format, message string) platformcli.Outcome {
	if format == platformcli.JSON {
		return platformcli.Clean(fmt.Sprintf("{\"schemaVersion\":1,\"command\":\"harness-adapters\",\"status\":\"clean\",\"message\":%s}\n",
			repository.Quote(message)))
	}
	return platformcli.Clean("[harness-adapters] " + message + "\n")
}

// harnessFindings renders the differing adapters: exit status 1.
func harnessFindings(format platformcli.Format, differences []string) platformcli.Outcome {
	if format == platformcli.JSON {
		quoted := make([]string, 0, len(differences))
		for _, difference := range differences {
			quoted = append(quoted, repository.Quote(difference))
		}
		return platformcli.Outcome{ExitCode: 1, Stdout: fmt.Sprintf(
			"{\"schemaVersion\":1,\"command\":\"harness-adapters\",\"status\":\"findings\",\"findings\":[%s]}\n",
			strings.Join(quoted, ","))}
	}
	var out strings.Builder
	for _, difference := range differences {
		out.WriteString("[harness-adapters] " + difference + "\n")
	}
	return platformcli.Outcome{ExitCode: 1, Stderr: out.String()}
}

const contextReminder = "reminder: an entry with access read_only is for reading; never write to its path."

// renderContext prints one listing as text or as the schema-1 JSON document.
func renderContext(view application.ContextView, format platformcli.Format) platformcli.Outcome {
	if format == platformcli.JSON {
		return contextJSON(view)
	}
	var out strings.Builder
	fmt.Fprintf(&out, "projects_root: %s\n", valueOrNone(view.Root))
	fmt.Fprintf(&out, "self: %s\n", valueOrNone(view.Self))
	if len(view.Entries) == 0 {
		out.WriteString("contexts: none\n")
	} else {
		out.WriteString("contexts:\n")
	}
	for _, entry := range view.Entries {
		fmt.Fprintf(&out, "- %s [%s]\n", entry.Name, entry.Access)
		fmt.Fprintf(&out, "  when_to_use: %s\n", entry.WhenToUse)
		fmt.Fprintf(&out, "  path: %s\n", entry.Path)
		for _, note := range entry.Notes {
			fmt.Fprintf(&out, "  note: %s\n", note)
		}
	}
	if len(view.Machines) == 0 {
		out.WriteString("machines: none\n")
	} else {
		out.WriteString("machines:\n")
	}
	for _, machine := range view.Machines {
		fmt.Fprintf(&out, "- %s\n", machine.Name)
		fmt.Fprintf(&out, "  when_to_use: %s\n", machine.WhenToUse)
		fmt.Fprintf(&out, "  ssh: %s\n", machine.SSH)
		fmt.Fprintf(&out, "  path: %s\n", machine.Path)
		for _, note := range machine.Notes {
			fmt.Fprintf(&out, "  note: %s\n", note)
		}
	}
	out.WriteString(contextReminder + "\n")
	return platformcli.Clean(out.String())
}

func valueOrNone(value string) string {
	if value == "" {
		return "none"
	}
	return value
}

// contextNone reports a missing local file, which is not an error.
func contextNone(format platformcli.Format) platformcli.Outcome {
	if format == platformcli.JSON {
		return contextJSON(application.ContextView{})
	}
	return platformcli.Clean("context: none\n")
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
func contextJSON(view application.ContextView) platformcli.Outcome {
	document := contextDocument{
		Command:       repository.CommandContextList,
		Contexts:      []contextItem{},
		Machines:      []machineItem{},
		ProjectsRoot:  view.Root,
		SchemaVersion: 1,
		Self:          view.Self,
		Status:        "listed",
	}
	if view.Root == "" && view.Self == "" && len(view.Entries) == 0 && len(view.Machines) == 0 {
		document.Status = "none"
	}
	for _, entry := range view.Entries {
		document.Contexts = append(document.Contexts, contextItem{
			Access: entry.Access, Name: entry.Name, Notes: nonNil(entry.Notes),
			Path: entry.Path, WhenToUse: entry.WhenToUse,
		})
	}
	for _, machine := range view.Machines {
		document.Machines = append(document.Machines, machineItem{
			Name: machine.Name, Notes: nonNil(machine.Notes), Path: machine.Path,
			SSH: machine.SSH, WhenToUse: machine.WhenToUse,
		})
	}
	body, err := json.Marshal(document)
	if err != nil {
		return platformcli.RefuseWith(platformcli.JSON, repository.RepositoryUnusable, "context list cannot render its listing")
	}
	return platformcli.Clean(string(body) + "\n")
}

func nonNil(values []string) []string {
	if values == nil {
		return []string{}
	}
	return values
}
