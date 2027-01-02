// The YAML front matter and TOML emitters of harness adapters.

package application

import (
	"fmt"
	"sort"
	"strings"

	repository "github.com/wahidyankf/rhino/internal/repository/domain"
)

func renderHarnessFrontMatter(fields map[string]*harnessRenderField, route string) (string, string, bool) {
	var out strings.Builder
	out.WriteString("---\n")
	for _, field := range sortedHarnessFieldNames(fields) {
		if value, ok := fields[field]; ok {
			switch {
			case value.scalar != nil && value.binding:
				out.WriteString(field + ": " + harnessYAMLBindingScalar(*value.scalar) + "\n")
			case value.scalar != nil:
				renderHarnessYAMLField(&out, field, *value.scalar, "")
			case value.isMember:
				renderHarnessYAMLField(&out, field, strings.Join(value.members, ", "), "")
			case value.isEntry:
				renderHarnessYAMLEntries(&out, field, value)
			case value.isSeq:
				out.WriteString(field + ":\n")
				for _, item := range value.sequence {
					out.WriteString("  - " + harnessYAMLItem(item) + "\n")
				}
			}
		}
	}
	out.WriteString("---\n\n")
	out.WriteString(route)
	out.WriteString("\n")
	return out.String(), "", false
}

// renderHarnessYAMLEntries writes an entry field as a mapping, a nested entry
// as a mapping one level deeper.
func renderHarnessYAMLEntries(out *strings.Builder, field string, value *harnessRenderField) {
	out.WriteString(field + ":\n")
	for _, name := range sortedHarnessEntryNames(value.entries) {
		entry := value.entries[name]
		if entry.scalar != nil {
			renderHarnessYAMLField(out, harnessYAMLItem(name), *entry.scalar, "  ")
			continue
		}
		out.WriteString("  " + harnessYAMLItem(name) + ":\n")
		for _, nested := range sortedHarnessNestedNames(entry.nested) {
			renderHarnessYAMLField(out, harnessYAMLItem(nested), entry.nested[nested], "    ")
		}
	}
}

