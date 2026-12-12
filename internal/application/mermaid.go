// Mermaid validation: accessibility and legibility of diagrams.
//
// Two questions about one artefact, answered by one command: a diagram nobody
// can read because the contrast is wrong and a diagram nobody can read
// because the label overflows are the same problem to a reader.
//
// Which diagram syntaxes RHINO can parse is a property of the tool; which
// colours and label lengths are acceptable is a property of the repository,
// and every one of them arrives from configuration.

package application

import (
	"fmt"
	"math"
	"slices"
	"sort"
	"strconv"
	"strings"
	"unicode"

	"github.com/rivo/uniseg"

	"github.com/wahidyankf/rhino/internal/application/config"
	"github.com/wahidyankf/rhino/internal/domain"
)

// Finding kinds the mermaid validator reports.
const (
	mermaidAccessibilityKind = "mermaid-accessibility"
	mermaidLegibilityKind    = "mermaid-legibility"
	mermaidAuthoringKind     = "diagram-authoring-rule"
)

// mermaidKind is a diagram syntax this build can read well enough to judge.
// A syntax absent from this list is skipped whole, not partially inspected.
type mermaidKind int

const (
	kindFlow mermaidKind = iota
	kindClass
	kindState
	kindEntity
	kindRequirement
	kindBlock
	// kindOther is a syntax this build cannot parse that the repository
	// declared allowed. Only the checks that need no grammar apply to it.
	kindOther
)

func kindOf(declaration string) (mermaidKind, bool) {
	switch declaration {
	case "flowchart", "graph":
		return kindFlow, true
	case "classDiagram", "classDiagram-v2":
		return kindClass, true
	case "stateDiagram", "stateDiagram-v2":
		return kindState, true
	case "erDiagram":
		return kindEntity, true
	case "requirementDiagram":
		return kindRequirement, true
	case "block", "block-beta":
		return kindBlock, true
	default:
		return kindFlow, false
	}
}

// mermaidRules is the repository's declared mermaid policy.
type mermaidRules struct {
	authoring  string
	nodeLimit  int
	edgeLimit  int
	fillColors []string
	edgeColors []string
	textColors []string
	exclude    []string
	// hasExclude records whether the repository declared its own list. A
	// declared list replaces the shared scan exclusions for this command
	// only, the way the oracle's read_excluding replaces its shared read;
	// an absent one leaves the shared exclusions in force.
	hasExclude          bool
	requireDefaultClass bool
	// allowedTypes is nil when the repository declared no allowlist. A
	// declared empty list still opts in to judging every type.
	allowedTypes         *[]string
	forbidThemeOverrides bool
	canvasColors         []string
}

// diagram is one fenced diagram, with each line carrying the Markdown line
// it came from.
type diagram struct {
	kind        mermaidKind
	declaration string
	lines       []fencedLine
}

// fencedLine is one content line of a fenced block with its one-based
// position in the file a reader will open.
type fencedLine struct {
	number int
	text   string
}

// fencedBlock is one fenced region with its info string.
type fencedBlock struct {
	info  string
	lines []fencedLine
}

func mermaidValidate(document *config.Document, tree Tree, files []string, stdin *string, format Format) Outcome {
	mapping, ok := document.PolicyGroup("markdown", validatorMermaid)
	if !ok {
		return undeclaredPolicy(validatorMermaid, "diagram", "policies.markdown.mermaid", format)
	}
	rules, refusal := decodeMermaid(mapping)
	if refusal != nil {
		return mermaidRefused(format, domain.ConfigUnusable, refusal.Error())
	}
	if reason := mermaidRulesReason(&rules); reason != "" {
		return mermaidRefused(format, domain.FileUnreadable, reason)
	}
	// Without its own list this command reads the shared corpus; with one
	// it reads only what that list leaves, replacing the shared scan
	// exclusions for this command and no other.
	var shared []string
	if !rules.hasExclude {
		var err error
		if shared, err = document.ScanExcludeDirectories(); err != nil {
			return mermaidRefused(format, domain.ConfigUnusable, err.Error())
		}
	}
	selected, refused := mermaidSelect(tree, files, stdin, rules.exclude, shared, !rules.hasExclude)
	if refused != nil {
		return mermaidRefused(format, refused.code, refused.reason)
	}
	report := NewReport(validatorMermaid, "diagram")
	for _, document := range selected {
		inspectMermaidDocument(report, document, rules)
	}
	return report.Render(format)
}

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

