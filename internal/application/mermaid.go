// Mermaid validation: accessibility and legibility of diagrams.
//
// Two questions about one artefact, answered by one command: a diagram nobody
// can read because the contrast is wrong and a diagram nobody can read
// because the label overflows are the same problem to a reader.
//
// Which diagram syntaxes RHINO can parse is a property of the tool; which
// colours and label lengths are acceptable is a property of the repository,
// and every one of them arrives from configuration.

package application

import (
	"github.com/rivo/uniseg"

	"github.com/wahidyankf/rhino/internal/application/config"
	repository "github.com/wahidyankf/rhino/internal/repository/domain"
)

// CheckMermaid reports the diagrams that break the declared accessibility and
// legibility rules.
func CheckMermaid(document *config.Document, tree Tree, files []string, stdin *string) *Report {
	mapping, ok := document.PolicyGroup("markdown", validatorMermaid)
	if !ok {
		return undeclaredReport(validatorMermaid, "diagram", "policies.markdown.mermaid")
	}
	rules, refusal := decodeMermaid(mapping)
	if refusal != nil {
		return mermaidRefused(repository.ConfigUnusable, refusal.Error())
	}
	if reason := mermaidRulesReason(&rules); reason != "" {
		return mermaidRefused(repository.FileUnreadable, reason)
	}
	// Without its own list this command reads the shared corpus; with one
	// it reads only what that list leaves, replacing the shared scan
	// exclusions for this command and no other.
	var shared []string
	if !rules.hasExclude {
		var err error
		if shared, err = document.ScanExcludeDirectories(); err != nil {
			return mermaidRefused(repository.ConfigUnusable, err.Error())
		}
	}
	selected, refused := mermaidSelect(tree, files, stdin, rules.exclude, shared, !rules.hasExclude)
	if refused != nil {
		return mermaidRefused(refused.code, refused.reason)
	}
	report := NewReport(validatorMermaid, "diagram")
	for _, document := range selected {
		inspectMermaidDocument(report, document, rules)
	}
	return report
}

// mermaidSelect resolves the narrowed selection or the declared surface.
// A selection naming an excluded path is skipped, not refused: a pre-commit
// run hands over every staged path, and a move into an archive stages files
// the repository has declared out of scope. A narrowed selection consults
// only the validator list; the walk consults the list in force for it.
func mermaidSelect(tree Tree, files []string, stdin *string, excluded, shared []string, useShared bool) ([]selectedDocument, *mermaidRefusal) {
	if len(files) > 0 {
		return mermaidSelectNamed(tree, files, stdin, excluded)
	}
	var selected []selectedDocument
	for _, path := range tree.Files() {
		if !isMarkdown(path) {
			continue
		}
		if useShared && scanExcluded(path, shared) || !useShared && matchesAny(excluded, path) {
			continue
		}
		text, missing, unreadable := readSelected(tree, path, path)
		if unreadable != "" {
			return nil, &mermaidRefusal{repository.FileUnreadable, unreadable}
		}
		if !missing {
			selected = append(selected, selectedDocument{path: path, text: text})
		}
	}
	return selected, nil
}

// mermaidSelectNamed reads the named files, - naming standard input. A named
// file that cannot be read refuses the run.
func mermaidSelectNamed(tree Tree, files []string, stdin *string, excluded []string) ([]selectedDocument, *mermaidRefusal) {
	var selected []selectedDocument
	for _, path := range files {
		if matchesAny(excluded, path) {
			continue
		}
		if path == "-" {
			if stdin == nil {
				return nil, &mermaidRefusal{repository.FileUnreadable, "-: cannot be read"}
			}
			selected = append(selected, selectedDocument{path: "-", text: *stdin})
			continue
		}
		text, refused := mermaidReadNamed(tree, path)
		if refused != nil {
			return nil, refused
		}
		selected = append(selected, selectedDocument{path: path, text: text})
	}
	return selected, nil
}

// mermaidReadNamed reads one named file, which may not pass through a link.
func mermaidReadNamed(tree Tree, path string) (string, *mermaidRefusal) {
	if tree.PassesThroughLink(path) {
		return "", &mermaidRefusal{
			repository.PathEscapesRoot,
			path + ": passes through a symbolic link, which RHINO never follows",
		}
	}
	text, readErr := tree.Read(path)
	switch {
	case readErr == nil:
		return text, nil
	case readErr.Kind == ReadMissing:
		return "", &mermaidRefusal{repository.FileMissing, path + ": does not exist"}
	default:
		return "", &mermaidRefusal{repository.FileUnreadable, path + ": cannot be read"}
	}
}

// graphemeCount measures a visible segment in extended grapheme clusters,
// the units a reader counts.
func graphemeCount(text string) int {
	count := 0
	segments := uniseg.NewGraphemes(text)
	for segments.Next() {
		count++
	}
	return count
}

// mermaidRefused is a diagram run that did not happen.
func mermaidRefused(code repository.ErrorCode, reason string) *Report {
	report := NewReport(validatorMermaid, "diagram")
	report.Refusal = &reason
	report.RefusalCode = code
	return report
}
