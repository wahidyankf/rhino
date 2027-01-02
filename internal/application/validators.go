// Validator cores: read-only, network-free, process-free, path-contained.

package application

import (
	"fmt"
	"strings"

	"github.com/wahidyankf/rhino/internal/application/config"
	repository "github.com/wahidyankf/rhino/internal/repository/domain"
)

// emojiBlock is one code-point range the emoji prohibition covers. The
// boundaries are the rule: neighbours such as em dashes, arrows, and
// copyright signs live just outside them and must not be accused.
type emojiBlock struct {
	first rune
	last  rune
}

func emojiBlocks() []emojiBlock {
	return []emojiBlock{
		{0x1F000, 0x1FAFF},
		{0x2600, 0x27BF},
		{0x2B00, 0x2BFF},
		{0xFE00, 0xFE0F},
		{0x3297, 0x3299},
	}
}

func isEmoji(character rune) bool {
	for _, block := range emojiBlocks() {
		if character >= block.first && character <= block.last {
			return true
		}
	}
	return false
}

// checkEmoji reports the emoji code points on the prohibited surfaces.
func checkEmoji(document *config.Document, tree Tree) *Report {
	mapping, found := document.PolicyGroup("conventions", validatorEmoji)
	if !found {
		return undeclaredReport(validatorEmoji, subjectFile, "policies.conventions.emoji")
	}
	globs, found := emojiGlobs(mapping)
	if !found {
		return emojiRefused(repository.ConfigUnusable,
			"convention-emoji.prohibited names no glob")
	}
	// The prohibited surfaces select from the shared corpus, the way the
	// oracle's surface walk drops shared-excluded directories first.
	shared, scanErr := document.ScanExcludeDirectories()
	if scanErr != nil {
		return emojiRefused(repository.ConfigUnusable, scanErr.Error())
	}
	selected, err := Select(scanFiles(tree.Files(), shared), "convention-emoji.prohibited", globs)
	if err != nil {
		return emojiRefused(repository.ConfigUnusable, err.Error())
	}
	report := NewReport(validatorEmoji, subjectFile)
	for _, path := range selected {
		text, missing, refusal := readSelected(tree, path, path)
		if refusal != "" {
			return emojiRefused(repository.FileUnreadable, refusal)
		}
		if missing {
			continue
		}
		report.Scanned = append(report.Scanned, path)
		report.Inspected++
		report.Findings = append(report.Findings, emojiFindings(path, text)...)
	}
	return report
}

// emojiGlobs reads the prohibited globs, or reports false when one is not a
// mapping with a glob.
func emojiGlobs(mapping map[string]any) ([]string, bool) {
	raw, found := mapping["prohibited"].([]any)
	if !found {
		return nil, false
	}
	globs := make([]string, 0, len(raw))
	for _, item := range raw {
		member, ok := item.(map[string]any)
		if !ok {
			return nil, false
		}
		glob := valueAs[string](member[keyGlob])
		if strings.TrimSpace(glob) == "" {
			return nil, false
		}
		globs = append(globs, glob)
	}
	return globs, true
}

// emojiFindings reports one finding per line that holds an emoji: three emoji
// on one line are one edit.
func emojiFindings(path, text string) []Finding {
	var findings []Finding
	for number, line := range strings.Split(strings.TrimSuffix(text, "\n"), "\n") {
		for _, character := range line {
			if isEmoji(character) {
				finding := NewFinding("emoji-in-prohibited-file", path, "holds an emoji code point")
				at := number + 1
				finding.Line = &at
				finding.Details = append(finding.Details, TextDetail("codePoint", fmt.Sprintf("U+%04X", character)))
				findings = append(findings, finding)
				break
			}
		}
	}
	return findings
}

// emojiRefused is an emoji run that did not happen.
func emojiRefused(code repository.ErrorCode, reason string) *Report {
	report := NewReport(validatorEmoji, subjectFile)
	report.Refusal = &reason
	report.RefusalCode = code
	return report
}
