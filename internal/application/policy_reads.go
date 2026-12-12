package application

import "github.com/wahidyankf/rhino/internal/domain"

// undeclaredPolicy renders the refusal for a policy group the configuration
// does not declare: RHINO holds no default for any policy.
func undeclaredPolicy(name, subject, policy string, format Format) Outcome {
	report := NewReport(name, subject)
	report.Refusal = new(policy + " is not declared, and RHINO holds no default for it")
	report.RefusalCode = domain.ConfigUndeclared
	return report.Render(format)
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
