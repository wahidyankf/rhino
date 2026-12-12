// Filename validation: kebab-case, path-prefixed, and fragment shapes.

package application

import (
	"errors"
	"fmt"
	"strings"

	"github.com/wahidyankf/rhino/internal/application/config"
	"github.com/wahidyankf/rhino/internal/domain"
)

// Finding kinds the naming validator reports.
const (
	namingInvalidKind   = "invalid-md-name"
	namingFragmentKind  = "fragmented-md-name"
	namingSurfacesKey   = "md-naming.surfaces"
	namingExemptKey     = "md-naming.exempt"
	namingKebabStyle    = "kebab-case"
	namingPrefixedStyle = "path-prefixed"
)

// The refusals of a malformed md-naming declaration.
var (
	errNamingUnknownKey        = errors.New(namingSurfacesKey + " names unknown key")
	errNamingSurfaceNoGlob     = errors.New(namingSurfacesKey + " names no glob")
	errNamingKebabSeparator    = errors.New(namingSurfacesKey + ": a kebab-case surface declares no separator")
	errNamingPrefixedSeparator = errors.New(namingSurfacesKey + ": a path-prefixed surface declares no separator")
	errNamingStyle             = errors.New(namingSurfacesKey + ": unrecognized style")
	errNamingExemptNoGlob      = errors.New(namingExemptKey + " names no glob")
)

// fragments are the closed mechanical shapes of half a document.
func namingFragments() []string {
	return []string{"-part-", "-continuation-", "-continued"}
}

// namingSurface is one declared surface: a glob plus its filename style.
type namingSurface struct {
	glob      string
	style     string
	separator string
	hasSep    bool
}

func namingValidate(document *config.Document, tree Tree, format Format) Outcome {
	mapping, ok := document.PolicyGroup("markdown", validatorNaming)
	if !ok {
		return undeclaredPolicy(validatorNaming, subjectFile, "policies.markdown.naming", format)
	}
	surfaces, exempt, refusal := decodeNaming(mapping)
	if refusal != nil {
		return namingRefused(format, domain.ConfigUnusable, refusal.Error())
	}
	globs := surfaceGlobs(surfaces)
	if err := compileGlobs(globs); err != nil {
		return namingRefused(format, domain.ConfigUnusable, namingSurfacesKey+": "+err.Error())
	}
	if err := compileGlobs(exempt); err != nil {
		return namingRefused(format, domain.ConfigUnusable, namingExemptKey+": "+err.Error())
	}
	shared, scanErr := document.ScanExcludeDirectories()
	if scanErr != nil {
		return namingRefused(format, domain.ConfigUnusable, scanErr.Error())
	}
	files, surfaceErr := surfaceFiles(tree, globs, shared)
	if surfaceErr != nil {
		return namingRefused(format, surfaceErr.code, surfaceErr.reason)
	}
	report := NewReport(validatorNaming, subjectFile)
	for _, file := range files {
		if err := inspectNaming(file.path, surfaces, exempt, report); err != nil {
			return namingRefused(format, domain.ConfigUnusable, namingSurfacesKey+": "+err.Error())
		}
	}
	return report.Render(format)
}

// inspectNaming checks one reached Markdown file's name. A fragment shape is
// not a style: exemptions excuse the style, never half a document. The last
// matching surface governs: a later declaration is the more specific intent.
func inspectNaming(path string, surfaces []namingSurface, exempt []string, report *Report) error {
	if !isMarkdown(path) {
		return nil
	}
	if finding, ok := namingFragment(path); ok {
		report.Findings = append(report.Findings, finding)
	}
	if matchesAny(exempt, path) {
		return nil
	}
	governed := -1
	for index, surface := range surfaces {
		found, err := Match(surface.glob, path)
		if err != nil {
			return err
		}
		if found {
			governed = index
		}
	}
	if governed < 0 {
		return nil
	}
	report.Scanned = append(report.Scanned, path)
	report.Inspected++
	if finding, ok := inspectName(path, surfaces[governed], literalRoot(surfaces[governed].glob)); ok {
		report.Findings = append(report.Findings, finding)
	}
	return nil
}

