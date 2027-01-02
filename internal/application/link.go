// Internal-link validation: local targets resolve inside the repository.

package application

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/wahidyankf/rhino/internal/application/config"
	repository "github.com/wahidyankf/rhino/internal/repository/domain"
)

// linkInline matches `[text](destination)`, with an optional title the
// destination stops before. The opening bracket is part of the match so the
// character before it can be inspected: `![alt](src)` is an image, and an
// image is not a document link.
var linkInline = regexp.MustCompile(`\[[^\]]*\]\(\s*<?([^)<>\s]*)>?(?:\s+"[^"]*")?\s*\)`)

// linkDefinition matches `[label]: destination`, the reference-style
// definition. The definition is what carries the target, so it is what gets
// checked.
var linkDefinition = regexp.MustCompile(`^\s{0,3}\[[^\]]+\]:\s*<?([^>\s]+)>?`)

// linkFault is why a local target is not reachable.
type linkFault int

const (
	linkMalformed linkFault = iota
	linkOutside
	linkMissing
)

func (fault linkFault) kind() string {
	switch fault {
	case linkMalformed:
		return "internal-link-malformed"
	case linkOutside:
		return "internal-link-outside-repository"
	case linkMissing:
		fallthrough
	default:
		return "internal-link-missing"
	}
}

func (fault linkFault) message(destination string) string {
	readable := strings.ReplaceAll(destination, "\x00", "\\0")
	switch fault {
	case linkMalformed:
		return "`" + readable + "` is not a usable path"
	case linkOutside:
		return "`" + readable + "` resolves outside the repository"
	case linkMissing:
		fallthrough
	default:
		return "`" + readable + "` does not exist"
	}
}

// linkDestination is one link target with the line it appears on.
type linkDestination struct {
	line int
	raw  string
}

// checkInternalLinks reports the local links that do not resolve.
func checkInternalLinks(document *config.Document, tree Tree) *Report {
	mapping, ok := document.PolicyGroup("markdown", validatorInternalLink)
	if !ok {
		return undeclaredReport(validatorInternalLink, "link", "policies.markdown.internal-link")
	}
	excluded, refusal := decodeInternalLink(mapping)
	if refusal != nil {
		return internalLinkRefused(repository.ConfigUnusable, refusal.Error())
	}
	if err := compileGlobs(excluded); err != nil {
		return internalLinkRefused(repository.ConfigUnusable, "md-internal-link.exclude-sources: "+err.Error())
	}
	// The shared scan exclusions select the corpus before any read: an
	// unreadable file inside an excluded directory never refuses the run.
	// A validator-excluded source stays readable as a link target below.
	shared, err := document.ScanExcludeDirectories()
	if err != nil {
		return internalLinkRefused(repository.ConfigUnusable, err.Error())
	}
	report := NewReport(validatorInternalLink, "link")
	for _, path := range scanMarkdown(tree.Files(), shared) {
		text, absent, unreadable := readSelected(tree, path, path)
		if unreadable != "" {
			return internalLinkRefused(repository.FileUnreadable, unreadable)
		}
		// An excluded source is read but not scanned for links. It stays in
		// the corpus as a perfectly valid target for links elsewhere.
		if !absent && !matchesAny(excluded, path) {
			inspectLinks(tree, path, text, report)
		}
	}
	return report
}

// inspectLinks checks each local link in one source. Inspection continues
// past a fault: a malformed target in one file must not hide a missing one
// in the next.
func inspectLinks(tree Tree, path, text string, report *Report) {
	for _, destination := range linkDestinations(text) {
		target, ok := linkLocal(destination.raw)
		if !ok {
			continue
		}
		report.Inspected++
		if fault, failed := resolveLink(tree, path, target); failed {
			finding := NewFinding(fault.kind(), path, fault.message(destination.raw))
			at := destination.line
			finding.Line = &at
			report.Findings = append(report.Findings, finding)
		}
	}
}

// decodeInternalLink projects the declared exclusion list. The key is
// required in shape but not in presence: a surface that excludes nothing and
// one whose exclusions were forgotten have to look different, except here the
// oracle defaults an absent list to empty, so this port does too.
func decodeInternalLink(mapping map[string]any) ([]string, error) {
	if unknown, stray := unknownKey(mapping, "exclude-sources"); stray {
		return nil, fmt.Errorf("%w `%s`", errPoliciesMarkdownInternalLinkNames, unknown)
	}
	raw, present := mapping["exclude-sources"]
	if !present {
		return nil, nil
	}
	items, ok := raw.([]any)
	if !ok {
		return nil, errMdInternalLinkExcludeSources
	}
	var excluded []string
	for _, item := range items {
		pattern, ok := item.(string)
		if !ok {
			return nil, errMdInternalLinkExcludeSources
		}
		excluded = append(excluded, pattern)
	}
	return excluded, nil
}

