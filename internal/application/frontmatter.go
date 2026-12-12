// Front-matter validation: declared schema over leading declarations.

package application

import (
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/wahidyankf/rhino/internal/application/config"
	"github.com/wahidyankf/rhino/internal/domain"
)

// frontmatterSurface is one declared surface: a glob plus the schema it
// enforces. Every key list is the repository's; the reading is the tool's.
type frontmatterSurface struct {
	glob    string
	require []string
	values  map[string][]string
	isoDate []string
	forbid  []string
}

// frontmatterEntry is one top-level declaration and its line.
type frontmatterEntry struct {
	line  int
	key   string
	value string
}

func frontmatterValidate(document *config.Document, tree Tree, format Format) Outcome {
	mapping, ok := document.PolicyGroup("markdown", validatorFrontmatter)
	if !ok {
		return undeclaredPolicy(validatorFrontmatter, subjectFile, "policies.markdown.frontmatter", format)
	}
	surfaces, refusal := decodeFrontmatter(mapping)
	if refusal != nil {
		return frontmatterRefused(format, domain.ConfigUnusable, refusal.Error())
	}
	globs := frontmatterGlobs(surfaces)
	if err := compileGlobs(globs, "probe.md"); err != nil {
		return frontmatterRefused(format, domain.ConfigUnusable, "md-frontmatter.surfaces: "+err.Error())
	}
	shared, err := document.ScanExcludeDirectories()
	if err != nil {
		return frontmatterRefused(format, domain.ConfigUnusable, err.Error())
	}
	files, surfaceErr := surfaceFiles(tree, globs, shared)
	if surfaceErr != nil {
		return frontmatterRefused(format, surfaceErr.code, surfaceErr.reason)
	}
	report := NewReport(validatorFrontmatter, subjectFile)
	for _, file := range files {
		text, governed, unreadable := governedText(tree, file, globs)
		if unreadable != "" {
			return frontmatterRefused(format, domain.FileUnreadable, unreadable)
		}
		if governed < 0 {
			continue
		}
		report.Scanned = append(report.Scanned, file.path)
		report.Inspected++
		inspectFrontmatter(file.path, text, surfaces[governed], report)
	}
	return report.Render(format)
}

// compileGlobs refuses the first glob that does not compile against a probe
// path.
func compileGlobs(globs []string, probe string) error {
	for _, pattern := range globs {
		if _, err := Match(pattern, probe); err != nil {
			return err
		}
	}
	return nil
}

// governedText reads a reached Markdown file that a surface governs, and
// returns the governing surface's index, or -1 for a file no surface
// governs or that is gone. The last matching surface governs: a later
// declaration is the more specific intent, the same rule every surface list
// states.
func governedText(tree Tree, file reachedFile, globs []string) (string, int, string) {
	if !isMarkdown(file.path) {
		return "", -1, ""
	}
	governed := -1
	for i, glob := range globs {
		// Every glob compiled against a probe path first. Match refuses a
		// pattern on its shape alone, so none reaching here can fail.
		if matchesValidated(glob, file.path) {
			governed = i
		}
	}
	if governed < 0 {
		return "", -1, ""
	}
	text, absent, unreadable := readSelected(tree, file.source, file.path)
	if unreadable != "" || absent {
		return "", -1, unreadable
	}
	return text, governed, ""
}

// decodeFrontmatter projects the declared schema into surfaces. The required
// lists stay visible: a surface that requires nothing and one whose
// requirements were forgotten have to look different in the file.
func decodeFrontmatter(mapping map[string]any) ([]frontmatterSurface, error) {
	for key := range mapping {
		if key != keySurfaces {
			return nil, fmt.Errorf("%w `%s`", errPoliciesMarkdownFrontmatterNamesUnknown, key)
		}
	}
	rawSurfaces, ok := mapping[keySurfaces].([]any)
	if !ok {
		return nil, errFrontmatterSurfacesNoSurfaces
	}
	surfaces := make([]frontmatterSurface, 0, len(rawSurfaces))
	for _, item := range rawSurfaces {
		surface, err := decodeFrontmatterSurface(item)
		if err != nil {
			return nil, err
		}
		surfaces = append(surfaces, surface)
	}
	return surfaces, nil
}

