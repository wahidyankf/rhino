// The run outcomes of the harness adapter commands.

package application

import (
	"fmt"
	"strings"

	"github.com/wahidyankf/rhino/internal/application/config"
	"github.com/wahidyankf/rhino/internal/domain"
)

// harnessDecodeRefused renders a configuration refusal. An omitted group
// already carries its own prefix, and a structural refusal follows the
// sibling convention of naming only the offending key. A semantic tier
// refusal names the asking leaf, the way the oracle's parse errors do.
func harnessDecodeRefused(category string, format Format, refusal *RefusalError) Outcome {
	if strings.HasPrefix(refusal.Message, "[harness-adapters]") {
		return RefuseWith(format, refusal.Code, refusal.Message)
	}
	if strings.HasPrefix(refusal.Message, config.Path+": ") {
		return reportRefused(category, format, refusal.Message)
	}
	return RefuseWith(format, refusal.Code, refusal.Message)
}

func harnessClean(format Format, message string) Outcome {
	if format == JSON {
		return Clean(fmt.Sprintf("{\"schemaVersion\":1,\"command\":\"harness-adapters\",\"status\":\"clean\",\"message\":%s}\n",
			domain.Quote(message)))
	}
	return Clean("[harness-adapters] " + message + "\n")
}

func harnessFindings(format Format, differences []string) Outcome {
	if format == JSON {
		quoted := make([]string, 0, len(differences))
		for _, difference := range differences {
			quoted = append(quoted, domain.Quote(difference))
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

func harnessRefused(format Format, reason string) Outcome {
	return RefuseWith(format, domain.HarnessRefused, "[harness-adapters] "+reason)
}