// linkDestinations lists every link destination in a document with its line.
func linkDestinations(text string) []linkDestination {
	var found []linkDestination
	for _, line := range proseLines(text) {
		// Link syntax inside backticks is a quotation of a link, the way a
		// fenced block is: documentation explaining a convention writes
		// `[name](name)` and means the characters, not the destination.
		content := withoutCodeSpans(line.text)
		for _, match := range linkInline.FindAllStringSubmatchIndex(content, -1) {
			if match[0] > 0 && content[match[0]-1] == '!' {
				continue
			}
			found = append(found, linkDestination{line: line.number, raw: content[match[2]:match[3]]})
		}
		if match := linkDefinition.FindStringSubmatch(content); match != nil {
			found = append(found, linkDestination{line: line.number, raw: match[1]})
		}
	}
	return found
}

// linkLocal returns the repository-relative part of a destination, or false
// when the destination is not this repository's to resolve. A same-document
// fragment and a destination with a scheme belong to someone else's server,
// so both are skipped rather than reported.
func linkLocal(destination string) (string, bool) {
	if destination == "" || strings.HasPrefix(destination, "#") || hasLinkScheme(destination) {
		return "", false
	}
	withoutFragment, _, _ := strings.Cut(destination, "#")
	path, _, _ := strings.Cut(withoutFragment, "?")
	return path, true
}

func hasLinkScheme(destination string) bool {
	scheme, _, ok := strings.Cut(destination, ":")
	return ok && isURIScheme(scheme)
}

func resolveLink(tree Tree, source, target string) (linkFault, bool) {
	if strings.ContainsRune(target, 0) {
		return linkMalformed, true
	}
	if strings.HasPrefix(target, "/") {
		// An absolute path is not repository-relative and names a location
		// the repository does not own, wherever it happens to resolve.
		return linkOutside, true
	}
	if target == "" {
		return 0, false
	}
	resolved, inside := joinRelative(source, target)
	// A target behind a filesystem link is never followed. Where the link
	// leads is not this repository's to answer for, so the target is
	// reported as outside it rather than as missing.
	if !inside || tree.PassesThroughLink(resolved) {
		return linkOutside, true
	}
	if resolved == "" || tree.Exists(resolved) {
		return 0, false
	}
	return linkMissing, true
}

// joinRelative resolves a relative target against the directory of its
// source; popping past the root is leaving the repository.
func joinRelative(source, target string) (string, bool) {
	segments := strings.Split(source, "/")
	segments = segments[:len(segments)-1]
	for segment := range strings.SplitSeq(target, "/") {
		switch segment {
		case "", ".":
		case "..":
			if len(segments) == 0 {
				return "", false
			}
			segments = segments[:len(segments)-1]
		default:
			segments = append(segments, segment)
		}
	}
	return strings.Join(segments, "/"), true
}

// withoutCodeSpans returns a line with its inline code spans removed. A span
// between backticks is shown rather than acted on, the same way a fenced
// block is. The run length has to match, so a line demonstrating backticks
// inside backticks is not cut short, and a run with no partner is a literal
// backtick rather than an opener.
func withoutCodeSpans(line string) string {
	var out strings.Builder
	rest := line
	for {
		start := strings.IndexByte(rest, '`')
		if start < 0 {
			out.WriteString(rest)
			return out.String()
		}
		out.WriteString(rest[:start])
		opened := rest[start:]
		run := 0
		for run < len(opened) && opened[run] == '`' {
			run++
		}
		delimiter := opened[:run]
		body := opened[run:]
		end := strings.Index(body, delimiter)
		if end < 0 {
			out.WriteString(opened)
			return out.String()
		}
		rest = body[end+run:]
	}
}

// internalLinkRefused is an internal link run that did not happen.
func internalLinkRefused(code repository.ErrorCode, reason string) *Report {
	report := NewReport(validatorInternalLink, "link")
	report.Refusal = &reason
	report.RefusalCode = code
	return report
}
