// Directory-map validation: every directory in a declared tree documents its contents.
//
// Within a declared tree, every directory carries a README.md whose
// `## Directory Map` section lists each direct sibling exactly once with a
// resolvable relative target. A map that drifted from the tree is worse than
// no map, because it is believed.

package application

import (
	"fmt"
	"strings"

	"github.com/wahidyankf/rhino/internal/application/config"
	"github.com/wahidyankf/rhino/internal/domain"
)

// directoryMapSection is the one section a mapped README must carry.
const directoryMapSection = "## Directory Map"

// directoryMapReadme is the file a directory documents itself in.
const directoryMapReadme = "README.md"

func directoryMapValidate(document *config.Document, tree Tree, format Format, directory *string) Outcome {
	mapping, ok := document.PolicyGroup(groupGovernance, validatorDirectoryMap)
	if !ok {
		return undeclaredPolicy(validatorDirectoryMap, "directory", "policies.governance.directory-map", format)
	}
	trees, refusal := decodeDirectoryMap(mapping)
	if refusal != nil {
		return directoryMapRefused(format, domain.ConfigUnusable, refusal.Error())
	}
	if code, reason := directoryMapTreesRefusal(tree, trees); reason != "" {
		return directoryMapRefused(format, code, reason)
	}
	skipped, err := document.ScanExcludeDirectories()
	if err != nil {
		return directoryMapRefused(format, domain.ConfigUnusable, err.Error())
	}
	selected := trees
	if directory != nil {
		if code, reason := directoryMapSelectionRefusal(tree, *directory); reason != "" {
			return directoryMapRefused(format, code, reason)
		}
		selected = []string{*directory}
	}
	report := NewReport(validatorDirectoryMap, "directory")
	for _, path := range selected {
		for _, subdirectory := range directoryMapDirectories(tree.Files(), skipped, path) {
			report.Inspected++
			if reason := directoryMapInspect(tree, subdirectory, report); reason != nil {
				return directoryMapRefused(format, domain.FileUnreadable, reason.Error())
			}
		}
	}
	return report.Render(format)
}

// directoryMapTreesRefusal refuses a declared tree outside the root, or
// behind a link: that is not an absent tree, and skipping it would report a
// clean map nobody inspected.
func directoryMapTreesRefusal(tree Tree, trees []string) (domain.ErrorCode, string) {
	for _, declared := range trees {
		if !isExactPath(declared) {
			return domain.ConfigUnusable,
				fmt.Sprintf("policies.governance.directory-map.trees: `%s` is not an exact repository-relative path", declared)
		}
		if tree.PassesThroughLink(declared) {
			return domain.FileUnreadable, declared + ": passes through a symbolic link, which RHINO never follows"
		}
	}
	return domain.ConfigUnusable, ""
}

// directoryMapSelectionRefusal refuses a selected tree that is not a real
// directory. A selected tree replaces the declared ones rather than adding
// to them: `--directory` naming nothing is a mistake in the invocation, and
// reporting it as a clean walk of zero directories would be the wrong answer
// to the wrong question.
func directoryMapSelectionRefusal(tree Tree, directory string) (domain.ErrorCode, string) {
	if tree.PassesThroughLink(directory) {
		return domain.PathEscapesRoot, directory + " passes through a symbolic link, which RHINO never follows"
	}
	if !tree.IsDirectory(directory) {
		return domain.FileMissing, directory + " is not a directory in this repository"
	}
	return domain.ConfigUnusable, ""
}

