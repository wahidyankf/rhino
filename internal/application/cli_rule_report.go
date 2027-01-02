// The rendering of a rule run that more than one command uses.

package application

import (
	"fmt"
	"sort"
	"strings"
)

// renderRuleReport renders a rule run. JSON keeps the report's sorted
// violation document; text names each finding as its path, its line, its rule,
// its field, and its message, in the same order.
func renderRuleReport(report *Report, format Format) Outcome {
	outcome := report.Render(format)
	if format == Text {
		outcome.Stderr = renderRuleFindings(report.Category, report.Findings)
	}
	return outcome
}

// renderRuleFindings lists findings in the contract's order: path, line,
// column, rule, and field.
func renderRuleFindings(category string, findings []Finding) string {
	ordered := append([]Finding(nil), findings...)
	sort.SliceStable(ordered, func(i, j int) bool { return compareFindings(ordered[i], ordered[j]) < 0 })
	var out strings.Builder
	for _, finding := range ordered {
		position := finding.Path
		if finding.Line != nil {
			position = fmt.Sprintf("%s:%d", finding.Path, *finding.Line)
		}
		field := ""
		if finding.Field != nil {
			field = " " + *finding.Field
		}
		fmt.Fprintf(&out, "[%s] %s %s%s: %s\n", category, position, finding.Kind, field, finding.Message)
	}
	return out.String()
}
