// The run outcomes of the environment commands.

package application

import (
	"fmt"
	"strings"

	"github.com/wahidyankf/rhino/internal/domain"
)

func renderEnvironmentFindings(findings []environmentFinding, inspected int, format Format) Outcome {
	if len(findings) == 0 {
		if format == JSON {
			return Clean(fmt.Sprintf("{\"command\":\"environment-validate\",\"exitCode\":0,"+
				"\"inspected\":%d,\"schemaVersion\":1}\n", inspected))
		}
		return Clean(fmt.Sprintf("[environment-validate] checked %d declared files, no findings\n", inspected))
	}
	if format == JSON {
		rendered := make([]string, 0, len(findings))
		for _, finding := range findings {
			key := yamlNull
			if finding.hasKey {
				key = domain.Quote(finding.key)
			}
			rendered = append(rendered, fmt.Sprintf("{\"key\":%s,\"path\":%s,\"rule\":%s}",
				key, domain.Quote(finding.path), domain.Quote(finding.rule)))
		}
		return Outcome{ExitCode: 1, Stdout: fmt.Sprintf(
			"{\"command\":\"environment-validate\",\"exitCode\":1,\"findings\":[%s],\"schemaVersion\":1}\n",
			strings.Join(rendered, ","))}
	}
	var out strings.Builder
	for _, finding := range findings {
		if finding.hasKey {
			fmt.Fprintf(&out, "[environment-validate] %s: %s (%s)\n", finding.path, finding.rule, finding.key)
		} else {
			fmt.Fprintf(&out, "[environment-validate] %s: %s\n", finding.path, finding.rule)
		}
	}
	return Outcome{ExitCode: 1, Stderr: out.String()}
}

// refuseEnvironment renders a decode refusal for the requested format.
func refuseEnvironment(format Format, refusal *RefusalError) Outcome {
	return Refused(domain.Body(format, refusal.Code, refusal.Message))
}

// refusalOf is a refused outcome, by reference.
func refusalOf(format Format, code domain.ErrorCode, message string) *Outcome {
	refused := RefuseWith(format, code, message)
	return &refused
}

// environmentDirectoryRefusal refuses a missing --dir and one that leaves
// the repository root.
func environmentDirectoryRefusal(directory *string, command string, format Format) *Outcome {
	if directory == nil {
		return refusalOf(format, domain.ArgsIncomplete, "environment "+command+" requires --dir")
	}
	if leavesRootPattern(*directory) || strings.TrimSpace(*directory) == "" {
		return refusalOf(format, domain.PathEscapesRoot, "backup destination leaves the repository root")
	}
	return nil
}

// refusal renders the failure as the run's outcome: exit 2 under the code, or
// the failure's own status, with the same error document on standard error.
func (f *vaultFailure) refusal(format Format) Outcome {
	if f.exit == 0 {
		return RefuseWith(format, f.code, f.message)
	}
	return Outcome{ExitCode: f.exit, Stderr: domain.Body(format, f.code, f.message)}
}