func sortedHarnessFieldNames(fields map[string]*harnessRenderField) []string {
	names := make([]string, 0, len(fields))
	for name := range fields {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

func sortedHarnessEntryNames(entries map[string]harnessEntryValue) []string {
	names := make([]string, 0, len(entries))
	for name := range entries {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

func sortedHarnessNestedNames(nested map[string]string) []string {
	names := make([]string, 0, len(nested))
	for name := range nested {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

func renderHarnessTOML(fields map[string]*harnessRenderField) (string, string, bool) {
	var out strings.Builder
	for _, field := range sortedHarnessFieldNames(fields) {
		if value, ok := fields[field]; ok {
			switch {
			case value.scalar != nil:
				out.WriteString(field + " = " + harnessTOMLScalar(*value.scalar) + "\n")
			case value.isMember:
				out.WriteString(field + " = " + harnessTOMLScalar(strings.Join(value.members, ", ")) + "\n")
			case value.isEntry:
				renderHarnessTOMLTable(&out, field, value)
			case value.isSeq:
				out.WriteString(field + " = " + harnessTOMLArray(value.sequence) + "\n")
			}
		}
	}
	return out.String(), "", false
}

// renderHarnessTOMLTable writes an entry field as a table: every value before
// any nested table, because a TOML table header ends the table whose values
// precede it.
func renderHarnessTOMLTable(out *strings.Builder, field string, value *harnessRenderField) {
	out.WriteString("[" + field + "]\n")
	names := sortedHarnessEntryNames(value.entries)
	for _, name := range names {
		if entry := value.entries[name]; entry.scalar != nil {
			out.WriteString(harnessTOMLKey(name) + " = " + harnessTOMLScalar(*entry.scalar) + "\n")
		}
	}
	for _, name := range names {
		entry := value.entries[name]
		if entry.nested == nil {
			continue
		}
		out.WriteString("[" + field + "." + harnessTOMLKey(name) + "]\n")
		for _, nested := range sortedHarnessNestedNames(entry.nested) {
			out.WriteString(harnessTOMLKey(nested) + " = " + harnessTOMLScalar(entry.nested[nested]) + "\n")
		}
	}
}

func renderHarnessYAMLField(out *strings.Builder, field, value, indentation string) {
	if scalar, ok := harnessYAMLScalarOf(value); ok {
		out.WriteString(indentation + field + ": " + scalar + "\n")
		return
	}
	out.WriteString(indentation + field + ": |-\n")
	for _, line := range harnessLines(value) {
		out.WriteString(indentation + "  " + line + "\n")
	}
}

func harnessYAMLScalarOf(value string) (string, bool) {
	if value == "" || strings.HasPrefix(value, "-") || strings.IndexFunc(value, harnessOutside(" -_.")) >= 0 {
		return "", false
	}
	return value, true
}

// harnessReservedPlain are the words YAML parsers read as something other than text when written plain.
func harnessReservedPlain() map[string]bool {
	return map[string]bool{
		yamlNull: true, "true": true, "false": true, "yes": true, "no": true, "on": true, "off": true, "y": true, "n": true,
	}
}

// harnessYAMLBindingScalar writes a model or effort plain only when it starts with a letter, holds only letters,
// digits, `.`, `_`, `/`, and `-`, and is not a reserved word. Anything else, such as a value holding `#` or `:`, is
// a double-quoted scalar.
func harnessYAMLBindingScalar(value string) string {
	if value == "" || harnessReservedPlain()[strings.ToLower(value)] {
		return repository.Quote(value)
	}
	for i, character := range value {
		// A letter may stand anywhere; a digit or ._/- only after the first rune.
		if !harnessASCIILetter(character) && (i == 0 || harnessOutside("._/-")(character)) {
			return repository.Quote(value)
		}
	}
	return value
}

// One block-sequence item: plain when YAML reads it back unchanged,
// otherwise a double-quoted scalar, whose JSON spelling YAML also accepts.
func harnessYAMLItem(value string) string {
	if plain, ok := harnessYAMLScalarOf(value); ok {
		return plain
	}
	return repository.Quote(value)
}

// A key as written: bare when TOML reads it back as written, otherwise
// quoted, as a `*` entry must be.
func harnessTOMLKey(key string) string {
	if key == "" || strings.IndexFunc(key, harnessOutside("-_.")) >= 0 {
		return harnessTOMLScalar(key)
	}
	return key
}

func harnessTOMLScalar(value string) string {
	return harnessTOMLString(value)
}

// harnessTOMLString renders one TOML string the way the oracle's TOML
// writer does: a pretty basic string when nothing needs escaping, a literal
// string when only quotes or backslashes would, a pretty multi-line string
// when only double quotes stand in the way, a multi-line literal when only
// single quotes do, and an escaped fallback when control codes force one.
// The order matters: each form is the first the writer accepts.
func harnessTOMLString(value string) string {
	shape := harnessTOMLScan([]byte(value))
	if shape.escapeCodes {
		return harnessTOMLBasic(value, shape.newline, shape.newline)
	}
	if !shape.newline {
		if written, ok := harnessTOMLSingleLine(value, shape); ok {
			return written
		}
	}
	switch {
	case !shape.escape && shape.maxDouble <= harnessTOMLQuoteRun:
		return harnessTOMLBasic(value, true, shape.newline)
	case shape.maxSingle <= harnessTOMLQuoteRun:
		if shape.newline {
			return "'''\n" + value + "'''"
		}
		return "'''" + value + "'''"
	default:
		return harnessTOMLBasic(value, shape.newline, shape.newline)
	}
}

// harnessTOMLQuoteRun is the most quotes a multi-line string holds in a row
// before its closing delimiter would end it.
const harnessTOMLQuoteRun = 2

// harnessTOMLShape records what a value holds that decides its TOML form.
type harnessTOMLShape struct {
	escape      bool
	escapeCodes bool
	newline     bool
	maxSingle   int
	maxDouble   int
}

// harnessTOMLScan records the backslashes, line breaks and other controls a
// value holds, and its longest runs of each quote. A tab is always allowed;
// it stays neutral here.
func harnessTOMLScan(bytes []byte) harnessTOMLShape {
	shape := harnessTOMLShape{
		escape:      false,
		escapeCodes: false,
		newline:     false,
		maxSingle:   harnessLongestRun(bytes, '\''),
		maxDouble:   harnessLongestRun(bytes, '"'),
	}
	for _, char := range bytes {
		switch {
		case char == '\\':
			shape.escape = true
		case char == '\t':
		case char == '\n':
			shape.newline = true
		case char <= 0x1f || char == 0x7f:
			shape.escapeCodes = true
		}
	}
	return shape
}

// harnessLongestRun counts the longest run of one byte.
func harnessLongestRun(bytes []byte, target byte) int {
	longest, run := 0, 0
	for _, char := range bytes {
		if char != target {
			run = 0
			continue
		}
		run++
		longest = max(longest, run)
	}
	return longest
}

// harnessTOMLSingleLine writes a one-line value as a basic string when it
// needs no escape, else as a literal string when it holds no single quote.
func harnessTOMLSingleLine(value string, shape harnessTOMLShape) (string, bool) {
	if !shape.escape && shape.maxDouble == 0 {
		return harnessTOMLBasic(value, false, false), true
	}
	if shape.maxSingle == 0 {
		return "'" + value + "'", true
	}
	return "", false
}

// harnessTOMLEscape reports the short escape for one byte that always
// escapes in its form, or false when the byte passes through or stops the
// run for a longer encoding.
func harnessTOMLEscape(char byte, multiLine bool) (string, bool) {
	switch char {
	case '\b':
		return "\\b", true
	case '\t':
		return "\\t", true
	case '\n':
		if !multiLine {
			return "\\n", true
		}
	case '\f':
		return "\\f", true
	case '\r':
		return "\\r", true
	case '\\':
		return "\\\\", true
	}
	return "", false
}

// harnessTOMLBasic escapes one basic string, single- or multi-line. A
// multi-line string keeps newlines raw and tolerates up to two double quotes
// in a row; anything longer, and every other control, escapes.
func harnessTOMLBasic(value string, multiLine, newlinePrefix bool) string {
	var out strings.Builder
	delimiter, allowedQuotes := "\"", 0
	if multiLine {
		delimiter, allowedQuotes = "\"\"\"", harnessTOMLQuoteRun
	}
	out.WriteString(delimiter)
	if multiLine && newlinePrefix {
		out.WriteByte('\n')
	}
	stream := []byte(value)
	for len(stream) != 0 {
		unescapedEnd, escaped, hasEscaped := harnessTOMLRun(stream, allowedQuotes, multiLine)
		out.Write(stream[:unescapedEnd])
		out.WriteString(escaped)
		stream = stream[unescapedEnd:]
		if hasEscaped {
			stream = stream[1:]
			continue
		}
		if len(stream) != 0 {
			fmt.Fprintf(&out, "\\u%04X", stream[0])
			stream = stream[1:]
		}
	}
	out.WriteString(delimiter)
	return out.String()
}

// harnessTOMLRun measures the run of bytes that need no escape, and returns
// the escape for the byte that ends it, if it has a short one. A byte that
// ends the run with no short escape needs a \uXXXX.
func harnessTOMLRun(stream []byte, allowedQuotes int, multiLine bool) (int, string, bool) {
	runQuotes := 0
	for index, char := range stream {
		if char != '"' {
			runQuotes = 0
		} else if runQuotes++; allowedQuotes < runQuotes {
			return index, "\\\"", true
		}
		// A multi-line string keeps newlines raw; every shorter form
		// escapes them. Any other control stops the run for a \uXXXX.
		if escape, ok := harnessTOMLEscape(char, multiLine); ok {
			return index, escape, true
		}
		if (char <= 0x1f || char == 0x7f) && (char != 0x0a || !multiLine) {
			return index, "", false
		}
	}
	return len(stream), "", false
}

func harnessTOMLArray(values []string) string {
	items := make([]string, 0, len(values))
	for _, value := range values {
		items = append(items, harnessTOMLString(value))
	}
	return "[" + strings.Join(items, ", ") + "]"
}
