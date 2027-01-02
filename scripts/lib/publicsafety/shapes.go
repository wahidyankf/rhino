package publicsafety

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// The refusals of a shape set. None of them quotes a row.
const (
	errShapesAbsent     scanError = "shape set is absent: publication is ineligible"
	errShapesUnreadable scanError = "shape set is unreadable: publication is ineligible"
	errShapesEmpty      scanError = "shape set is empty: an empty set cannot be distinguished from " +
		"a set that found nothing, so publication is ineligible"
)

const (
	rowIncomplete = "a class, a kind, and a pattern are required"
	rowLiteral    = "a public repository's shape set states shapes only, and a literal row is the private term itself"
	rowClass      = "unknown class"
	rowUnusable   = "the pattern is not a usable regular expression"
	rowPrefix     = "the pattern carries a known credential prefix"
	rowConnection = "the pattern looks like a connection string"
)

// blockedPath stands for a path that is itself prohibited.
const blockedPath = "<blocked-path>"

// asciiSpace is the white space that makes a row blank.
const asciiSpace = " \t\r\n\v\f"

// shape is one row of the shape set.
type shape struct {
	class   string
	pattern string
}

// malformed is the refusal of one row, named by its line number only.
func malformed(line int, reason string) error {
	return scanError(fmt.Sprintf("malformed shape set at line %d: %s", line, reason))
}

// shapeClasses is the closed set of classes a row may name.
func shapeClasses() []string {
	return []string{"maintainer-path", "internal-host", "private-address", "private-topology", "credential-assignment"}
}

// cutField splits the next space- or tab-separated field from a row.
func cutField(row string) (string, string) {
	row = strings.TrimLeft(row, " \t")
	end := strings.IndexAny(row, " \t")
	if end < 0 {
		return row, ""
	}
	return row[:end], strings.TrimLeft(row[end:], " \t")
}

// parseRow reads one row: a class, a kind, and then the rest of the line, which
// may hold spaces. It reports false for a blank line or a comment.
func parseRow(line int, row string) (shape, bool, error) {
	trimmed := strings.TrimLeft(row, asciiSpace)
	if trimmed == "" || strings.HasPrefix(trimmed, "#") {
		return shape{}, false, nil
	}
	class, rest := cutField(row)
	kind, rest := cutField(rest)
	pattern := strings.TrimRight(rest, " \t")
	switch {
	case class == "" || kind == "" || pattern == "":
		return shape{}, false, malformed(line, rowIncomplete)
	// Kind before class: a literal row is the more specific fault.
	case kind != "regex":
		return shape{}, false, malformed(line, rowLiteral)
	case !slices.Contains(shapeClasses(), class):
		return shape{}, false, malformed(line, rowClass)
	}
	return shape{class: class, pattern: pattern}, true, nil
}

// credentialShaped refuses a pattern that would publish a credential to anyone
// who clones the repository.
func credentialShaped(line int, pattern string) error {
	prefix := regexp.MustCompile(
		`(ghp_|gho_|ghu_|ghs_|ghr_|github_pat_|xox[baprs]-|AKIA|ASIA|AIza|glpat-|dop_v1_|-----BEGIN)`)
	if prefix.MatchString(pattern) {
		return malformed(line, rowPrefix)
	}
	connection := regexp.MustCompile(`(?m)^[a-zA-Z][a-zA-Z0-9+.-]*://[^[:space:]/@]+:[^[:space:]/@]+@`)
	if connection.MatchString(pattern) {
		return malformed(line, rowConnection)
	}
	return nil
}

// loadShapes validates the shape set before it is trusted.
func loadShapes(ctx context.Context, dependencies Dependencies, name string) ([]shape, error) {
	if !dependencies.Files.Exists(name) {
		return nil, errShapesAbsent
	}
	if !dependencies.Files.Readable(name) {
		return nil, errShapesUnreadable
	}
	content, err := dependencies.Files.Read(name)
	if err != nil {
		return nil, errShapesUnreadable
	}
	var shapes []shape
	for index, row := range strings.Split(strings.ReplaceAll(string(content), "\x00", ""), "\n") {
		parsed, found, err := parseRow(index+1, row)
		if err != nil {
			return nil, err
		}
		if !found {
			continue
		}
		if !dependencies.Matcher.Usable(ctx, parsed.pattern) {
			return nil, malformed(index+1, rowUnusable)
		}
		if err := credentialShaped(index+1, parsed.pattern); err != nil {
			return nil, err
		}
		shapes = append(shapes, parsed)
	}
	if len(shapes) == 0 {
		return nil, errShapesEmpty
	}
	return shapes, nil
}
