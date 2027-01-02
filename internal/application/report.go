package application

import (
	"fmt"
	"sort"
	"strings"

	"github.com/wahidyankf/rhino/internal/domain"
	repository "github.com/wahidyankf/rhino/internal/repository/domain"
)

// The report types are the repository kernel's, under the names this package's code uses.
type (
	// Detail is one measured value attached to a finding.
	Detail = repository.Detail
	// Finding is one policy violation.
	Finding = repository.Finding
	// Report is one validator run.
	Report = repository.Report
)

// CountDetail builds a numeric detail.
func CountDetail(key string, value int) Detail { return repository.CountDetail(key, value) }

// TextDetail builds a text detail.
func TextDetail(key, value string) Detail { return repository.TextDetail(key, value) }

// NewFinding builds a finding.
func NewFinding(kind, path, message string) Finding {
	return repository.NewFinding(kind, path, message)
}

// NewReport starts a report.
func NewReport(category, subject string) *Report { return repository.NewReport(category, subject) }

// Refuse marks the run as not-having-happened.
func Refuse(category, reason string) *Report { return repository.Refuse(category, reason) }

// Outcome is everything one invocation produces.
type Outcome struct {
	ExitCode int
	Stdout   string
	Stderr   string
}

// Clean reports checked-and-clean.
func Clean(stdout string) Outcome { return Outcome{ExitCode: 0, Stdout: stdout} }

// The exit statuses the contract names for a run that never reached a verdict.
const (
	// ExitRefused is the status for an unusable invocation, root, or configuration.
	ExitRefused = 2
	// ExitNotExecutable is the status for a required child that was found and
	// could not be executed.
	ExitNotExecutable = 126
	// ExitNotFound is the status for a required child that was not found.
	ExitNotFound = 127
)

// Refused reports an unusable invocation. Never 1.
func Refused(stderr string) Outcome { return Outcome{ExitCode: ExitRefused, Stderr: stderr} }

// RefuseWith renders with the closed code for the requested format.
func RefuseWith(format Format, code repository.ErrorCode, message string) Outcome {
	return Refused(domain.Body(format, code, message))
}

func renderFinding(category string, finding Finding) string {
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

func findingLine(category string, finding Finding, suffix string) string {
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
func Render(report *Report, format Format) Outcome {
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

func reportText(report *Report) Outcome {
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

func stderrOf(report *Report) string {
	structural := len(report.Findings) > 0
	for _, finding := range report.Findings {
		if finding.Column == nil {
			structural = false
		}
	}
	ordered := append([]Finding(nil), report.Findings...)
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

func reportJSON(report *Report) Outcome {
	scanned := append([]string(nil), report.Scanned...)
	sort.Strings(scanned)
	findings := append([]Finding(nil), report.Findings...)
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
