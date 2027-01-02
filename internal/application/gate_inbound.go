// The output of the gate commands: each function runs one use case and renders
// what it returns in the format the invocation asked for.

package application

import (
	"fmt"
	"strings"

	"github.com/wahidyankf/rhino/internal/application/config"
	"github.com/wahidyankf/rhino/internal/domain"
	repository "github.com/wahidyankf/rhino/internal/repository/domain"
)

func gateList(document *config.Document, format Format) Outcome {
	surfaces, refused := listGates(document)
	if refused != nil {
		return renderGateRefusal(refused, format)
	}
	if format == JSON {
		rendered := make([]string, 0, len(surfaces))
		for _, surface := range surfaces {
			rendered = append(rendered, fmt.Sprintf("{\"surface\":%s,\"gates\":%s}",
				repository.Quote(surface.name), quotedArray(surface.gates)))
		}
		return Clean(fmt.Sprintf("{\"schemaVersion\":1,\"command\":[\"gate\",\"list\"],\"result\":\"clean\",\"surfaces\":[%s]}\n",
			strings.Join(rendered, ",")))
	}
	var out strings.Builder
	for _, surface := range surfaces {
		listed := "no gates"
		if len(surface.gates) > 0 {
			listed = strings.Join(surface.gates, ", ")
		}
		out.WriteString("[gate] " + surface.name + ": " + listed + "\n")
	}
	return Clean(out.String())
}

func gateValidate(document *config.Document, format Format) Outcome {
	if refused := checkGates(document); refused != nil {
		return renderGateRefusal(refused, format)
	}
	if format == JSON {
		return Clean("{\"schemaVersion\":1,\"command\":[\"gate\",\"validate\"],\"result\":\"clean\"}\n")
	}
	return Clean("[gate] lifecycle configuration is valid\n")
}

func gateRun(document *config.Document, invocation *Invocation, tree Tree, stdin *string, launcher Launcher, mutations MutationRunner) Outcome {
	result, refused := runGates(document, &gateRequest{
		surface: invocation.Surface, entries: invocation.Entries,
		base: invocation.Base, head: invocation.Head,
		messageFile: invocation.MessageFile, pushUpdatesStdin: invocation.PushUpdatesStdin,
	}, tree, stdin, launcher, mutations)
	if refused != nil {
		return renderGateRefusal(refused, invocation.Format)
	}
	return renderGateRun(result, invocation.Format)
}

// gateWiringValidate renders the wiring rules' report.
func gateWiringValidate(document *config.Document, tree Tree, format Format) Outcome {
	return renderRuleReport(checkGateWiring(document, tree), format)
}

// renderGateProgress is one line for each step of a run.
func renderGateProgress(events []gateEvent) string {
	var out strings.Builder
	for _, event := range events {
		out.WriteString("[gate] " + event.gate)
		switch event.kind {
		case gatePassed:
			out.WriteString(" passed")
		case gateFailed:
			out.WriteString(" failed")
		case gateCouldNotRun:
			out.WriteString(" could not run")
		case gateChanged:
			out.WriteString(" changed " + event.path)
		case gatePreserved:
			out.WriteString(" preserved unstaged " + event.path)
		}
		out.WriteString("\n")
	}
	return out.String()
}

// renderGateRun renders a run that reached a verdict: 0 clean, 1 a finding.
func renderGateRun(result gateRunResult, format Format) Outcome {
	progress := renderGateProgress(result.events)
	if result.failed == "" {
		if format == JSON {
			return Outcome{ExitCode: 0, Stdout: gateRunDocument("clean", 0, result.surface, result.completed, result.changed)}
		}
		return Clean(progress)
	}
	stderr := "[gate] " + result.failed + " reported a finding at " + result.surface + "\n"
	if format == JSON {
		return Outcome{
			ExitCode: 1, Stdout: gateRunDocument("findings", 1, result.surface, result.completed, result.changed),
			Stderr: strings.TrimRight(stderr, "\n") + "\n",
		}
	}
	return Outcome{ExitCode: 1, Stdout: progress, Stderr: stderr}
}

// renderGateRefusal renders a run that never reached a verdict: stdout stays
// empty, so a caller parsing the result never mistakes progress for a verdict.
// In text mode any progress travels on stderr ahead of the diagnostic; in JSON
// mode a caller parsing stderr wants one document, not prose before it.
func renderGateRefusal(refused *gateRefusal, format Format) Outcome {
	stderr := domain.Body(format, refused.code, refused.message)
	if format != JSON {
		stderr = renderGateProgress(refused.progress) + stderr
	}
	return Outcome{ExitCode: gateRefusalStatus(refused.code), Stderr: stderr}
}

// gateRefusalStatus is the exit status a refusal code ends with.
func gateRefusalStatus(code repository.ErrorCode) int {
	if code == repository.GateChildNotFound {
		return ExitNotFound
	}
	if code == repository.GateChildNotExecutable {
		return ExitNotExecutable
	}
	return ExitRefused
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