// decodeFrontmatterSurface decodes one surface: its glob, required keys,
// closed sets, date keys and forbidden keys.
func decodeFrontmatterSurface(item any) (frontmatterSurface, error) {
	var none frontmatterSurface
	entry, found := item.(map[string]any)
	if !found {
		return none, errFrontmatterSurfacesNoSurface
	}
	for key := range entry {
		if key != keyGlob && key != "require" && key != "enum" && key != "iso-date" && key != "forbid" {
			return none, fmt.Errorf("%w `%s`", errMdFrontmatterSurfacesNamesUnknown, key)
		}
	}
	glob := valueAs[string](entry[keyGlob])
	if strings.TrimSpace(glob) == "" {
		return none, errFrontmatterSurfacesNoGlob
	}
	require, ok := frontmatterTexts(entry["require"])
	if !ok {
		return none, errFrontmatterSurfacesNoRequire
	}
	values, err := decodeFrontmatterEnum(entry)
	if err != nil {
		return none, err
	}
	isoDate, err := stringList(entry, "iso-date")
	if err != nil {
		return none, err
	}
	forbid, err := stringList(entry, "forbid")
	if err != nil {
		return none, err
	}
	return frontmatterSurface{glob: glob, require: require, values: values, isoDate: isoDate, forbid: forbid}, nil
}

// frontmatterTexts reads a list whose every item is text.
func frontmatterTexts(raw any) ([]string, bool) {
	items, ok := raw.([]any)
	if !ok {
		return nil, false
	}
	texts := make([]string, 0, len(items))
	for _, item := range items {
		text, ok := item.(string)
		if !ok {
			return nil, false
		}
		texts = append(texts, text)
	}
	return texts, true
}

// decodeFrontmatterEnum decodes the optional closed sets, each key's
// permitted values.
func decodeFrontmatterEnum(entry map[string]any) (map[string][]string, error) {
	values := map[string][]string{}
	rawEnum, present := entry["enum"]
	if !present {
		return values, nil
	}
	mapping, ok := rawEnum.(map[string]any)
	if !ok {
		return nil, errFrontmatterSurfacesNoEnum
	}
	for key, raw := range mapping {
		permitted, ok := frontmatterTexts(raw)
		if !ok {
			return nil, errFrontmatterSurfacesNoEnum
		}
		if len(permitted) == 0 {
			permitted = nil
		}
		values[key] = permitted
	}
	return values, nil
}

func stringList(entry map[string]any, key string) ([]string, error) {
	raw, present := entry[key]
	if !present {
		return nil, nil
	}
	items, ok := raw.([]any)
	if !ok {
		return nil, fmt.Errorf("%w %s", errFrontmatterSurfacesNamesNo, key)
	}
	out := make([]string, 0, len(items))
	for _, item := range items {
		text, ok := item.(string)
		if !ok {
			return nil, fmt.Errorf("%w %s", errFrontmatterSurfacesNamesNo, key)
		}
		out = append(out, text)
	}
	return out, nil
}

func frontmatterGlobs(surfaces []frontmatterSurface) []string {
	globs := make([]string, 0, len(surfaces))
	for _, surface := range surfaces {
		globs = append(globs, surface.glob)
	}
	return globs
}

func inspectFrontmatter(path, text string, surface frontmatterSurface, report *Report) {
	entries, unterminated := readHead(text)
	if unterminated {
		report.Findings = append(report.Findings,
			frontmatterFinding("unterminated-frontmatter", path, "front matter opens and never closes", 1))
		return
	}
	for _, key := range surface.require {
		if heldEntry(entries, key) == nil {
			// Line 1, because the fault is the absence and the absence has
			// no position of its own; the file's first line is where a
			// reader starts looking for it.
			report.Findings = append(report.Findings, frontmatterFinding("missing-frontmatter-key", path,
				fmt.Sprintf("front matter declares no `%s`", key), 1))
		}
	}
	for _, key := range surface.forbid {
		if entry := heldEntry(entries, key); entry != nil {
			report.Findings = append(report.Findings, frontmatterFinding("forbidden-frontmatter-key", path,
				fmt.Sprintf("`%s` is a key this surface forbids", key), entry.line))
		}
	}
	report.Findings = append(report.Findings, frontmatterValueFindings(path, entries, &surface)...)
}

