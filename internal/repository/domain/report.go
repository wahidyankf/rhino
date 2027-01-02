package domain

import "cmp"

// Detail is one measured value attached to a finding.
type Detail struct {
	Key   string
	Text  string
	Count *int
}

// CountDetail builds a numeric detail.
func CountDetail(key string, value int) Detail { return Detail{Key: key, Count: &value} }

// TextDetail builds a text detail.
func TextDetail(key, value string) Detail { return Detail{Key: key, Text: value} }

// Finding is one policy violation.
type Finding struct {
	Kind    string
	Path    string
	Line    *int
	Column  *int
	Field   *string
	Message string
	Details []Detail
}

// NewFinding builds a finding.
func NewFinding(kind, path, message string) Finding {
	return Finding{Kind: kind, Path: path, Message: message}
}

// Report is one validator run.
type Report struct {
	Category     string
	Subject      string
	Inspected    int
	Scanned      []string
	Notes        []string
	Measurements []struct {
		Key   string
		Value int
	}
	Findings    []Finding
	Refusal     *string
	RefusalCode ErrorCode
}

// NewReport starts a report.
func NewReport(category, subject string) *Report {
	return &Report{Category: category, Subject: subject, RefusalCode: ConfigUnusable}
}

// Refuse marks the run as not-having-happened.
func Refuse(category, reason string) *Report {
	report := NewReport(category, "configuration file")
	report.Refusal = &reason
	return report
}

// CompareFindings orders findings by the contract's key: path, line, column,
// kind, field. An absent position sorts before any present one, so a finding
// about the file itself reads before one about its tenth line.
func CompareFindings(left, right Finding) int {
	if value := cmp.Compare(left.Path, right.Path); value != 0 {
		return value
	}
	leftLine, leftHasLine := lineOf(left)
	rightLine, rightHasLine := lineOf(right)
	if value := compareOptional(leftLine, leftHasLine, rightLine, rightHasLine); value != 0 {
		return value
	}
	leftColumn, leftHasColumn := columnOf(left)
	rightColumn, rightHasColumn := columnOf(right)
	if value := compareOptional(leftColumn, leftHasColumn, rightColumn, rightHasColumn); value != 0 {
		return value
	}
	if value := cmp.Compare(left.Kind, right.Kind); value != 0 {
		return value
	}
	return cmp.Compare(fieldOf(left), fieldOf(right))
}

// fieldOf returns a finding's field, or empty when it names none.
func fieldOf(finding Finding) string {
	if finding.Field == nil {
		return ""
	}
	return *finding.Field
}

func lineOf(finding Finding) (int, bool) {
	if finding.Line == nil {
		return 0, false
	}
	return *finding.Line, true
}

func columnOf(finding Finding) (int, bool) {
	if finding.Column == nil {
		return 0, false
	}
	return *finding.Column, true
}

func compareOptional(left int, leftOk bool, right int, rightOk bool) int {
	switch {
	case !leftOk && !rightOk:
		return 0
	case !leftOk:
		return -1
	case !rightOk:
		return 1
	case left < right:
		return -1
	case left > right:
		return 1
	}
	return 0
}
