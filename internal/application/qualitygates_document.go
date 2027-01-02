// Reading of one quality-gate workflow document.

package application

import (
	"slices"
	"strings"
)

// qualityCycleRow is one table row that declares the max-cycles input.
type qualityCycleRow struct {
	line  int
	cells []string
}

// qualityCycleRows finds the table rows whose first cell names the
// max-cycles input.
func qualityCycleRows(document qualityDocument) []qualityCycleRow {
	var rows []qualityCycleRow
	for _, line := range document.lines {
		cells, ok := qualityTableRow(line.text)
		if !ok || len(cells) == 0 || strings.Trim(cells[0], "`") != qualityCycleInput {
			continue
		}
		rows = append(rows, qualityCycleRow{line: line.number, cells: cells})
	}
	return rows
}

// qualityCycleBounded reports whether the row's default, in its last cell,
// and every integer it names lie within 1 to 3.
func qualityCycleBounded(cells []string) bool {
	defValue, defOk := parseCycleValue(strings.Trim(cells[len(cells)-1], "`"))
	if len(cells) <= 1 || !defOk || defValue < qualityCycleFloor || defValue > qualityCycleCeilingMax {
		return false
	}
	for _, cell := range cells[1:] {
		for _, value := range qualityIntegers(cell) {
			if value < qualityCycleFloor || value > qualityCycleCeilingMax {
				return false
			}
		}
	}
	return true
}

// parseCycleValue parses one cycle bound.
func parseCycleValue(text string) (int, bool) {
	value := 0
	for _, character := range text {
		if character < '0' || character > '9' {
			return 0, false
		}
		value = value*decimalBase + int(character-'0')
	}
	return value, len(text) > 0
}

// qualityLine is one Markdown line outside fenced code.
type qualityLine struct {
	number int
	text   string
}

// qualityHeading is one level-one or level-two heading among those lines.
type qualityHeading struct {
	number int
	level  int
	title  string
}

// qualityDocument is a Markdown file's lines outside fenced code, and the
// level-one and level-two headings among them. Fenced lines are examples,
// never structure.
type qualityDocument struct {
	lines    []qualityLine
	headings []qualityHeading
}

// parseQualityDocument parses one gate or propagation file the way the
// oracle does: fence-aware, level-one and level-two headings only.
func parseQualityDocument(text string) qualityDocument {
	var document qualityDocument
	// The oracle iterates text.lines, which drops a trailing newline
	// without producing a final empty line; Split keeps it, so the last
	// empty piece of a newline-terminated file is skipped.
	raw := strings.Split(text, "\n")
	if len(raw) > 0 && raw[len(raw)-1] == "" {
		raw = raw[:len(raw)-1]
	}
	fenced := false
	for index, line := range raw {
		number := index + 1
		trimmed := strings.TrimLeft(line, " \t")
		if strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~") {
			fenced = !fenced
			continue
		}
		if fenced {
			continue
		}
		for _, marker := range []struct {
			prefix string
			level  int
		}{{"# ", 1}, {"## ", 2}} {
			if title, ok := strings.CutPrefix(line, marker.prefix); ok {
				document.headings = append(document.headings, qualityHeading{
					number: number,
					level:  marker.level,
					title:  strings.TrimSpace(title),
				})
			}
		}
		document.lines = append(document.lines, qualityLine{number: number, text: line})
	}
	return document
}

// heading answers the first level-two heading with an exact title, with its
// position among all headings and its line number.
func (d qualityDocument) heading(title string) (int, int, bool) {
	for position, heading := range d.headings {
		if heading.level == 2 && heading.title == title {
			return position, heading.number, true
		}
	}
	return 0, 0, false
}

// baseName answers the last segment of a repository-relative path.
func baseName(path string) string {
	if _, after, found := strings.CutLast(path, "/"); found {
		return after
	}
	return path
}

// parentDir answers the directory holding a repository-relative path.
func parentDir(path string) string {
	if before, _, found := strings.CutLast(path, "/"); found {
		return before
	}
	return ""
}

// gateFamily answers the family a gate or propagation file is named for.
func gateFamily(path string) (string, bool) {
	name := baseName(path)
	for _, suffix := range []string{qualityGateSuffix, qualityPropagationSfx} {
		if family, ok := strings.CutSuffix(name, suffix); ok && family != "" {
			return family, true
		}
	}
	return "", false
}

// isModuleName answers whether a file name is one numbered workflow module:
// three digits, a hyphen, a name, and the extension.
func isModuleName(name string) bool {
	if len(name) <= len("000-.md") || !strings.HasSuffix(name, ".md") {
		return false
	}
	if name[3] != '-' {
		return false
	}
	for i := range 3 {
		if name[i] < '0' || name[i] > '9' {
			return false
		}
	}
	return true
}

// qualityTableRow splits one Markdown table row into its trimmed cells.
func qualityTableRow(line string) ([]string, bool) {
	inner, ok := strings.CutPrefix(strings.TrimSpace(line), "|")
	if !ok {
		return nil, false
	}
	inner, _ = strings.CutSuffix(inner, "|")
	cells := strings.Split(inner, "|")
	for i, cell := range cells {
		cells[i] = strings.TrimSpace(cell)
	}
	return cells, true
}

// qualityIntegers lists every unsigned integer a table cell holds.
func qualityIntegers(text string) []int {
	fields := strings.FieldsFunc(text, func(character rune) bool {
		return character < '0' || character > '9'
	})
	out := make([]int, 0, len(fields))
	for _, field := range fields {
		value := 0
		for index := range len(field) {
			value = value*decimalBase + int(field[index]-'0')
		}
		out = append(out, value)
	}
	return out
}

// namesQualityToken answers whether a token appears in a line as a whole
// name, not inside a longer one.
func namesQualityToken(line, token string) bool {
	if token == "" {
		return false
	}
	runes, want := []rune(line), []rune(token)
	for pointer := 0; pointer+len(want) <= len(runes); pointer++ {
		end := pointer + len(want)
		if !slices.Equal(runes[pointer:end], want) {
			continue
		}
		if pointer > 0 && qualityJoins(runes[pointer-1]) || end < len(runes) && qualityJoins(runes[end]) {
			continue
		}
		return true
	}
	return false
}

// qualityJoins reports whether a rune continues a token: an ASCII letter or
// digit, a hyphen or an underscore.
func qualityJoins(character rune) bool {
	return 'a' <= character && character <= 'z' || 'A' <= character && character <= 'Z' ||
		'0' <= character && character <= '9' || character == '-' || character == '_'
}

// qualityCodeSpans lists every other backtick-delimited span: the text of
// the first, third, and further odd code spans on a line.
func qualityCodeSpans(line string) []string {
	parts := strings.Split(line, "`")
	var out []string
	for i := 1; i < len(parts); i += 2 {
		out = append(out, parts[i])
	}
	return out
}

// isVerdictShape answers whether a code span reads as a verdict: longer than
// one character, starting uppercase, holding only uppercase, digits, and
// underscores.
func isVerdictShape(span string) bool {
	if len(span) <= 1 || span[0] < 'A' || span[0] > 'Z' {
		return false
	}
	return strings.IndexFunc(span, func(character rune) bool {
		return (character < 'A' || character > 'Z') && (character < '0' || character > '9') && character != '_'
	}) < 0
}
