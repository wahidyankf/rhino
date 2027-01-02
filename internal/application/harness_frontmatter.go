// Reading of canonical harness front matter.

package application

import (
	"fmt"
	"slices"
	"strings"
	"unicode"
)

// harnessCanonicalValue is one front-matter field: a scalar, or a list in
// the order the canonical source wrote it.
type harnessCanonicalValue struct {
	scalar string
	list   []string
	isList bool
}

func harnessParseMetadata(path, contents string, shape *harnessCanonicalAgent) (*harnessMetadata, string, bool) {
	fields, reason, failed := harnessParseFrontMatter(path, contents)
	if failed {
		return nil, reason, true
	}
	metadata := &harnessMetadata{
		grants:      map[string]bool{},
		denials:     map[string]bool{},
		constraints: map[string]bool{},
		lists:       map[string][]string{},
	}
	if reason, failed := metadata.parseIdentity(fields, shape, path); failed {
		return nil, reason, true
	}
	if reason, failed := metadata.parseCapabilities(fields, shape, path); failed {
		return nil, reason, true
	}
	for name, value := range fields {
		if value.isList {
			metadata.lists[name] = append([]string(nil), value.list...)
		}
	}
	return metadata, "", false
}

// parseIdentity reads the name, the description and the optional tier.
func (metadata *harnessMetadata) parseIdentity(fields map[string]harnessCanonicalValue, shape *harnessCanonicalAgent, path string) (string, bool) {
	var reason string
	var failed bool
	if metadata.name, reason, failed = harnessRequiredScalar(fields, shape.name, path); failed {
		return reason, true
	}
	if metadata.description, reason, failed = harnessRequiredScalar(fields, shape.description, path); failed {
		return reason, true
	}
	if shape.tier == nil {
		return "", false
	}
	if metadata.tier, reason, failed = harnessOptionalScalar(fields, *shape.tier, path); failed {
		return reason, true
	}
	return "", false
}

// parseCapabilities reads each declared capability list and the dispatches.
func (metadata *harnessMetadata) parseCapabilities(fields map[string]harnessCanonicalValue, shape *harnessCanonicalAgent, path string) (string, bool) {
	for _, axis := range []struct {
		field    string
		declared bool
		target   map[string]bool
	}{
		{shape.grants, shape.hasGrants, metadata.grants},
		{shape.denials, shape.hasDenials, metadata.denials},
		{shape.constraints, shape.hasConstraints, metadata.constraints},
	} {
		if !axis.declared {
			continue
		}
		values, reason, failed := harnessOrderedList(fields, axis.field, path)
		if failed {
			return reason, true
		}
		for _, value := range values {
			axis.target[value] = true
		}
	}
	if shape.dispatches == nil {
		return "", false
	}
	dispatches, reason, failed := harnessOrderedList(fields, *shape.dispatches, path)
	if failed {
		return reason, true
	}
	metadata.dispatches = dispatches
	return "", false
}

func harnessParseFrontMatter(path, contents string) (map[string]harnessCanonicalValue, string, bool) {
	header, reason := harnessFrontMatterHeader(path, harnessLines(contents))
	if reason != "" {
		return nil, reason, true
	}
	parser := &harnessFrontMatterParser{path: path, header: header, index: 0}
	fields := map[string]harnessCanonicalValue{}
	for parser.index < len(header) {
		if strings.TrimSpace(header[parser.index]) == "" {
			parser.index++
			continue
		}
		key, value, reason := parser.field(fields)
		if reason != "" {
			return nil, reason, true
		}
		fields[key] = value
	}
	return fields, "", false
}

// harnessFrontMatterHeader returns the lines between the opening fence on the
// first line and the closing fence.
func harnessFrontMatterHeader(path string, lines []string) ([]string, string) {
	if len(lines) == 0 || lines[0] != frontMatterFence {
		return nil, fmt.Sprintf("canonical source `%s` has no leading front matter", path)
	}
	for i := 1; i < len(lines); i++ {
		if strings.TrimRightFunc(lines[i], unicode.IsSpace) == frontMatterFence {
			return lines[1:i], ""
		}
	}
	return nil, fmt.Sprintf("canonical source `%s` has unterminated front matter", path)
}

// harnessFrontMatterParser walks the front matter header line by line.
type harnessFrontMatterParser struct {
	path   string
	header []string
	index  int
}

