// Reading and judging of one diagram.

package application

import (
	"fmt"
	"slices"
	"sort"
	"strings"
	"unicode"
)

// mermaidRulesReason refuses an exclusion glob that does not compile and a
// canvas colour that is not a six-digit hex colour.
func mermaidRulesReason(rules *mermaidRules) string {
	for _, pattern := range rules.exclude {
		if _, err := Match(pattern, "probe.md"); err != nil {
			return "md-mermaid.exclude: " + err.Error()
		}
	}
	for _, canvas := range rules.canvasColors {
		if !isSixDigitHex(canvas) {
			return fmt.Sprintf("md-mermaid.canvas-colors: `%s` is not a six-digit hex color", canvas)
		}
	}
	return ""
}

// inspectMermaidDocument inspects each Mermaid block in one document.
func inspectMermaidDocument(report *Report, document selectedDocument, rules mermaidRules) {
	judgeEveryType := rules.allowedTypes != nil
	for _, block := range fencedBlocks(document.text) {
		if strings.TrimSpace(block.info) != validatorMermaid {
			continue
		}
		// The form comes before anything about the diagram's content. A
		// repository that authors in plain text has said no Mermaid may
		// appear, and reporting the colours of a diagram that may not be
		// there would be answering the wrong question politely.
		if rules.authoring == "plain-text" {
			report.Inspected++
			report.Findings = append(report.Findings, plainTextFinding(document.path, &block))
			continue
		}
		parsed := readDiagram(block, judgeEveryType)
		if parsed == nil {
			continue
		}
		report.Inspected++
		for _, finding := range inspectDiagram(parsed, rules) {
			finding.Path = document.path
			report.Findings = append(report.Findings, finding)
		}
	}
}

// plainTextFinding reports a Mermaid block in a repository that authors
// conceptual diagrams in plain text, at the block's first line.
func plainTextFinding(path string, block *fencedBlock) Finding {
	line := 1
	if len(block.lines) > 0 {
		line = block.lines[0].number
	}
	finding := NewFinding(mermaidAuthoringKind, path,
		"carries a Mermaid diagram, and this repository authors conceptual diagrams in plain text")
	finding.Line = &line
	return finding
}

// fencedBlocks lists every fenced region in a document. Nesting resolves the
// same way as in proseLines: a fence closes only on the same character at
// the same length or longer, so a block demonstrating fenced syntax does not
// truncate the block containing it.
func fencedBlocks(text string) []fencedBlock {
	var blocks []fencedBlock
	var openChar rune
	openLen := 0
	var info string
	start := 0
	open := false
	rows := strings.Split(text, "\n")
	for index, line := range rows {
		char, length := fenceOf(line)
		switch {
		case !open && length > 0:
			trimmed := strings.TrimLeftFunc(line, unicode.IsSpace)
			info = strings.TrimSpace(strings.TrimLeft(trimmed, string(char)))
			start = index + 1
			openChar, openLen, open = char, length, true
		case open && length > 0 && char == openChar && length >= openLen:
			blocks = append(blocks, fencedBlock{info: info, lines: fencedLines(rows, start, index)})
			openChar, openLen, open = 0, 0, false
		}
	}
	return blocks
}

// fencedLines returns the rows from start up to end as numbered block lines,
// or nil when the block is empty.
func fencedLines(rows []string, start, end int) []fencedLine {
	if start == end {
		return nil
	}
	lines := make([]fencedLine, 0, end-start)
	for index := start; index < end; index++ {
		lines = append(lines, fencedLine{number: index + 1, text: rows[index]})
	}
	return lines
}

// readDiagram reads a fenced block as a diagram, or declines it. Declining
// covers both a block with no diagram declaration and one whose declaration
// this build cannot parse. Neither is a finding: reporting on syntax the
// tool does not understand would be reporting on its own ignorance.
func readDiagram(block fencedBlock, judgeEveryType bool) *diagram {
	inFrontMatter := false
	var kind mermaidKind
	declaration, found := "", false
	for _, line := range block.lines {
		trimmed := strings.TrimSpace(line.text)
		// Front matter is configuration for the renderer, not diagram
		// source, and the declaration sits after it.
		if trimmed == frontMatterFence {
			inFrontMatter = !inFrontMatter
			continue
		}
		if found || inFrontMatter || trimmed == "" || strings.HasPrefix(trimmed, "%%") {
			continue
		}
		parsed, word, judged := declaredKind(trimmed, judgeEveryType)
		if !judged {
			return nil
		}
		kind, declaration, found = parsed, word, true
	}
	if !found {
		return nil
	}
	return &diagram{kind: kind, declaration: declaration, lines: slices.Clone(block.lines)}
}

