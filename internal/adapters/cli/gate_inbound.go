// The output of the gate commands: each function runs one use case and renders
// what it returns in the format the invocation asked for.

package cli

import (
	"fmt"
	"strings"

	"github.com/wahidyankf/rhino/internal/application"
	"github.com/wahidyankf/rhino/internal/application/config"
	platformcli "github.com/wahidyankf/rhino/internal/platform/cli"
	repositoryapp "github.com/wahidyankf/rhino/internal/repository/application"
	repository "github.com/wahidyankf/rhino/internal/repository/domain"
)

func gateList(document *config.Document, format platformcli.Format) platformcli.Outcome {
	surfaces, refused := application.ListGates(document)
	if refused != nil {
		return renderGateRefusal(refused, format)
	}
	if format == platformcli.JSON {
		rendered := make([]string, 0, len(surfaces))
		for _, surface := range surfaces {
			rendered = append(rendered, fmt.Sprintf("{\"surface\":%s,\"gates\":%s}",
				repository.Quote(surface.Name), quotedArray(surface.Gates)))
		}
		return platformcli.Clean(fmt.Sprintf("{\"schemaVersion\":1,\"command\":[\"gate\",\"list\"],\"result\":\"clean\",\"surfaces\":[%s]}\n",
			strings.Join(rendered, ",")))
	}
	var out strings.Builder
	for _, surface := range surfaces {
		listed := "no gates"
		if len(surface.Gates) > 0 {
			listed = strings.Join(surface.Gates, ", ")
		}
		out.WriteString("[gate] " + surface.Name + ": " + listed + "\n")
	}
	return platformcli.Clean(out.String())
}

func gateValidate(document *config.Document, format platformcli.Format) platformcli.Outcome {
	if refused := application.CheckGates(document); refused != nil {
		return renderGateRefusal(refused, format)
	}
	if format == platformcli.JSON {
		return platformcli.Clean("{\"schemaVersion\":1,\"command\":[\"gate\",\"validate\"],\"result\":\"clean\"}\n")
	}
	return platformcli.Clean("[gate] lifecycle configuration is valid\n")
}

func gateRun(document *config.Document, invocation *platformcli.Invocation, tree repositoryapp.Tree, stdin *string, launcher application.Launcher, mutations application.MutationRunner) platformcli.Outcome {
	result, refused := application.RunGates(document, &application.GateRequest{
		Surface: invocation.Surface, Entries: invocation.Entries,
		Base: invocation.Base, Head: invocation.Head,
		MessageFile: invocation.MessageFile, PushUpdatesStdin: invocation.PushUpdatesStdin,
	}, tree, stdin, launcher, mutations)
	if refused != nil {
		return renderGateRefusal(refused, invocation.Format)
	}
	return renderGateRun(result, invocation.Format)
}

// gateWiringValidate renders the wiring rules' report.
func gateWiringValidate(document *config.Document, tree repositoryapp.Tree, format platformcli.Format) platformcli.Outcome {
	return platformcli.RenderRuleReport(application.CheckGateWiring(document, tree), format)
}

// renderGateProgress is one line for each step of a run.
func renderGateProgress(events []application.GateEvent) string {
	var out strings.Builder
	for _, event := range events {
		out.WriteString("[gate] " + event.Gate)
		switch event.Kind {
		case application.GatePassed:
			out.WriteString(" passed")
		case application.GateFailed:
			out.WriteString(" failed")
		case application.GateCouldNotRun:
			out.WriteString(" could not run")
		case application.GateChanged:
			out.WriteString(" changed " + event.Path)
		case application.GatePreserved:
			out.WriteString(" preserved unstaged " + event.Path)
		}
		out.WriteString("\n")
	}
	return out.String()
}

// renderGateRun renders a run that reached a verdict: 0 clean, 1 a finding.
func renderGateRun(result application.GateRunResult, format platformcli.Format) platformcli.Outcome {
	progress := renderGateProgress(result.Events)
	if result.Failed == "" {
		if format == platformcli.JSON {
			return platformcli.Outcome{ExitCode: 0, Stdout: gateRunDocument("clean", 0, result.Surface, result.Completed, result.Changed)}
		}
		return platformcli.Clean(progress)
	}
	stderr := "[gate] " + result.Failed + " reported a finding at " + result.Surface + "\n"
	if format == platformcli.JSON {
		return platformcli.Outcome{
			ExitCode: 1, Stdout: gateRunDocument("findings", 1, result.Surface, result.Completed, result.Changed),
			Stderr: strings.TrimRight(stderr, "\n") + "\n",
		}
	}
	return platformcli.Outcome{ExitCode: 1, Stdout: progress, Stderr: stderr}
}

// renderGateRefusal renders a run that never reached a verdict: stdout stays
// empty, so a caller parsing the result never mistakes progress for a verdict.
// In text mode any progress travels on stderr ahead of the diagnostic; in JSON
// mode a caller parsing stderr wants one document, not prose before it.
func renderGateRefusal(refused *application.GateRefusal, format platformcli.Format) platformcli.Outcome {
	stderr := platformcli.Body(format, refused.Code, refused.Message)
	if format != platformcli.JSON {
		stderr = renderGateProgress(refused.Progress) + stderr
	}
	return platformcli.Outcome{ExitCode: gateRefusalStatus(refused.Code), Stderr: stderr}
}

// gateRefusalStatus is the exit status a refusal code ends with.
func gateRefusalStatus(code repository.ErrorCode) int {
	if code == repository.GateChildNotFound {
		return platformcli.ExitNotFound
	}
	if code == repository.GateChildNotExecutable {
		return platformcli.ExitNotExecutable
	}
	return platformcli.ExitRefused
}

// gateRunDocument renders the `gate run` document the JSON reference
// describes: the result, the summary counts (gates passed, paths changed, and
// findings), the changed paths, and the gate IDs that passed. The surface and
// completed keys predate the documented shape and stay for compatibility, so
// the document is a superset of the earlier one rather than a replacement.
func gateRunDocument(result string, code int, surface string, completed, changes []string) string {
	findings := 0
	if code == 1 {
		findings = 1
	}
	return fmt.Sprintf(
		"{\"changes\":%s,\"command\":[\"gate\",\"run\"],\"completed\":%s,\"findings\":[],\"metadata\":{\"gates\":%s},\"result\":%s,\"schemaVersion\":1,\"summary\":{\"changed\":%d,\"findings\":%d,\"scanned\":%d},\"surface\":%s}\n",
		quotedArray(changes), quotedArray(completed), quotedArray(completed), repository.Quote(result),
		len(changes), findings, len(completed), repository.Quote(surface))
}

// quotedArray renders a JSON array of strings, empty as `[]`.
func quotedArray(values []string) string {
	quoted := make([]string, 0, len(values))
	for _, value := range values {
		quoted = append(quoted, repository.Quote(value))
	}
	return "[" + strings.Join(quoted, ",") + "]"
}