// field reads the key line at the cursor and the indented lines that carry
// its value: a folded or literal block, a list, or an inline scalar.
func (p *harnessFrontMatterParser) field(fields map[string]harnessCanonicalValue) (string, harnessCanonicalValue, string) {
	var none harnessCanonicalValue
	line := p.header[p.index]
	key, raw, found := strings.Cut(line, ":")
	if harnessStartsWhitespace(line) || !found {
		return "", none, fmt.Sprintf("canonical source `%s` has malformed front matter", p.path)
	}
	key = strings.TrimSpace(key)
	if _, present := fields[key]; key == "" || present {
		return "", none, fmt.Sprintf("canonical source `%s` repeats or omits a front matter key", p.path)
	}
	p.index++
	switch raw = strings.TrimSpace(raw); raw {
	case ">", ">-", "|", "|-":
		return key, harnessCanonicalValue{scalar: strings.TrimSpace(strings.Join(p.continuation(), " "))}, ""
	case "":
		members, reason := p.list()
		return key, harnessCanonicalValue{list: members, isList: true}, reason
	default:
		return key, harnessCanonicalValue{scalar: harnessUnquote(raw)}, ""
	}
}

// continuation consumes the indented lines at the cursor, trimmed.
func (p *harnessFrontMatterParser) continuation() []string {
	var parts []string
	for p.index < len(p.header) && harnessStartsWhitespace(p.header[p.index]) {
		parts = append(parts, strings.TrimSpace(p.header[p.index]))
		p.index++
	}
	return parts
}

// list consumes a block list of distinct members.
func (p *harnessFrontMatterParser) list() ([]string, string) {
	var members []string
	for _, member := range p.continuation() {
		bare, found := strings.CutPrefix(member, "- ")
		if !found {
			return nil, fmt.Sprintf("canonical source `%s` has a non-list metadata value", p.path)
		}
		unquoted := harnessUnquote(bare)
		if containsHarnessString(members, unquoted) {
			return nil, fmt.Sprintf("canonical source `%s` has an invalid metadata list", p.path)
		}
		members = append(members, unquoted)
	}
	return members, ""
}

// harnessLine splits text the way the oracle's str::lines does: a trailing
// newline ends the last line without adding another, and a trailing
// carriage return never survives on one.
func harnessLines(text string) []string {
	raw := strings.Split(text, "\n")
	if len(raw) != 0 && raw[len(raw)-1] == "" {
		raw = raw[:len(raw)-1]
	}
	for i, line := range raw {
		raw[i] = strings.TrimSuffix(line, "\r")
	}
	return raw
}

// harnessStartsWhitespace reports leading whitespace the way the oracle's
// char::is_whitespace does: Unicode White Space, which Go spells the same.
func harnessStartsWhitespace(line string) bool {
	for _, first := range line {
		return unicode.IsSpace(first)
	}
	return false
}

func harnessUnquote(value string) string {
	if len(value) >= len(`""`) {
		if strings.HasPrefix(value, `"`) && strings.HasSuffix(value, `"`) {
			return value[1 : len(value)-1]
		}
		if strings.HasPrefix(value, `'`) && strings.HasSuffix(value, `'`) {
			return value[1 : len(value)-1]
		}
	}
	return value
}

func containsHarnessString(values []string, wanted string) bool {
	return slices.Contains(values, wanted)
}

func harnessRequiredScalar(fields map[string]harnessCanonicalValue, field, path string) (string, string, bool) {
	value, reason, failed := harnessOptionalScalar(fields, field, path)
	if failed {
		return "", reason, true
	}
	if value == nil {
		return "", fmt.Sprintf("canonical source `%s` has no `%s` metadata field", path, field), true
	}
	return *value, "", false
}

func harnessOptionalScalar(fields map[string]harnessCanonicalValue, field, path string) (*string, string, bool) {
	value, present := fields[field]
	if !present {
		return nil, "", false
	}
	if value.isList || strings.TrimSpace(value.scalar) == "" {
		return nil, fmt.Sprintf("canonical source `%s` has a non-scalar `%s` metadata field", path, field), true
	}
	kept := value.scalar
	return &kept, "", false
}

// harnessOrderedList reads a declared list in the order the canonical
// source wrote it.
func harnessOrderedList(fields map[string]harnessCanonicalValue, field, path string) ([]string, string, bool) {
	value, present := fields[field]
	if !present {
		return nil, "", false
	}
	if !value.isList {
		return nil, fmt.Sprintf("canonical source `%s` has a non-list `%s` metadata field", path, field), true
	}
	return append([]string(nil), value.list...), "", false
}