// decodeDirectoryMap projects the declared map trees. Unknown keys refuse:
// a policy the tool silently ignored would be a check that never ran. An
// absent tree list holds nothing; a present one must hold mappings.
func decodeDirectoryMap(mapping map[string]any) ([]string, error) {
	if unknown, stray := unknownKey(mapping, "trees"); stray {
		return nil, fmt.Errorf("%w `%s`", errPoliciesGovernanceDirectoryMapNames, unknown)
	}
	raw, present := mapping["trees"]
	if !present || raw == nil {
		return nil, nil
	}
	items, ok := raw.([]any)
	if !ok {
		return nil, errDirectoryMapTreesNamesNo
	}
	trees := make([]string, 0, len(items))
	for _, item := range items {
		entry, ok := item.(map[string]any)
		if !ok {
			return nil, errDirectoryMapTreesNamesNo
		}
		if unknown, stray := unknownKey(entry, keyPath); stray {
			return nil, fmt.Errorf("%w `%s`", errDirectoryMapTreesNameUnknown, unknown)
		}
		path := valueAs[string](entry[keyPath])
		trees = append(trees, path)
	}
	return trees, nil
}

// directoryMapDirectories lists every directory at or under a tree, in path
// order. Derived from the exclusion-filtered file list rather than from a
// directory listing, because the read-only tree exposes files and a directory
// holding nothing is not a directory a README can be missing from.
func directoryMapDirectories(files, excluded []string, root string) []string {
	prefix := strings.TrimSuffix(root, "/") + "/"
	slashes := strings.Count(prefix, "/")
	seen := map[string]bool{}
	var out []string
	for _, path := range files {
		if !strings.HasPrefix(path, prefix) {
			continue
		}
		if scanExcluded(path, excluded) {
			continue
		}
		segments := strings.Split(path, "/")
		segments = segments[:len(segments)-1]
		for len(segments) >= slashes {
			joined := strings.Join(segments, "/")
			if !seen[joined] {
				seen[joined] = true
				out = append(out, joined)
			}
			segments = segments[:len(segments)-1]
		}
	}
	sortStrings(out)
	return out
}

// directoryMapEntry is one map target with its one-based line number.
type directoryMapEntry struct {
	line   int
	target string
}

// directoryMapInspect checks one directory's map, recording findings. It
// answers nil when the directory was inspected, and the refusal reason when
// its README exists but could not be read: a README that exists and cannot be
// opened is not a missing README, and reporting it as one would tell a
// maintainer to write a file that is already there.
func directoryMapInspect(tree Tree, directory string, report *Report) error {
	readme := directory + "/" + directoryMapReadme
	text, readErr := tree.Read(readme)
	if readErr != nil {
		switch readErr.Kind {
		case ReadMissing:
			report.Findings = append(report.Findings, NewFinding("missing-readme", directory,
				"missing README: a mapped directory has to document its own contents"))
			return nil
		case ReadNotText:
			return fmt.Errorf("%s: %w", readme, errHoldsNoText)
		default:
			return reasonError(readme + ": " + readErr.Reason)
		}
	}
	entries, present := directoryMapEntries(text)
	if !present {
		report.Findings = append(report.Findings, NewFinding("missing-directory-map", readme,
			fmt.Sprintf("missing directory map: a mapped README needs a `%s` section", directoryMapSection)))
		return nil
	}
	directoryMapCoverage(tree, directory, readme, entries, report)
	return nil
}

// directoryMapCoverage reports each entry that resolves to no sibling, then
// each sibling no entry covers. Every entry resolves first, so an unusable
// one is reported as itself rather than as a sibling that went missing.
func directoryMapCoverage(tree Tree, directory, readme string, entries []directoryMapEntry, report *Report) {
	covered := map[string]bool{}
	for _, entry := range entries {
		if sibling, ok := directoryMapResolve(tree, directory, entry.target); ok {
			covered[sibling] = true
			continue
		}
		finding := NewFinding("invalid-map-entry", readme,
			fmt.Sprintf("invalid map entry `%s`: an entry has to name a direct sibling by a relative path that exists",
				strings.ReplaceAll(entry.target, "\x00", "\\0")))
		at := entry.line
		finding.Line = &at
		report.Findings = append(report.Findings, finding)
	}
	for _, sibling := range tree.Children(directory) {
		if sibling != readme && !covered[sibling] {
			report.Findings = append(report.Findings, NewFinding("missing-map-entry", readme,
				fmt.Sprintf("missing map entry for `%s`: every direct sibling appears exactly once", sibling)))
		}
	}
}