// frontmatterFinding is one front matter finding at a line.
func frontmatterFinding(kind, path, message string, line int) Finding {
	finding := NewFinding(kind, path, message)
	finding.Line = &line
	return finding
}

// heldEntry finds the front matter entry for a key, or nil.
func heldEntry(entries []frontmatterEntry, name string) *frontmatterEntry {
	for i := range entries {
		if entries[i].key == name {
			return &entries[i]
		}
	}
	return nil
}

// frontmatterValueFindings checks the closed sets and dates. Both are rules
// about a value that is there. A key that is absent is require's business;
// reporting it twice would make one fault read as two.
func frontmatterValueFindings(path string, entries []frontmatterEntry, surface *frontmatterSurface) []Finding {
	var findings []Finding
	for key, permitted := range surface.values {
		entry := heldEntry(entries, key)
		if entry == nil || contains(permitted, entry.value) {
			continue
		}
		finding := frontmatterFinding("invalid-frontmatter-value", path,
			fmt.Sprintf("`%s` holds a value outside its declared set", key), entry.line)
		finding.Details = append(finding.Details, TextDetail("value", entry.value))
		findings = append(findings, finding)
	}
	for _, key := range surface.isoDate {
		entry := heldEntry(entries, key)
		if entry == nil || isISODate(entry.value) {
			continue
		}
		finding := frontmatterFinding("invalid-frontmatter-value", path,
			fmt.Sprintf("`%s` does not hold an ISO calendar date", key), entry.line)
		finding.Details = append(finding.Details, TextDetail("value", entry.value))
		findings = append(findings, finding)
	}
	return findings
}

// readHead reads a document's front matter from its first line. The block has
// to be the first thing in the file: a fence further down is a thematic break
// or a table rule, not front matter. It returns the entries and whether the
// block never closed.
func readHead(text string) ([]frontmatterEntry, bool) {
	var entries []frontmatterEntry
	lines := strings.Split(text, "\n")
	if len(lines) == 0 || strings.TrimRightFunc(lines[0], unicode.IsSpace) != frontMatterFence {
		return nil, false
	}
	for index := 1; index < len(lines); index++ {
		line := lines[index]
		if strings.TrimRightFunc(line, unicode.IsSpace) == frontMatterFence {
			return entries, false
		}
		if entry, ok := declaration(index+1, line); ok {
			entries = append(entries, entry)
		}
	}
	return nil, true
}

// declaration reads one top-level declaration. Indented lines belong to the
// value above them, so they are never top-level keys; neither is a comment.
func declaration(line int, text string) (frontmatterEntry, bool) {
	if text == "" {
		return frontmatterEntry{}, false
	}
	if first, _ := utf8.DecodeRuneInString(text); unicode.IsSpace(first) {
		return frontmatterEntry{}, false
	}
	if strings.HasPrefix(strings.TrimLeftFunc(text, unicode.IsSpace), "#") {
		return frontmatterEntry{}, false
	}
	key, value, ok := strings.Cut(text, ":")
	if !ok {
		return frontmatterEntry{}, false
	}
	key = strings.TrimSpace(key)
	if key == "" {
		return frontmatterEntry{}, false
	}
	return frontmatterEntry{line: line, key: key, value: unquoted(strings.TrimSpace(value))}, true
}

// unquoted strips the quotes a document may or may not have written the value
// with. The two spellings are the same value, so they get the same answer.
func unquoted(value string) string {
	for _, quote := range []string{"\"", "'"} {
		if inner, ok := strings.CutPrefix(value, quote); ok {
			if stripped, ok := strings.CutSuffix(inner, quote); ok {
				return stripped
			}
		}
	}
	return value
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

func frontmatterRefused(format Format, code domain.ErrorCode, reason string) Outcome {
	report := NewReport(validatorFrontmatter, subjectFile)
	report.Refusal = &reason
	report.RefusalCode = code
	return report.Render(format)
}
