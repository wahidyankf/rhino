// The mermaid label legibility rules.

package application

import (
	"fmt"
	"strconv"
	"strings"
	"unicode"
)

// -- Legibility -------------------------------------------------------------

// labelSegment is where a label was found, which is also what a consumer
// filters on.
type labelSegment int

const (
	segNode labelSegment = iota
	segEdge
)

func (segment labelSegment) name() string {
	if segment == segNode {
		return "node"
	}
	return "edge"
}

func (segment labelSegment) limit(rules mermaidRules) int {
	if segment == segNode {
		return rules.nodeLimit
	}
	return rules.edgeLimit
}

// labeledText is one visible label with what kind of thing it labels.
type labeledText struct {
	segment labelSegment
	label   string
}

func diagramLegibility(diagram *diagram, rules mermaidRules) []Finding {
	var findings []Finding
	inAccessibilityBlock := false
	for _, line := range diagram.lines {
		trimmed := strings.TrimSpace(line.text)
		// The accessible description is prose for a screen reader, not a
		// label a sighted reader sees, so its length and punctuation are
		// not drawn.
		if inAccessibilityBlock {
			inAccessibilityBlock = !strings.Contains(trimmed, "}")
			continue
		}
		if opensAccessibilityBlock(trimmed) {
			inAccessibilityBlock = true
			continue
		}
		if !isNotLabelSource(diagram.kind, trimmed) {
			findings = append(findings, lineLegibility(diagram.kind, line.number, trimmed, rules)...)
		}
	}
	return findings
}

// mermaidFinding is one finding of a kind at a diagram line.
func mermaidFinding(kind, message string, line int) Finding {
	finding := NewFinding(kind, "", message)
	finding.Line = &line
	return finding
}

// lineLegibility judges one label line: a state transition ending in a
// semicolon, and each label longer than its segment's limit.
func lineLegibility(kind mermaidKind, number int, trimmed string, rules mermaidRules) []Finding {
	var findings []Finding
	// A transition ending in a semicolon renders as part of the label in
	// some viewers, which is a legibility fault rather than a syntax one.
	if kind == kindState && strings.Contains(trimmed, "-->") && strings.HasSuffix(trimmed, ";") {
		findings = append(findings, mermaidFinding(mermaidLegibilityKind,
			"a state transition ends in a semicolon, which some renderers draw as part of the label", number))
	}
	for _, labeled := range lineLabels(kind, trimmed) {
		limit := labeled.segment.limit(rules)
		for _, visible := range labelSegments(labeled.label) {
			measured := graphemeCount(visible)
			if measured <= limit {
				continue
			}
			finding := mermaidFinding(mermaidLegibilityKind,
				fmt.Sprintf("a %s label is longer than the declared limit", labeled.segment.name()), number)
			finding.Details = append(finding.Details,
				TextDetail("segment", labeled.segment.name()),
				CountDetail("measured", measured),
				CountDetail("limit", limit))
			findings = append(findings, finding)
		}
	}
	return findings
}

// opensAccessibilityBlock reports whether a line opens a multi-line
// `accTitle { ... }` or `accDescr { ... }` block, whose lines up to the
// closing brace are prose and not labels.
func opensAccessibilityBlock(line string) bool {
	for _, name := range []string{"accTitle", "accDescr"} {
		rest, ok := strings.CutPrefix(line, name)
		if !ok {
			continue
		}
		if strings.TrimSpace(rest) == "{" {
			return true
		}
		trimmed := strings.TrimLeftFunc(rest, unicode.IsSpace)
		if strings.HasPrefix(trimmed, "{") && !strings.Contains(trimmed, "}") {
			return true
		}
	}
	return false
}

// isNotLabelSource reports lines that declare styling, behaviour, or
// structure rather than visible text. `class` is the interesting case: in a
// class diagram it names a node a reader sees, and in a flowchart it applies
// a classDef to one.
func isNotLabelSource(kind mermaidKind, line string) bool {
	if line == "" || strings.HasPrefix(line, "%%") || line == frontMatterFence {
		return true
	}
	first := line
	if fields := strings.Fields(line); len(fields) > 0 {
		first = fields[0]
	}
	switch first {
	case "accTitle:", "accDescr:", "classDef", "style", "linkStyle", "click", "direction", "call", "href":
		return true
	case "class":
		return kind != kindClass
	}
	return false
}

// lineLabels lists every visible label a line declares, with what kind of
// thing it labels.
func lineLabels(kind mermaidKind, line string) []labeledText {
	switch kind {
	case kindFlow, kindBlock:
		return flowLabels(line)
	case kindClass:
		return nodeLabel(enclosedAfter(line, "class"))
	case kindState:
		return nodeLabel(quoted(line))
	case kindEntity:
		return entityLabels(line)
	case kindRequirement:
		return nodeLabel(enclosedAfter(line, "requirement"))
	case kindOther:
		fallthrough
	default:
		// No grammar is known, so no label can be told from other text.
		return nil
	}
}

// nodeLabel returns the one node label found, or none.
func nodeLabel(label string, found bool) []labeledText {
	if !found {
		return nil
	}
	return []labeledText{{segment: segNode, label: label}}
}