// directoryMapEntries reads a README's map section, or reports it absent. A
// section with no entries is present but empty: a directory with nothing
// beside its README has an empty map, and that is a complete map rather than
// a missing one.
func directoryMapEntries(text string) ([]directoryMapEntry, bool) {
	var entries []directoryMapEntry
	inside := false
	for index, line := range strings.Split(text, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "##") {
			if inside {
				break
			}
			inside = trimmed == directoryMapSection
			continue
		}
		if strings.HasPrefix(trimmed, "# ") && inside {
			break
		}
		if !inside {
			continue
		}
		if target, ok := directoryMapListEntry(trimmed); ok {
			entries = append(entries, directoryMapEntry{line: index + 1, target: target})
		}
	}
	if !inside {
		return nil, false
	}
	return entries, true
}

// directoryMapListEntry reads `- [Text](target)`, the one form a map entry takes.
func directoryMapListEntry(line string) (string, bool) {
	rest, found := strings.CutPrefix(line, "- ")
	if !found {
		rest, found = strings.CutPrefix(line, "* ")
		if !found {
			return "", false
		}
	}
	_, after, found := strings.Cut(rest, "](")
	if !found {
		return "", false
	}
	target, _, found := strings.Cut(after, ")")
	if !found {
		return "", false
	}
	return strings.TrimSpace(target), true
}

// directoryMapResolve answers the sibling an entry covers, or false when the
// entry is unusable. A map entry is narrower than an ordinary link: it may not
// be absolute, carry a scheme, leave its own directory, or point at something
// that is not there. A map is a claim about *this* directory, and an entry
// that addresses anywhere else is a claim about something the reader did not
// ask about.
func directoryMapResolve(tree Tree, directory, target string) (string, bool) {
	if !isRelativeTarget(target) {
		return "", false
	}
	withoutFragment, _, _ := strings.Cut(target, "#")
	path, _, _ := strings.Cut(withoutFragment, "?")
	segments, ok := directoryMapSegments(path)
	if !ok {
		return "", false
	}
	first, rest := segments[0], segments[1:]
	// An entry may address a sibling directly, or through that directory's own
	// README -- which is how a map links a subdirectory to something readable.
	sibling := directory + "/" + first
	var addressed string
	switch {
	case len(rest) == 0:
		addressed = sibling
	case len(rest) == 1 && rest[0] == directoryMapReadme:
		addressed = sibling + "/" + directoryMapReadme
	default:
		return "", false
	}
	return sibling, tree.Exists(addressed)
}

// isRelativeTarget reports whether a link target is a relative path: not
// empty, not absolute, holding no NUL and naming no URI scheme.
func isRelativeTarget(target string) bool {
	if target == "" || strings.ContainsRune(target, '\x00') || strings.HasPrefix(target, "/") {
		return false
	}
	scheme, _, found := strings.Cut(target, ":")
	return !found || !isURIScheme(scheme)
}

// directoryMapSegments splits a relative path into its named segments; a ..
// segment, or no segment, fails.
func directoryMapSegments(path string) ([]string, bool) {
	segments := []string{}
	for segment := range strings.SplitSeq(path, "/") {
		switch segment {
		case "", ".":
		case "..":
			return nil, false
		default:
			segments = append(segments, segment)
		}
	}
	return segments, len(segments) != 0
}

// isURIScheme answers whether a prefix is a URI scheme: nonempty,
// opening with an ASCII letter, then letters, digits, or `+`, `.`, `-`.
func isURIScheme(prefix string) bool {
	if prefix == "" || !harnessASCIILetter(rune(prefix[0])) {
		return false
	}
	return strings.IndexFunc(prefix, harnessOutside("+.-")) < 0
}

func directoryMapRefused(format Format, code domain.ErrorCode, reason string) Outcome {
	report := NewReport(validatorDirectoryMap, "directory")
	report.Refusal = &reason
	report.RefusalCode = code
	return report.Render(format)
}
