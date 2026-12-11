// Scanning: path selection over the read-only tree.
package application

import (
	"fmt"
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
		inner := index + 1
		if inner < len(pattern) && (pattern[inner] == '!' || pattern[inner] == '^') {
			inner++
		}
		if inner < len(pattern) && pattern[inner] == ']' {
			inner++
		}
		for inner < len(pattern) && pattern[inner] != ']' {
			inner++
		}
		if inner >= len(pattern) {
			return errUnterminatedCharacterClass
		}
		index = inner
	}
	return nil
}

func isClimbing(pattern string) bool {
	for _, segment := range strings.Split(pattern, "/") {
		if segment == ".." {
			return true
		}
	}
	return false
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
		if patternAt < len(pattern) && pattern[patternAt] == '[' {
			end := classEnd(pattern[patternAt:])
			if end >= 0 && classMatches(pattern[patternAt+1:patternAt+end], name[nameAt]) {
				patternAt += end + 1
				nameAt++
				continue
			}
			if star != -1 {
				patternAt = star + 1
				mark++
				nameAt = mark
				continue
			}
			return false
		}
		if patternAt < len(pattern) && (pattern[patternAt] == '?' || pattern[patternAt] == name[nameAt]) {
			patternAt++
			nameAt++
		} else if patternAt < len(pattern) && pattern[patternAt] == '*' {
			star = patternAt
			mark = nameAt
			patternAt++
		} else if star != -1 {
			patternAt = star + 1
			mark++
			nameAt = mark
		} else {
			return false
		}
	}
	for patternAt < len(pattern) && pattern[patternAt] == '*' {
		patternAt++
	}
	return patternAt == len(pattern)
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
	negate := false
	if len(class) > 0 && (class[0] == '!' || class[0] == '^') {
		negate = true
		class = class[1:]
	}
	matched := false
	for index := 0; index < len(class); index++ {
		if index+2 < len(class) && class[index+1] == '-' {
			if class[index] <= char && char <= class[index+2] {
				matched = true
			}
			index += 2
			continue
		}
		if class[index] == char {
			matched = true
		}
	}
	if negate {
		return !matched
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
		for _, name := range excluded {
			if segment == name {
				return true
			}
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