// mermaidRefusal is why a mermaid selection yielded no document.
type mermaidRefusal struct {
	code   domain.ErrorCode
	reason string
}

// selectedDocument is one document the scope chose, read.
type selectedDocument struct {
	path string
	text string
}

// mermaidSelect resolves the narrowed selection or the declared surface.
// A selection naming an excluded path is skipped, not refused: a pre-commit
// run hands over every staged path, and a move into an archive stages files
// the repository has declared out of scope. A narrowed selection consults
// only the validator list; the walk consults the list in force for it.
func mermaidSelect(tree Tree, files []string, stdin *string, excluded, shared []string, useShared bool) ([]selectedDocument, *mermaidRefusal) {
	if len(files) > 0 {
		return mermaidSelectNamed(tree, files, stdin, excluded)
	}
	var selected []selectedDocument
	for _, path := range tree.Files() {
		if !isMarkdown(path) {
			continue
		}
		if useShared && scanExcluded(path, shared) || !useShared && matchesAny(excluded, path) {
			continue
		}
		text, missing, unreadable := readSelected(tree, path, path)
		if unreadable != "" {
			return nil, &mermaidRefusal{domain.FileUnreadable, unreadable}
		}
		if !missing {
			selected = append(selected, selectedDocument{path: path, text: text})
		}
	}
	return selected, nil
}

// mermaidSelectNamed reads the named files, - naming standard input. A named
// file that cannot be read refuses the run.
func mermaidSelectNamed(tree Tree, files []string, stdin *string, excluded []string) ([]selectedDocument, *mermaidRefusal) {
	var selected []selectedDocument
	for _, path := range files {
		if matchesAny(excluded, path) {
			continue
		}
		if path == "-" {
			if stdin == nil {
				return nil, &mermaidRefusal{domain.FileUnreadable, "-: cannot be read"}
			}
			selected = append(selected, selectedDocument{path: "-", text: *stdin})
			continue
		}
		text, refused := mermaidReadNamed(tree, path)
		if refused != nil {
			return nil, refused
		}
		selected = append(selected, selectedDocument{path: path, text: text})
	}
	return selected, nil
}

// mermaidReadNamed reads one named file, which may not pass through a link.
func mermaidReadNamed(tree Tree, path string) (string, *mermaidRefusal) {
	if tree.PassesThroughLink(path) {
		return "", &mermaidRefusal{
			domain.PathEscapesRoot,
			path + ": passes through a symbolic link, which RHINO never follows",
		}
	}
	text, readErr := tree.Read(path)
	switch {
	case readErr == nil:
		return text, nil
	case readErr.Kind == ReadMissing:
		return "", &mermaidRefusal{domain.FileMissing, path + ": does not exist"}
	default:
		return "", &mermaidRefusal{domain.FileUnreadable, path + ": cannot be read"}
	}
}

// decodeMermaid projects the declared mermaid policy. The required lists
// stay required: a surface that requires nothing and one whose requirements
// were forgotten have to look different in the file.
func decodeMermaid(mapping map[string]any) (mermaidRules, error) {
	var rules mermaidRules
	for key := range mapping {
		switch key {
		case "authoring-rule", "node-label-graphemes", "edge-label-graphemes",
			"fill-colors", "edge-colors", "text-colors", "exclude",
			"require-default-class", "allowed-types", "forbid-theme-overrides",
			"canvas-colors":
		default:
			return rules, fmt.Errorf("%w `%s`", errPoliciesMarkdownMermaidNamesUnknown, key)
		}
	}
	var err error
	if rules.authoring, err = decodeMermaidAuthoring(mapping); err != nil {
		return rules, err
	}
	if err = rules.decodeLimits(mapping); err != nil {
		return rules, err
	}
	if err = rules.decodeSelection(mapping); err != nil {
		return rules, err
	}
	return rules, nil
}

