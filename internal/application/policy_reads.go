package application

import (
	"slices"
	"strings"

	"github.com/wahidyankf/rhino/internal/domain"
)

// undeclaredReport is the refusal for a policy group the configuration does
// not declare: RHINO holds no default for any policy.
func undeclaredReport(name, subject, policy string) *Report {
	report := NewReport(name, subject)
	report.Refusal = new(policy + " is not declared, and RHINO holds no default for it")
	report.RefusalCode = domain.ConfigUndeclared
	return report
}

// undeclaredPolicy renders that refusal for a use case that still takes the
// output format.
func undeclaredPolicy(name, subject, policy string, format Format) Outcome {
	return undeclaredReport(name, subject, policy).Render(format)
}

// readSelected reads one selected file. It returns the text, whether the file
// is missing and so skipped, and the reason the run is refused when the file
// holds no text or cannot be read. The reason names the file as shown.
func readSelected(tree Tree, path, shown string) (string, bool, string) {
	text, readErr := tree.Read(path)
	if readErr == nil {
		return text, false, ""
	}
	switch readErr.Kind {
	case ReadMissing:
		return "", true, ""
	case ReadNotText:
		return "", false, shown + ": holds no text"
	default:
		return "", false, shown + ": " + readErr.Reason
	}
}

// textItems reads a list whose every item is text the predicate accepts; a
// nil predicate accepts any text, and an empty list is nil.
func textItems(raw []any, accept func(string) bool) ([]string, bool) {
	var texts []string
	for _, item := range raw {
		text, ok := item.(string)
		if !ok || accept != nil && !accept(text) {
			return nil, false
		}
		texts = append(texts, text)
	}
	return texts, true
}

// isNotBlank reports whether a text holds more than white space.
func isNotBlank(text string) bool {
	return strings.TrimSpace(text) != ""
}

// unknownKey names a key of the mapping that is not among the allowed ones;
// found is false when every key is allowed.
func unknownKey(mapping map[string]any, allowed ...string) (string, bool) {
	for key := range mapping {
		if !slices.Contains(allowed, key) {
			return key, true
		}
	}
	return "", false
}
