package cli

import (
	"fmt"
	"sort"
	"strings"

	repository "github.com/wahidyankf/rhino/internal/repository/domain"
)

func renderFinding(category string, finding repository.Finding) string {
	if len(finding.Details) > 0 {
		pairs := make([]string, 0, len(finding.Details))
		for _, detail := range finding.Details {
			if detail.Count != nil {
				pairs = append(pairs, fmt.Sprintf("%s=%d", detail.Key, *detail.Count))
			} else {
				pairs = append(pairs, detail.Key+"="+detail.Text)
			}
		}
		suffix := " (" + strings.Join(pairs, ", ") + ")"
		return findingLine(category, finding, suffix)
	}
	return findingLine(category, finding, "")
}

func findingLine(category string, finding repository.Finding, suffix string) string {
	if finding.Column != nil {
		line := 1
		if finding.Line != nil {
			line = *finding.Line
		}
		field := ""
		if finding.Field != nil {
			field = " " + *finding.Field
		}
		return fmt.Sprintf("[%s] %s:%d:%d %s%s %s%s\n",
			category, finding.Path, line, *finding.Column, finding.Kind, field, finding.Message, suffix)
	}
	position := finding.Path
	if finding.Line != nil {
		position = fmt.Sprintf("%s:%d", finding.Path, *finding.Line)
	}
	return fmt.Sprintf("[%s] %s: %s%s\n", category, position, finding.Message, suffix)
}

// Render maps a report to an outcome: 0 clean, 1 findings, 2 refusal.
func Render(report *repository.Report, format Format) Outcome {
	if report.Refusal != nil {
		return RefuseWith(format, report.RefusalCode, "["+report.Category+"] "+*report.Refusal)
	}
	if format == JSON {
		return reportJSON(report)
	}
	return reportText(report)
}

func plural(subject string, count int) string {
	if count == 1 {
		return subject
	}
	// `directory` -> `directories`, not `directors`.
	if stem, ok := strings.CutSuffix(subject, "y"); ok {
		return stem + "ies"
	}
	// `harness` is one of the subjects, and "4 harnesss" reads as a defect
	// in the tool rather than as a count of four.
	if strings.HasSuffix(subject, "s") {
		return subject + "es"
	}
	return subject + "s"
}

func reportText(report *repository.Report) Outcome {
	var summary strings.Builder
	checked := "no findings"
	switch len(report.Findings) {
	case 1:
		checked = "1 finding"
	default:
		if len(report.Findings) > 1 {
			checked = fmt.Sprintf("%d findings", len(report.Findings))
		}
	}
	fmt.Fprintf(&summary, "[%s] checked %d %s, %s\n",
		report.Category, report.Inspected, plural(report.Subject, report.Inspected), checked)
	for _, note := range report.Notes {
		summary.WriteString("[" + report.Category + "] " + note + "\n")
	}
	scanned := append([]string(nil), report.Scanned...)
	sort.Strings(scanned)
	for _, path := range scanned {
		summary.WriteString("[" + report.Category + "] scanned " + path + "\n")
	}
	code := 0
	if len(report.Findings) > 0 {
		code = 1
	}
	return Outcome{ExitCode: code, Stdout: summary.String(), Stderr: stderrOf(report)}
}

func stderrOf(report *repository.Report) string {
	structural := len(report.Findings) > 0
	for _, finding := range report.Findings {
		if finding.Column == nil {
			structural = false
		}
	}
	ordered := append([]repository.Finding(nil), report.Findings...)
	if structural {
		sort.SliceStable(ordered, func(i, j int) bool {
			return repository.CompareFindings(ordered[i], ordered[j]) < 0
		})
		var out strings.Builder
		for _, finding := range ordered {
			out.WriteString(renderFinding(report.Category, finding))
		}
		return out.String()
	}
	rendered := make([]string, 0, len(ordered))
	for _, finding := range ordered {
		rendered = append(rendered, renderFinding(report.Category, finding))
	}
	sort.Strings(rendered)
	return strings.Join(rendered, "")
}

func reportJSON(report *repository.Report) Outcome {
	scanned := append([]string(nil), report.Scanned...)
	sort.Strings(scanned)
	findings := append([]repository.Finding(nil), report.Findings...)
	sort.SliceStable(findings, func(i, j int) bool {
		return repository.CompareFindings(findings[i], findings[j]) < 0
	})
	violations := make([]string, 0, len(findings))
	for _, finding := range findings {
		fields := []string{
			`"kind":` + repository.Quote(finding.Kind),
			`"path":` + repository.Quote(finding.Path),
			`"message":` + repository.Quote(finding.Message),
		}
		if finding.Line != nil {
			fields = append(fields, fmt.Sprintf(`"line":%d`, *finding.Line))
		}
		if finding.Column != nil {
			fields = append(fields, fmt.Sprintf(`"column":%d`, *finding.Column))
		}
		if finding.Field != nil {
			fields = append(fields, `"field":`+repository.Quote(*finding.Field))
		}
		for _, detail := range finding.Details {
			if detail.Count != nil {
				fields = append(fields, fmt.Sprintf(`%s:%d`, repository.Quote(detail.Key), *detail.Count))
			} else {
				fields = append(fields, repository.Quote(detail.Key)+":"+repository.Quote(detail.Text))
			}
		}
		violations = append(violations, "{"+strings.Join(fields, ",")+"}")
	}
	quoted := func(values []string) string {
		out := make([]string, 0, len(values))
		for _, value := range values {
			out = append(out, repository.Quote(value))
		}
		return strings.Join(out, ",")
	}
	measurements := ""
	var measurementsSb315 strings.Builder
	for _, measure := range report.Measurements {
		fmt.Fprintf(&measurementsSb315, ",%s:%d", repository.Quote(measure.Key), measure.Value)
	}
	measurements += measurementsSb315.String()
	code := 0
	if len(report.Findings) > 0 {
		code = 1
	}
	body := fmt.Sprintf("{\"schemaVersion\":1,\"command\":%s,\"exitCode\":%d,\"subject\":%s,\"inspected\":%d,\"scanned\":[%s],\"notes\":[%s],\"violations\":[%s]%s}\n",
		repository.Quote(report.Category), code, repository.Quote(report.Subject),
		report.Inspected, quoted(scanned), quoted(report.Notes), strings.Join(violations, ","), measurements)
	return Outcome{ExitCode: code, Stdout: body}
}