// decodeMermaidAuthoring decodes the optional authoring rule: rendered or
// plain-text.
func decodeMermaidAuthoring(mapping map[string]any) (string, error) {
	raw, present := mapping["authoring-rule"]
	if !present {
		return "", nil
	}
	rule, ok := raw.(string)
	if !ok {
		return "", errMermaidNoAuthoringRule
	}
	if rule != "rendered" && rule != "plain-text" {
		return "", fmt.Errorf("%w `%s`: expected `rendered` or `plain-text`", errMdMermaidAuthoringRuleUnrecognized, rule)
	}
	return rule, nil
}

// decodeLimits decodes the label limits and the colour palettes.
func (rules *mermaidRules) decodeLimits(mapping map[string]any) error {
	var err error
	if rules.nodeLimit, err = mermaidCount(mapping, "node-label-graphemes"); err != nil {
		return err
	}
	if rules.edgeLimit, err = mermaidCount(mapping, "edge-label-graphemes"); err != nil {
		return err
	}
	if rules.fillColors, err = mermaidColors(mapping, "fill-colors"); err != nil {
		return err
	}
	if rules.edgeColors, err = mermaidColors(mapping, "edge-colors"); err != nil {
		return err
	}
	rules.textColors, err = mermaidColors(mapping, "text-colors")
	return err
}

// decodeSelection decodes the exclusions, the default-class and theme
// switches, the allowed types and the canvas colours.
func (rules *mermaidRules) decodeSelection(mapping map[string]any) error {
	var err error
	if raw, present := mapping["exclude"]; present {
		rules.hasExclude = true
		if rules.exclude, err = mermaidTexts(raw, errMdMermaidExcludeNamesNo); err != nil {
			return err
		}
	}
	if rules.requireDefaultClass, err = mermaidFlag(mapping, "require-default-class", errMermaidNoRequireDefaultClass); err != nil {
		return err
	}
	if raw, present := mapping["allowed-types"]; present {
		var declared []string
		if declared, err = mermaidTexts(raw, errMdMermaidAllowedTypesNames); err != nil {
			return err
		}
		declared = append([]string{}, declared...)
		rules.allowedTypes = &declared
	}
	if rules.forbidThemeOverrides, err = mermaidFlag(mapping, "forbid-theme-overrides", errMermaidNoForbidThemeOverrides); err != nil {
		return err
	}
	if raw, present := mapping["canvas-colors"]; present {
		rules.canvasColors, err = mermaidTexts(raw, errMdMermaidCanvasColorsNames)
	}
	return err
}

// mermaidTexts decodes a list whose every item is text; anything else is
// the invalid error.
func mermaidTexts(raw any, invalid error) ([]string, error) {
	items, ok := raw.([]any)
	if !ok {
		return nil, invalid
	}
	var texts []string
	for _, item := range items {
		text, ok := item.(string)
		if !ok {
			return nil, invalid
		}
		texts = append(texts, text)
	}
	return texts, nil
}

// mermaidFlag decodes an optional switch; a value that is not a boolean is
// the invalid error.
func mermaidFlag(mapping map[string]any, key string, invalid error) (bool, error) {
	raw, present := mapping[key]
	if !present {
		return false, nil
	}
	flag, ok := raw.(bool)
	if !ok {
		return false, invalid
	}
	return flag, nil
}

func mermaidCount(mapping map[string]any, key string) (int, error) {
	raw, ok := mapping[key].(int)
	if !ok || raw < 0 {
		return 0, fmt.Errorf("%w %s", errMermaidNamesNo, key)
	}
	return raw, nil
}

