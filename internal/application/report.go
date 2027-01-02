package application

import repository "github.com/wahidyankf/rhino/internal/repository/domain"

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