// declaredKind reads the diagram type from its declaration line. An unknown
// type is judged only when every type is.
func declaredKind(trimmed string, judgeEveryType bool) (mermaidKind, string, bool) {
	word := trimmed
	if fields := strings.Fields(trimmed); len(fields) > 0 {
		word = fields[0]
	}
	parsed, ok := kindOf(word)
	if ok {
		return parsed, word, true
	}
	return kindOther, word, judgeEveryType
}

func inspectDiagram(diagram *diagram, rules mermaidRules) []Finding {
	// An undeclared type is refused alone: the other checks would be judging
	// a diagram the repository has said may not be there.
	if finding, refused := undeclaredType(diagram, rules); refused {
		return []Finding{finding}
	}
	findings := slices.Concat(
		diagramAccessibility(diagram, rules),
		diagramColors(diagram, rules),
		defaultClass(diagram, rules),
		themeOverrides(diagram, rules),
		diagramLegibility(diagram, rules),
	)
	sort.SliceStable(findings, func(i, inner int) bool {
		left, right := 0, 0
		if findings[i].Line != nil {
			left = *findings[i].Line
		}
		if findings[inner].Line != nil {
			right = *findings[inner].Line
		}
		return left < right
	})
	return findings
}

// undeclaredType enforces the type allowlist: a type outside a declared list
// is refused, never skipped.
func undeclaredType(diagram *diagram, rules mermaidRules) (Finding, bool) {
	if rules.allowedTypes == nil {
		return Finding{}, false
	}
	if slices.Contains(*rules.allowedTypes, diagram.declaration) {
		return Finding{}, false
	}
	line := diagramFirstLine(diagram)
	finding := NewFinding(mermaidAccessibilityKind, "",
		fmt.Sprintf("diagram type `%s` is not in the declared allowed types, so this repository does not render it",
			diagram.declaration))
	finding.Line = &line
	return finding, true
}

func diagramFirstLine(diagram *diagram) int {
	if len(diagram.lines) == 0 {
		return 1
	}
	return diagram.lines[0].number
}

// diagramAccessibility enforces the accessible title and description a
// rendered repository requires. Checked only where the repository declared
// the rule: a default here would be this tool choosing an authoring style on
// a repository's behalf.
func diagramAccessibility(diagram *diagram, rules mermaidRules) []Finding {
	if rules.authoring != "rendered" {
		return nil
	}
	line := diagramFirstLine(diagram)
	var findings []Finding
	for _, wanted := range [][2]string{{"accTitle", "title"}, {"accDescr", keyDescription}} {
		declared := false
		for _, text := range diagram.lines {
			trimmed := strings.TrimSpace(text.text)
			// Either form counts: `accDescr:` carries one line and
			// `accDescr {` opens a block. A rule that accepted only the
			// first would report a diagram whose description is longer than
			// a line as having none.
			if strings.HasPrefix(trimmed, wanted[0]+":") || strings.HasPrefix(trimmed, wanted[0]+" {") {
				declared = true
				break
			}
		}
		if !declared {
			finding := NewFinding(mermaidAccessibilityKind, "",
				fmt.Sprintf("declares no accessible %s; a rendered diagram is opaque to every reader who will never see it, including every automated check and every text search",
					wanted[1]))
			at := line
			finding.Line = &at
			findings = append(findings, finding)
		}
	}
	return findings
}

// -- Colour ---------------------------------------------------------------

// diagramColors refuses colour outside a classDef, where the declared palette
// cannot reach it. A classDef is the one place a diagram may set colour.
func diagramColors(diagram *diagram, rules mermaidRules) []Finding {
	var findings []Finding
	// Declaring the allowed types opts in to reading a colour by what it is
	// assigned to, so a label such as `PR #123` is prose and not a hex colour.
	strict := rules.allowedTypes != nil
	for _, line := range diagram.lines {
		trimmed := strings.TrimSpace(line.text)
		// A plain comment is prose about the palette, never the palette, so
		// a repeated or inaccurate one is not a finding. A `%%{...}%%`
		// directive is not a comment: it configures the renderer.
		if strings.HasPrefix(trimmed, "%%") && !strings.HasPrefix(trimmed, "%%{") {
			continue
		}
		if rest, ok := strings.CutPrefix(trimmed, "classDef "); ok {
			findings = append(findings, classDefinition(line.number, rest, rules)...)
		} else if containsColor(trimmed, strict) || (strict && colorsABox(trimmed)) {
			finding := NewFinding(mermaidAccessibilityKind, "",
				"color is declared outside a classDef, where the declared palette cannot reach it")
			at := line.number
			finding.Line = &at
			findings = append(findings, finding)
		}
	}
	return findings
}