// decodeNaming projects the declared naming policy into surfaces. Every key
// is required: the difference between "nothing is exempt" and "the exemptions
// were forgotten" stays visible in the file.
func decodeNaming(mapping map[string]any) ([]namingSurface, []string, error) {
	if unknown, stray := unknownKey(mapping, keySurfaces, "exempt"); stray {
		return nil, nil, fmt.Errorf("%w `%s`", errPoliciesMarkdownNamingNamesUnknown, unknown)
	}
	rawSurfaces, isList := mapping[keySurfaces].([]any)
	if !isList {
		return nil, nil, errNamingSurfacesNoSurfaces
	}
	rawExempt, isList := mapping["exempt"].([]any)
	if !isList {
		return nil, nil, errPoliciesMarkdownNamingExemptNames
	}
	surfaces := make([]namingSurface, 0, len(rawSurfaces))
	for _, item := range rawSurfaces {
		surface, err := decodeNamingSurface(item)
		if err != nil {
			return nil, nil, err
		}
		surfaces = append(surfaces, surface)
	}
	exempt, allText := textItems(rawExempt, isNotBlank)
	if !allText {
		return nil, nil, errNamingExemptNoGlob
	}
	if exempt == nil {
		exempt = []string{}
	}
	return surfaces, exempt, nil
}

// decodeNamingSurface decodes one surface: its glob, its style and the
// separator a prefixed style needs.
func decodeNamingSurface(item any) (namingSurface, error) {
	var none namingSurface
	entry, ok := item.(map[string]any)
	if !ok {
		return none, errNamingSurfacesNoSurface
	}
	if unknown, stray := unknownKey(entry, keyGlob, "style", "separator"); stray {
		return none, fmt.Errorf("%w `%s`", errNamingUnknownKey, unknown)
	}
	glob := valueAs[string](entry[keyGlob])
	if strings.TrimSpace(glob) == "" {
		return none, errNamingSurfaceNoGlob
	}
	style := valueAs[string](entry["style"])
	separator := valueAs[string](entry["separator"])
	_, hasSep := entry["separator"]
	switch style {
	case namingKebabStyle:
		if hasSep {
			return none, errNamingKebabSeparator
		}
	case namingPrefixedStyle:
		if !hasSep || strings.TrimSpace(separator) == "" {
			return none, errNamingPrefixedSeparator
		}
	default:
		return none, fmt.Errorf("%w `%s`: expected `kebab-case` or `path-prefixed`", errNamingStyle, style)
	}
	return namingSurface{glob: glob, style: style, separator: separator, hasSep: hasSep}, nil
}

func surfaceGlobs(surfaces []namingSurface) []string {
	globs := make([]string, 0, len(surfaces))
	for _, surface := range surfaces {
		globs = append(globs, surface.glob)
	}
	return globs
}