func flowLabels(line string) []labeledText {
	var found []labeledText
	// Edge labels first, and their text is removed from what the node scan
	// sees, so a pipe-delimited label is never also read as a node.
	var remainder strings.Builder
	rest := line
	for {
		start := strings.Index(rest, "|")
		if start < 0 {
			break
		}
		after := rest[start+1:]
		before, after0, ok := strings.Cut(after, "|")
		if !ok {
			break
		}
		found = append(found, labeledText{segment: segEdge, label: before})
		remainder.WriteString(rest[:start])
		rest = after0
	}
	remainder.WriteString(rest)
	// A text edge writes its label between the dashes: `A -- label --> B`.
	body := remainder.String()
	if head, tail, ok := strings.Cut(body, "-- "); ok && !strings.Contains(head, "-->") {
		if label, _, ok := strings.Cut(tail, "-->"); ok {
			found = append(found, labeledText{segment: segEdge, label: strings.TrimSpace(label)})
		}
	}
	for _, delimiters := range [][2]rune{{'[', ']'}, {'(', ')'}, {'{', '}'}} {
		for _, label := range between(body, delimiters[0], delimiters[1]) {
			found = append(found, labeledText{segment: segNode, label: label})
		}
	}
	return found
}

func entityLabels(line string) []labeledText {
	// `ALPHA ||--|| BETA : places` -- the entity names are what a reader sees.
	head := line
	if before, _, ok := strings.Cut(line, ":"); ok {
		head = before
	}
	var found []labeledText
	for token := range strings.FieldsSeq(head) {
		plain := true
		for _, character := range token {
			if !unicode.IsLetter(character) && !unicode.IsDigit(character) && character != '_' && character != '-' {
				plain = false
				break
			}
		}
		if plain {
			found = append(found, labeledText{segment: segNode, label: token})
		}
	}
	return found
}

// enclosedAfter returns the identifier following a keyword, stripped of any
// trailing brace.
func enclosedAfter(line, keyword string) (string, bool) {
	rest, ok := strings.CutPrefix(line, keyword)
	if !ok {
		return "", false
	}
	fields := strings.Fields(strings.TrimLeftFunc(rest, unicode.IsSpace))
	if len(fields) == 0 {
		return "", false
	}
	return strings.Trim(strings.TrimRight(fields[0], "{"), "\""), true
}

func quoted(line string) (string, bool) {
	_, after, ok := strings.Cut(line, "\"")
	if !ok {
		return "", false
	}
	rest := after
	before0, _, ok0 := strings.Cut(rest, "\"")
	if !ok0 {
		return "", false
	}
	return before0, true
}

// between returns every run of text between a delimiter pair, innermost first.
func between(line string, open, closing rune) []string {
	var found []string
	depth := 0
	start := 0
	for index, character := range line {
		if character == open {
			if depth == 0 {
				start = index + len(string(character))
			}
			depth++
		} else if character == closing && depth > 0 {
			depth--
			if depth == 0 {
				found = append(found, strings.Trim(line[start:index], "\""))
			}
		}
	}
	return found
}

// labelSegments splits a label's visible segments, decoded and stripped of
// markup. A break splits a label into lines a reader sees separately, so the
// limit is per segment: two thirty-two grapheme segments are two legible
// lines, not one illegible one.
func labelSegments(label string) []string {
	normalised := label
	for _, separator := range []string{"<br/>", "<br />", "<br>", "\\n"} {
		normalised = strings.ReplaceAll(normalised, separator, "\x01")
	}
	parts := strings.Split(normalised, "\x01")
	visible := make([]string, 0, len(parts))
	for _, part := range parts {
		visible = append(visible, decodeEntities(stripMarkup(part)))
	}
	return visible
}

// stripMarkup removes HTML tags, which are markup a reader never counts.
func stripMarkup(text string) string {
	var out strings.Builder
	depth := 0
	for _, character := range text {
		switch character {
		case '<':
			depth++
		case '>':
			if depth > 0 {
				depth--
			} else {
				out.WriteRune(character)
			}
		default:
			if depth == 0 {
				out.WriteRune(character)
			}
		}
	}
	return out.String()
}

// decodeEntities decodes the HTML entities Mermaid passes through, so a label
// is measured as it is seen rather than as it is written.
func decodeEntities(text string) string {
	var out strings.Builder
	rest := text
	for {
		start := strings.IndexByte(rest, '&')
		if start < 0 {
			out.WriteString(rest)
			return out.String()
		}
		out.WriteString(rest[:start])
		after := rest[start:]
		decoded, found := rune(0), false
		end := strings.IndexByte(after, ';')
		if end >= 0 {
			decoded, found = decodeEntity(after[1:end])
		}
		if found {
			out.WriteRune(decoded)
			rest = after[end+1:]
		} else {
			out.WriteByte('&')
			rest = after[1:]
		}
	}
}

// decodeEntity decodes one named or numeric character reference.
func decodeEntity(entity string) (rune, bool) {
	switch entity {
	case "amp":
		return '&', true
	case "lt":
		return '<', true
	case "gt":
		return '>', true
	case "quot":
		return '"', true
	case "apos":
		return '\'', true
	case "nbsp":
		return ' ', true
	default:
		return numericEntity(entity)
	}
}

func numericEntity(entity string) (rune, bool) {
	digits, ok := strings.CutPrefix(entity, "#")
	if !ok || digits == "" || strings.ContainsAny(digits, "+-") {
		return 0, false
	}
	code, ok := parseEntityCode(digits)
	if !ok || code >= 0xD800 && code <= 0xDFFF || code > 0x10FFFF {
		return 0, false
	}
	return rune(code), true
}

// parseEntityCode reads a hexadecimal code after x or X, else a decimal one.
func parseEntityCode(digits string) (uint64, bool) {
	var code uint64
	var err error
	if rest, ok := strings.CutPrefix(digits, "x"); ok {
		code, err = strconv.ParseUint(rest, 16, 32)
	} else if rest, ok := strings.CutPrefix(digits, "X"); ok {
		code, err = strconv.ParseUint(rest, 16, 32)
	} else {
		code, err = strconv.ParseUint(digits, 10, 32)
	}
	return code, err == nil
}
