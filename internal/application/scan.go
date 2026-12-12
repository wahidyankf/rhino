// Scanning: path selection over the read-only tree.

package application

import (
	"fmt"
	"slices"
	"sort"
	"strings"
)

// Match reports whether a repository-relative path matches a declared glob.
// Case-insensitive; ** spans separators, * and ? stay inside one segment.
// An absolute or climbing pattern never matches: silently governing nothing
// would be worse than refusing, and the compiler reports that earlier.
func Match(pattern, path string) (bool, error) {
	if strings.HasPrefix(pattern, "/") || isClimbing(pattern) {
		return false, fmt.Errorf("`%s` %w", pattern, errMustBeRelativeToThe)
	}
	if err := checkBrackets(pattern); err != nil {
		return false, fmt.Errorf("`%s`: %w", pattern, err)
	}
	patternSegments := strings.Split(strings.ToLower(pattern), "/")
	pathSegments := strings.Split(strings.ToLower(path), "/")
	return matchSegments(patternSegments, pathSegments), nil
}

// checkBrackets refuses a pattern with an unterminated character class. A
// bad pattern that matched nothing would be a policy that quietly governs
// nothing.
func checkBrackets(pattern string) error {
	for index := 0; index < len(pattern); index++ {
		if pattern[index] != '[' {
			continue
		}
		index = bracketClose(pattern, index+1)
		if index >= len(pattern) {
			return errUnterminatedCharacterClass
		}
	}
	return nil
}

// bracketClose finds the `]` that closes a class opened just before inner;
// a leading `]`, after any negation, is a member rather than the close.
func bracketClose(pattern string, inner int) int {
	if inner < len(pattern) && (pattern[inner] == '!' || pattern[inner] == '^') {
		inner++
	}
	if inner < len(pattern) && pattern[inner] == ']' {
		inner++
	}
	for inner < len(pattern) && pattern[inner] != ']' {
		inner++
	}
	return inner
}

func isClimbing(pattern string) bool {
	return slices.Contains(strings.Split(pattern, "/"), "..")
}

func matchSegments(pattern, path []string) bool {
	if len(pattern) == 0 {
		return len(path) == 0
	}
	if pattern[0] == "**" {
		for i := 0; i <= len(path); i++ {
			if matchSegments(pattern[1:], path[i:]) {
				return true
			}
		}
		return false
	}
	if len(path) == 0 {
		return false
	}
	if !matchSegment(pattern[0], path[0]) {
		return false
	}
	return matchSegments(pattern[1:], path[1:])
}

// matchesValidated reports whether a glob the caller has already validated
// matches path. Match refuses a pattern on its shape alone, so a validated glob
// cannot fail here, and a refusal reads as no match.
func matchesValidated(glob, path string) bool {
	matched, err := Match(glob, path)
	return err == nil && matched
}

func matchSegment(pattern, name string) bool {
	return matchBytes([]byte(pattern), []byte(name))
}

// matchBytes matches one path segment. Character classes were validated by
// checkBrackets, so an opening bracket always closes here.
func matchBytes(pattern, name []byte) bool {
	patternAt, nameAt := 0, 0
	star := -1
	mark := 0
	for nameAt < len(name) {
		if width := singleMatch(pattern[patternAt:], name[nameAt]); width > 0 {
			patternAt += width
			nameAt++
			continue
		}
		switch {
		case patternAt < len(pattern) && pattern[patternAt] == '*':
			star = patternAt
			mark = nameAt
			patternAt++
		case star != -1:
			patternAt = star + 1
			mark++
			nameAt = mark
		default:
			return false
		}
	}
	for patternAt < len(pattern) && pattern[patternAt] == '*' {
		patternAt++
	}
	return patternAt == len(pattern)
}

// singleMatch is how many pattern bytes match one name character: a class,
// a `?` or the character itself; zero when the pattern's head does not
// match it. A `[` that opens no usable class never matches as a literal.
func singleMatch(rest []byte, char byte) int {
	switch {
	case len(rest) == 0:
		return 0
	case rest[0] == '[':
		end := classEnd(rest)
		if end >= 0 && classMatches(rest[1:end], char) {
			return end + 1
		}
		return 0
	case rest[0] == '?' || rest[0] == char:
		return 1
	}
	return 0
}

// classEnd returns the offset of the closing bracket, or -1.
func classEnd(pattern []byte) int {
	index := 1
	if index < len(pattern) && (pattern[index] == '!' || pattern[index] == '^') {
		index++
	}
	if index < len(pattern) && pattern[index] == ']' {
		index++
	}
	for index < len(pattern) {
		if pattern[index] == ']' {
			return index
		}
		index++
	}
	return -1
}

func classMatches(class []byte, char byte) bool {
	if len(class) > 0 && (class[0] == '!' || class[0] == '^') {
		return !classContains(class[1:], char)
	}
	return classContains(class, char)
}

// classContains reports whether a class's characters and ranges hold the
// character.
func classContains(class []byte, char byte) bool {
	matched := false
	for index := 0; index < len(class); index++ {
		if index+2 < len(class) && class[index+1] == '-' {
			matched = matched || class[index] <= char && char <= class[index+2]
			index += 2
			continue
		}
		matched = matched || class[index] == char
	}
	return matched
}

// scanExcluded mirrors the oracle's scan.is_excluded: whether any directory
// on the way to a file is one the repository excludes. The file's own name
// is never tested, so a file called `generated` is inspected while everything
// inside a directory called `generated` is not. Names match exactly, at any
// depth: a sibling that merely shares a prefix stays scanned.
func scanExcluded(path string, excluded []string) bool {
	segments := strings.Split(path, "/")
	for _, segment := range segments[:len(segments)-1] {
		if slices.Contains(excluded, segment) {
			return true
		}
	}
	return false
}

// scanFiles returns the walked files outside every shared-excluded directory,
// in walk order: the shared selection every scan-based validator starts from.
// An omitted scan section excludes nothing; the walk itself is unchanged.
func scanFiles(files, excluded []string) []string {
	if len(excluded) == 0 {
		return files
	}
	var out []string
	for _, file := range files {
		if !scanExcluded(file, excluded) {
			out = append(out, file)
		}
	}
	return out
}

// scanMarkdown returns the Markdown files outside every shared-excluded
// directory, in walk order: the shared corpus every Markdown validator reads.
func scanMarkdown(files, excluded []string) []string {
	var out []string
	for _, file := range files {
		if isMarkdown(file) && !scanExcluded(file, excluded) {
			out = append(out, file)
		}
	}
	return out
}

// Select returns the tree files matched by any of the globs, in sorted
// order. A bad pattern refuses the run: it would otherwise govern nothing.
func Select(files []string, key string, patterns []string) ([]string, error) {
	var selected []string
	seen := map[string]bool{}
	for _, pattern := range patterns {
		for _, file := range files {
			ok, err := Match(pattern, file)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", key, err)
			}
			if ok && !seen[file] {
				seen[file] = true
				selected = append(selected, file)
			}
		}
	}
	sortStrings(selected)
	return selected, nil
}

// sortStrings orders values ascending in O(n log n): a hand-written insertion
// sort is quadratic on the unordered key lists a map yields.
func sortStrings(values []string) {
	sort.Strings(values)
}