func matchesAny(patterns []string, path string) bool {
	for _, pattern := range patterns {
		if ok, err := Match(pattern, path); err == nil && ok {
			return true
		}
	}
	return false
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

// namingFragment reports the closed mechanical shapes of half a document:
// -part- and -continuation- take a number, -continued takes nothing. The
// ending is tested rather than the substring, so -parted and -part-two stay
// ordinary names.
func namingFragment(path string) (Finding, bool) {
	file := path
	if index := strings.LastIndex(file, "/"); index >= 0 {
		file = file[index+1:]
	}
	stem := file
	if dot := strings.LastIndex(stem, "."); dot >= 0 {
		stem = stem[:dot]
	}
	fragmented := false
	for _, shape := range namingFragments() {
		if shape == "-continued" {
			if strings.HasSuffix(stem, shape) {
				fragmented = true
			}
			continue
		}
		if index := strings.LastIndex(stem, shape); index >= 0 {
			tail := stem[index+len(shape):]
			if tail != "" && isDigits(tail) {
				fragmented = true
			}
		}
	}
	if !fragmented {
		return Finding{}, false
	}
	return NewFinding(namingFragmentKind, path,
		"is named as a fragment; a document that outgrew its budget splits into an entrypoint and a companion set rather than into numbered halves"), true
}

func isDigits(value string) bool {
	for _, character := range value {
		if character < '0' || character > '9' {
			return false
		}
	}
	return true
}

func inspectName(path string, surface namingSurface, root string) (Finding, bool) {
	directory, file := "", path
	if index := strings.LastIndex(path, "/"); index >= 0 {
		directory, file = path[:index], path[index+1:]
	}
	stem := file
	if dot := strings.LastIndex(stem, "."); dot >= 0 {
		stem = stem[:dot]
	}
	if surface.style == namingKebabStyle {
		if isKebabCase(stem) {
			return Finding{}, false
		}
		return NewFinding(namingInvalidKind, path,
			"is not named in the declared kebab-case style"), true
	}
	expected := encodedPrefix(directory, root)
	var named bool
	if prefix, content, ok := strings.Cut(stem, surface.separator); ok {
		named = prefix == expected && isKebabCase(content)
	} else {
		// A file directly at the surface root has no directory to encode,
		// so it carries a content name and no separator.
		named = expected == "" && isKebabCase(stem)
	}
	if named {
		return Finding{}, false
	}
	finding := NewFinding(namingInvalidKind, path,
		"is not named in the declared path-prefixed style")
	finding.Details = append(finding.Details, TextDetail("prefix", expected))
	return finding, true
}

// isKebabCase reports lowercase alphanumeric runs joined by single hyphens.
func isKebabCase(name string) bool {
	if name == "" {
		return false
	}
	for part := range strings.SplitSeq(name, "-") {
		if part == "" {
			return false
		}
		for _, character := range part {
			lower := character >= 'a' && character <= 'z'
			digit := character >= '0' && character <= '9'
			if !lower && !digit {
				return false
			}
		}
	}
	return true
}

// encodedPrefix is the prefix a directory encodes to, relative to its
// surface's root: one encoded segment per level, joined by hyphens.
func encodedPrefix(directory, root string) string {
	below := directory
	if root != "" {
		if trimmed, ok := strings.CutPrefix(directory, root); ok {
			below = trimmed
		} else {
			below = directory
		}
	}
	below = strings.Trim(below, "/")
	var segments []string
	for segment := range strings.SplitSeq(below, "/") {
		if segment == "" {
			continue
		}
		segments = append(segments, encodeSegment(segment))
	}
	return strings.Join(segments, "-")
}

// encodeSegment encodes one directory level: each hyphen-separated word
// concatenated after encoding.
func encodeSegment(segment string) string {
	var out strings.Builder
	for word := range strings.SplitSeq(segment, "-") {
		if word == "" {
			continue
		}
		out.WriteString(encodeWord(word))
	}
	return out.String()
}

// encodeWord keeps two characters of a word, or one character and an
// underscore so a one-character word stays visible.
func encodeWord(word string) string {
	lowered := strings.ToLower(word)
	characters := []rune(lowered)
	if len(characters) == 1 {
		return lowered + "_"
	}
	return string(characters[:2])
}

// literalRoot is the fixed leading path of a glob: every segment before the
// first one carrying a metacharacter. Prefixes are relative to it, derived
// from the glob so the two cannot disagree.
func literalRoot(glob string) string {
	var segments []string
	for segment := range strings.SplitSeq(glob, "/") {
		if strings.ContainsAny(segment, "*?[{") {
			break
		}
		segments = append(segments, segment)
	}
	return strings.Join(segments, "/")
}

func namingRefused(format Format, code domain.ErrorCode, reason string) Outcome {
	report := NewReport(validatorNaming, subjectFile)
	report.Refusal = &reason
	report.RefusalCode = code
	return report.Render(format)
}