func mermaidColors(mapping map[string]any, key string) ([]string, error) {
	raw, ok := mapping[key].([]any)
	if !ok {
		return nil, fmt.Errorf("md-mermaid.%s %w", key, errNamesNoColor)
	}
	colors := make([]string, 0, len(raw))
	for _, item := range raw {
		color, ok := item.(string)
		if !ok {
			return nil, fmt.Errorf("md-mermaid.%s %w", key, errNamesNoColor)
		}
		colors = append(colors, color)
	}
	return colors, nil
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

// classRoles holds the colour roles one class definition sets.
type classRoles struct {
	fill      *string
	stroke    *string
	textColor *string
}

// parseClassRoles reads `classDef name k:v,k:v`: the name is the first
// token, the rest are the roles.
func parseClassRoles(rest string) classRoles {
	roles := classRoles{fill: nil, stroke: nil, textColor: nil}
	_, assignments, _ := cutOnSpace(rest)
	for assignment := range strings.SplitSeq(assignments, ",") {
		role, value, ok := strings.Cut(assignment, ":")
		if !ok {
			continue
		}
		trimmed := strings.TrimSpace(value)
		switch strings.TrimSpace(role) {
		case roleFill:
			roles.fill = &trimmed
		case roleStroke:
			roles.stroke = &trimmed
		case roleColor:
			roles.textColor = &trimmed
		}
	}
	return roles
}

// classJudge gathers the accessibility findings for one class definition.
type classJudge struct {
	line     int
	rules    mermaidRules
	findings []Finding
}

// refuse records one accessibility finding at the definition's line.
func (judge *classJudge) refuse(message string) *Finding {
	finding := NewFinding(mermaidAccessibilityKind, "", message)
	at := judge.line
	finding.Line = &at
	judge.findings = append(judge.findings, finding)
	return &judge.findings[len(judge.findings)-1]
}

// hexRoles refuses a role whose value is not a six-digit hex colour, which
// cannot be compared with the declared palette.
func (judge *classJudge) hexRoles(roles classRoles) {
	for _, role := range []struct {
		name  string
		value *string
	}{{roleFill, roles.fill}, {roleStroke, roles.stroke}, {roleColor, roles.textColor}} {
		if role.value != nil && !isSixDigitHex(*role.value) {
			judge.refuse(fmt.Sprintf("`%s:%s` is not a six-digit hex color, so it cannot be compared with the declared palette",
				role.name, *role.value))
		}
	}
}

// declaredEdge refuses a hex stroke the palette does not declare.
func (judge *classJudge) declaredEdge(stroke string) {
	if isSixDigitHex(stroke) && !declares(judge.rules.edgeColors, stroke) {
		judge.refuse(fmt.Sprintf("stroke `%s` is not a declared edge color", stroke))
	}
}

// filled judges a filled class: a declared fill, a visible stroke, and a
// declared text colour with enough contrast.
func (judge *classJudge) filled(roles classRoles) {
	fill := *roles.fill
	if isSixDigitHex(fill) && !declares(judge.rules.fillColors, fill) {
		judge.refuse(fmt.Sprintf("fill `%s` is not a declared fill color", fill))
	}
	if roles.stroke == nil {
		judge.refuse("a filled class has no stroke, so its boundary disappears against the background")
	} else {
		judge.declaredEdge(*roles.stroke)
		if strings.EqualFold(*roles.stroke, fill) {
			judge.refuse(fmt.Sprintf("fill and stroke are both `%s`, so the shape has no visible boundary", fill))
		}
	}
	if roles.textColor == nil {
		judge.refuse("a filled class declares no text color, so its label inherits an unknown one")
		return
	}
	text := *roles.textColor
	if isSixDigitHex(text) && !declares(judge.rules.textColors, text) {
		judge.refuse(fmt.Sprintf("text color `%s` is not a declared text color", text))
	}
	judge.contrast(fill, text)
}

// contrast refuses text below the normal-text contrast threshold on its
// fill. It measures only a pairing the repository actually permits.
// Contrast against a colour it already rejected is a second finding about a
// value that has to change anyway, and it buries the one a reader can act on.
func (judge *classJudge) contrast(fill, text string) {
	if !declares(judge.rules.fillColors, fill) || !declares(judge.rules.textColors, text) {
		return
	}
	background, ok := luminance(fill)
	if !ok {
		return
	}
	foreground, ok := luminance(text)
	if !ok {
		return
	}
	ratio := contrast(background, foreground)
	if ratio >= normalTextContrast {
		return
	}
	finding := judge.refuse(fmt.Sprintf("text `%s` on fill `%s` is below the normal-text contrast threshold", text, fill))
	finding.Details = append(finding.Details,
		TextDetail("ratio", fmt.Sprintf("%.2f", ratio)),
		TextDetail("threshold", fmt.Sprintf("%.1f", normalTextContrast)))
}

// cutOnSpace splits at the first whitespace character, the way a class name
// separates from its roles.
func cutOnSpace(text string) (string, string, bool) {
	for index, character := range text {
		if unicode.IsSpace(character) {
			return text[:index], text[index+len(string(character)):], true
		}
	}
	return text, "", false
}

// nonTextContrast is the WCAG 2 threshold for a graphical object against
// what is adjacent to it.
const nonTextContrast = 3.0

// canvasFindings demands that a filled class stay visible on every declared
// canvas: the fill or the outline reaches the non-text threshold, so a pale
// fill with a black outline passes on white and a dark fill with a pale
// outline passes on black.
func canvasFindings(line int, fill, stroke *string, rules mermaidRules) []Finding {
	if fill == nil || !isSixDigitHex(*fill) {
		return nil
	}
	var shapes []float64
	for _, color := range []*string{fill, stroke} {
		if color == nil {
			continue
		}
		if level, ok := luminance(*color); ok {
			shapes = append(shapes, level)
		}
	}
	var findings []Finding
	for _, canvas := range rules.canvasColors {
		background, ok := luminance(canvas)
		if !ok {
			continue
		}
		best := bestContrast(shapes, background)
		if best >= nonTextContrast {
			continue
		}
		finding := mermaidFinding(mermaidAccessibilityKind,
			fmt.Sprintf("neither fill `%s` nor its outline reaches the non-text contrast threshold against the canvas `%s`",
				*fill, canvas), line)
		finding.Details = append(finding.Details,
			TextDetail("ratio", fmt.Sprintf("%.2f", best)),
			TextDetail("threshold", fmt.Sprintf("%.1f", nonTextContrast)),
			TextDetail("canvas", canvas))
		findings = append(findings, finding)
	}
	return findings
}

// bestContrast is the highest contrast any shape colour reaches against the
// background, or zero for no shape.
func bestContrast(shapes []float64, background float64) float64 {
	best := 0.0
	for _, shape := range shapes {
		best = max(best, contrast(shape, background))
	}
	return best
}

// normalTextContrast is the WCAG 2 threshold for normal-size text. Not
// configurable: it is a property of human vision, not of a repository.
const normalTextContrast = 4.5

func declares(declared []string, value string) bool {
	for _, candidate := range declared {
		if strings.EqualFold(candidate, value) {
			return true
		}
	}
	return false
}

func isSixDigitHex(value string) bool {
	digits, ok := strings.CutPrefix(value, "#")
	if !ok {
		return false
	}
	if len(digits) != hexColorDigits {
		return false
	}
	for i := range len(digits) {
		character := digits[i]
		if (character < '0' || character > '9') && (character < 'a' || character > 'f') && (character < 'A' || character > 'F') {
			return false
		}
	}
	return true
}

// containsColor reports whether a line sets a colour anywhere. Deliberately
// broad: outside a classDef there is no acceptable colour, so the question
// is only whether one is present, never which.
func containsColor(line string, strict bool) bool {
	if strings.Contains(line, "rgb(") || strings.Contains(line, "rgba(") || strings.Contains(line, "hsl(") {
		return true
	}
	return containsHexColor(line, strict) || containsNamedColor(line)
}

// containsHexColor reports whether a line holds a # with three to eight hex
// digits; under strict it must also be assigned to a colour role.
func containsHexColor(line string, strict bool) bool {
	for index, character := range line {
		if character != '#' {
			continue
		}
		digits := strings.IndexFunc(line[index+1:], func(following rune) bool { return !isASCIIHexDigit(following) })
		if digits < 0 {
			digits = len(line) - index - 1
		}
		if digits < 3 || digits > 8 {
			continue
		}
		if !strict || isAssignedColor(line[:index]) {
			return true
		}
	}
	return false
}

// containsNamedColor reports a colour named as a word rather than a value,
// in a role that sets one.
func containsNamedColor(line string) bool {
	for assignment := range strings.SplitSeq(line, ",") {
		role, value, ok := strings.Cut(assignment, ":")
		if !ok || strings.TrimSpace(value) == "" {
			continue
		}
		fields := strings.Split(strings.TrimSpace(role), " ")
		if last := fields[len(fields)-1]; last == roleFill || last == roleStroke || last == roleColor {
			return true
		}
	}
	return false
}

func isASCIIHexDigit(character rune) bool {
	return character >= '0' && character <= '9' || character >= 'a' && character <= 'f' || character >= 'A' && character <= 'F'
}

// isAssignedColor reports whether the text before a `#` makes it the value
// of a colour property. `fill:#fff` and `"primaryColor": "#fff"` qualify;
// `fixes PR #123` does not, because nothing there assigns a colour.
func isAssignedColor(before string) bool {
	assigned := strings.TrimRight(before, " \"'")
	property, ok := cutSuffix(assigned, ":")
	if !ok {
		return false
	}
	trimmed := strings.TrimRight(property, " \"'")
	index := len(trimmed)
	for index > 0 && isASCIIAlphanumeric(trimmed[index-1]) {
		index--
	}
	return isColorProperty(strings.ToLower(trimmed[index:]))
}

// isColorProperty reports whether a property name sets a colour.
func isColorProperty(word string) bool {
	switch word {
	case roleFill, roleStroke, "background", "bkg":
		return true
	}
	return strings.HasSuffix(word, roleColor) || strings.HasSuffix(word, "bkg") || strings.HasSuffix(word, "border")
}

func cutSuffix(text, suffix string) (string, bool) {
	if !strings.HasSuffix(text, suffix) {
		return text, false
	}
	return text[:len(text)-len(suffix)], true
}

func isASCIIAlphanumeric(character byte) bool {
	return character >= 'a' && character <= 'z' || character >= 'A' && character <= 'Z' || character >= '0' && character <= '9'
}

// colorsABox reports a sequence-diagram box naming a colour, which that
// syntax cannot express as a hex value and so can never come from the palette.
func colorsABox(line string) bool {
	rest, ok := strings.CutPrefix(line, "box ")
	if !ok {
		return false
	}
	fields := strings.Fields(rest)
	if len(fields) == 0 {
		return false
	}
	switch strings.ToLower(fields[0]) {
	case "aqua", "black", "blue", "brown", "cyan", "fuchsia", "gray", "grey",
		"green", "lime", "magenta", "maroon", "navy", "olive", "orange",
		"pink", "purple", "red", "silver", "teal", "white", "yellow",
		"lightblue", "lightgreen":
		return true
	}
	return false
}

func luminance(color string) (float64, bool) {
	digits, found := strings.CutPrefix(color, "#")
	if !found || len(digits) != hexColorDigits {
		return 0, false
	}
	channel := func(from int) (float64, bool) {
		value, err := strconv.ParseUint(digits[from:from+channelDigits], 16, 8)
		if err != nil {
			return 0, false
		}
		scaled := float64(value) / channelMax
		if scaled <= linearThreshold {
			return scaled / linearSlope, true
		}
		return math.Pow((scaled+gammaOffset)/(1+gammaOffset), gammaExponent), true
	}
	red, found := channel(0)
	if !found {
		return 0, false
	}
	green, found := channel(greenAt)
	if !found {
		return 0, false
	}
	blue, found := channel(blueAt)
	if !found {
		return 0, false
	}
	return 0.2126*red + 0.7152*green + 0.0722*blue, true
}

func contrast(first, second float64) float64 {
	lighter, darker := first, second
	if darker > lighter {
		lighter, darker = darker, lighter
	}
	return (lighter + contrastFlare) / (darker + contrastFlare)
}

// The WCAG 2 relative-luminance and contrast constants, and the shape of a
// six-digit hexadecimal color.
const (
	hexColorDigits  = 6
	channelDigits   = 2
	greenAt         = channelDigits
	blueAt          = 2 * channelDigits
	channelMax      = 255.0
	linearThreshold = 0.03928
	linearSlope     = 12.92
	gammaOffset     = 0.055
	gammaExponent   = 2.4
	contrastFlare   = 0.05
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

// graphemeCount measures a visible segment in extended grapheme clusters,
// the units a reader counts.
func graphemeCount(text string) int {
	count := 0
	segments := uniseg.NewGraphemes(text)
	for segments.Next() {
		count++
	}
	return count
}

func mermaidRefused(format Format, code domain.ErrorCode, reason string) Outcome {
	report := NewReport(validatorMermaid, "diagram")
	report.Refusal = &reason
	report.RefusalCode = code
	return report.Render(format)
}
