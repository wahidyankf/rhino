// Pure helpers over paths, text, and lists that more than one context uses.

package application

import (
	"slices"
	"strings"
	"time"
	"unicode"

	repository "github.com/wahidyankf/rhino/internal/repository/domain"
)

// harnessASCIILetter reports whether a rune is an ASCII letter.
func harnessASCIILetter(character rune) bool {
	return character < unicode.MaxASCII && unicode.IsLetter(character)
}

// harnessASCIIAlnum reports whether a rune is an ASCII letter or digit.
func harnessASCIIAlnum(character rune) bool {
	return harnessASCIILetter(character) || '0' <= character && character <= '9'
}

// harnessOutside returns a test for a rune that is neither an ASCII letter or
// digit nor one of the extra runes.
func harnessOutside(extra string) func(rune) bool {
	return func(character rune) bool {
		return !harnessASCIIAlnum(character) && !strings.ContainsRune(extra, character)
	}
}

func quoteList(values []string) string {
	quoted := make([]string, 0, len(values))
	for _, value := range values {
		quoted = append(quoted, repository.Quote(value))
	}
	return strings.Join(quoted, ",")
}

// isURIScheme answers whether a prefix is a URI scheme: nonempty,
// opening with an ASCII letter, then letters, digits, or `+`, `.`, `-`.
func isURIScheme(prefix string) bool {
	if prefix == "" || !harnessASCIILetter(rune(prefix[0])) {
		return false
	}
	return strings.IndexFunc(prefix, harnessOutside("+.-")) < 0
}

// isISODate reports YYYY-MM-DD dates the calendar actually has. The calendar
// check is the point: a well-shaped 2026-02-30 is the failure a pattern match
// cannot see.
func isISODate(value string) bool {
	year, rest, found := strings.Cut(value, "-")
	month, day, foundDay := strings.Cut(rest, "-")
	if !found || !foundDay || !isISODateShape(year, month, day) {
		return false
	}
	monthNumber, dayNumber := digits(month), digits(day)
	return monthNumber >= 1 && monthNumber <= 12 && dayNumber >= 1 && dayNumber <= daysIn(digits(year), monthNumber)
}

// isISODateShape reports whether the parts are four, two and two decimal
// digits.
func isISODateShape(year, month, day string) bool {
	if len(year) != 4 || len(month) != 2 || len(day) != 2 {
		return false
	}
	return strings.IndexFunc(year+month+day, func(character rune) bool { return character < '0' || character > '9' }) < 0
}

func digits(value string) int {
	number := 0
	for i := range len(value) {
		number = number*decimalBase + int(value[i]-'0')
	}
	return number
}

// daysIn reports how many days a month of the Gregorian calendar has: day zero
// of the next month is the last day of this one.
func daysIn(year, month int) int {
	return time.Date(year, time.Month(month)+1, 0, 0, 0, 0, 0, time.UTC).Day()
}

// decimalBase is the base of the digit runs the validators read.
const decimalBase = 10

func contains(values []string, want string) bool {
	return slices.Contains(values, want)
}

// isExactPath answers whether a path is exact and repository-relative: no
// emptiness, no leading slash, no dot segments, no separators smuggled in a
// segment, and no glob metacharacters.
func isExactPath(path string) bool {
	if strings.TrimSpace(path) == "" || strings.HasPrefix(path, "/") {
		return false
	}
	for part := range strings.SplitSeq(path, "/") {
		if part == "" || part == "." || part == ".." {
			return false
		}
		if strings.ContainsRune(part, '\\') || strings.ContainsAny(part, "*?[]{}") {
			return false
		}
	}
	return true
}

// readmeTargets resolves every Markdown link target in an index against the
// index's own directory. Absolute links, schemes, and climbs past the root
// are not repository targets and are skipped rather than reported.
func readmeTargets(source, text string) map[string]bool {
	linked := map[string]bool{}
	tails := strings.Split(text, "](")[1:]
	for _, tail := range tails {
		before, _, ok := strings.Cut(tail, ")")
		if !ok {
			continue
		}
		target := before
		if fields := strings.Fields(target); len(fields) > 0 {
			target = fields[0]
		} else {
			continue
		}
		if index := strings.IndexAny(target, "?#"); index >= 0 {
			target = target[:index]
		}
		if resolved, ok := readmeResolve(source, target); ok {
			linked[resolved] = true
		}
	}
	return linked
}

func readmeResolve(source, target string) (string, bool) {
	if target == "" || strings.HasPrefix(target, "/") || strings.Contains(target, "://") || strings.HasPrefix(target, "mailto:") {
		return "", false
	}
	var parts []string
	if before, _, found := strings.CutLast(source, "/"); found {
		parts = slices.DeleteFunc(strings.Split(before, "/"), func(part string) bool { return part == "" })
	}
	parts, ok := readmeWalk(parts, target)
	if !ok || len(parts) == 0 {
		return "", false
	}
	return strings.Join(parts, "/"), true
}

// readmeWalk applies a relative target's segments to a directory's parts; a
// .. above the root fails.
func readmeWalk(parts []string, target string) ([]string, bool) {
	for part := range strings.SplitSeq(target, "/") {
		switch part {
		case "", ".":
		case "..":
			if len(parts) == 0 {
				return nil, false
			}
			parts = parts[:len(parts)-1]
		default:
			parts = append(parts, part)
		}
	}
	return parts, true
}

// isMarkdown reports whether a path names a Markdown file, whatever case
// its extension shouts in.
func isMarkdown(path string) bool {
	base := path
	if index := strings.LastIndex(base, "/"); index >= 0 {
		base = base[index+1:]
	}
	dot := strings.LastIndex(base, ".")
	if dot < 0 {
		return false
	}
	return strings.EqualFold(base[dot+1:], "md")
}

// all reports whether every item satisfies the predicate.
func all(items []string, predicate func(string) bool) bool {
	return !slices.ContainsFunc(items, func(item string) bool { return !predicate(item) })
}