// defaultClassRoles are what a `classDef default` must set for every node to
// be legible with no class of its own.
func defaultClassRoles() []string {
	return []string{roleFill, roleStroke, roleColor}
}

// appliesDefaultClass reports whether the renderer applies `classDef
// default` to a diagram of this kind. A state diagram ignores it, so
// demanding one there would demand dead text.
func appliesDefaultClass(kind mermaidKind) bool {
	return kind == kindFlow || kind == kindClass || kind == kindEntity || kind == kindRequirement
}

func defaultClass(diagram *diagram, rules mermaidRules) []Finding {
	if !rules.requireDefaultClass || !appliesDefaultClass(diagram.kind) {
		return nil
	}
	line := diagramFirstLine(diagram)
	declared, present := "", false
	for _, text := range diagram.lines {
		if rest, ok := strings.CutPrefix(strings.TrimSpace(text.text), "classDef default "); ok {
			declared, present = rest, true
			break
		}
	}
	if !present {
		return []Finding{mermaidFinding(mermaidAccessibilityKind,
			"declares no `classDef default`, so every unclassed node takes a colour the palette never chose", line)}
	}
	var findings []Finding
	for _, role := range defaultClassRoles() {
		if !setsRole(declared, role) {
			findings = append(findings, mermaidFinding(mermaidAccessibilityKind,
				fmt.Sprintf("`classDef default` sets no `%s`, so unclassed nodes fall back to an unchosen one", role), line))
		}
	}
	return findings
}

// setsRole reports whether a class's assignments set the role.
func setsRole(declared, role string) bool {
	for assignment := range strings.SplitSeq(declared, ",") {
		if name, _, ok := strings.Cut(assignment, ":"); ok && strings.TrimSpace(name) == role {
			return true
		}
	}
	return false
}

// themeOverrides refuses an initialization directive or a front-matter theme,
// each on its own line. Either one replaces the renderer's automatic light
// and dark switching with colours the palette never saw.
func themeOverrides(diagram *diagram, rules mermaidRules) []Finding {
	if !rules.forbidThemeOverrides {
		return nil
	}
	var findings []Finding
	inFrontMatter := false
	for _, line := range diagram.lines {
		trimmed := strings.TrimSpace(line.text)
		if trimmed == frontMatterFence {
			inFrontMatter = !inFrontMatter
			continue
		}
		if isThemeOverride(trimmed, inFrontMatter) {
			findings = append(findings, mermaidFinding(mermaidAccessibilityKind,
				"a theme override replaces the renderer's light and dark switching with colours the palette never measured", line.number))
		}
	}
	return findings
}

// isThemeOverride reports an init directive, or a theme key in the front
// matter.
func isThemeOverride(trimmed string, inFrontMatter bool) bool {
	if strings.HasPrefix(trimmed, "%%{") && (strings.Contains(trimmed, "init") || strings.Contains(trimmed, "initialize")) {
		return true
	}
	return inFrontMatter &&
		(strings.HasPrefix(trimmed, "theme:") ||
			strings.HasPrefix(trimmed, "themeVariables:") ||
			strings.HasPrefix(trimmed, "themeCSS:"))
}

func classDefinition(line int, rest string, rules mermaidRules) []Finding {
	roles := parseClassRoles(rest)
	judge := &classJudge{line: line, rules: rules, findings: nil}
	judge.hexRoles(roles)
	switch {
	case roles.fill != nil:
		judge.filled(roles)
	case roles.stroke != nil:
		// Stroke alone is a legitimate outline-only class.
		judge.declaredEdge(*roles.stroke)
	case roles.textColor != nil:
		judge.refuse("a class that sets only text color has neither a fill nor a stroke to make it legible")
	}
	return append(judge.findings, canvasFindings(line, roles.fill, roles.stroke, rules)...)
}
