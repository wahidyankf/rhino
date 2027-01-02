// Word-budget validation: declared surfaces against their declared limits.
//
// A repository declares which files are governed and how long each may be.
// RHINO holds no opinion about either: it enforces what the configuration
// says and reports what it counted, which is why a clean run still lists
// every path it read. Only Markdown files are counted, and where two globs
// match one file the last matching entry wins.

package application

import (
	"github.com/wahidyankf/rhino/internal/application/config"
	repository "github.com/wahidyankf/rhino/internal/repository/domain"
)

// checkWordBudget reports the governed files that are longer than their
// declared word budget.
func checkWordBudget(document *config.Document, tree Tree) *Report {
	mapping, ok := document.PolicyGroup(groupGovernance, validatorWordBudget)
	if !ok {
		return undeclaredReport(validatorWordBudget, subjectFile, "policies.governance.word-budget")
	}
	if raw, present := mapping[keySurfaces]; !present || raw == nil {
		return wordBudgetRefused(repository.ConfigUnusable,
			"word-budget.surfaces names no budget surfaces")
	}
	budget, err := decodeWordBudget(mapping)
	if err != nil {
		return wordBudgetRefused(repository.ConfigUnusable, err.Error())
	}
	skipped, err := document.ScanExcludeDirectories()
	if err != nil {
		return wordBudgetRefused(repository.ConfigUnusable, err.Error())
	}
	globs := make([]string, 0, len(budget.surfaces))
	for _, surface := range budget.surfaces {
		globs = append(globs, surface.glob)
	}
	files, refusal := surfaceFiles(tree, globs, skipped)
	if refusal != nil {
		return wordBudgetRefused(refusal.code, refusal.reason)
	}
	report := NewReport(validatorWordBudget, subjectFile)
	for _, file := range files {
		if unreadable := budget.check(tree, file, report); unreadable != "" {
			return wordBudgetRefused(repository.FileUnreadable, unreadable)
		}
	}
	return report
}

// check counts one reached Markdown file that has a declared limit against
// it, and returns why the run is refused when the file cannot be read.
func (b *wordBudget) check(tree Tree, file reachedFile, report *Report) string {
	path := file.path
	if !isMarkdown(path) {
		return ""
	}
	limit := b.limit(path)
	if limit == nil {
		return ""
	}
	text, missing, refusal := readSelected(tree, file.source, path)
	if refusal != "" || missing {
		return refusal
	}
	report.Scanned = append(report.Scanned, path)
	report.Inspected++
	if words := b.countWords(text); words > *limit {
		finding := NewFinding("word-limit-exceeded", path,
			"is longer than its declared word budget")
		finding.Details = append(finding.Details,
			CountDetail("words", words), CountDetail("limit", *limit))
		report.Findings = append(report.Findings, finding)
	}
	return ""
}

// wordBudgetRefused is a word budget run that did not happen.
func wordBudgetRefused(code repository.ErrorCode, reason string) *Report {
	report := NewReport(validatorWordBudget, subjectFile)
	report.Refusal = &reason
	report.RefusalCode = code
	return report
}
