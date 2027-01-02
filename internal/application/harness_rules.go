// Harness adapter and path rules.

package application

import (
	"fmt"
	"slices"
	"sort"
	"strings"
)

// harnessRootInstruction is the repository root instruction the canonical
// discovery always reads.
const harnessRootInstruction = "AGENTS.md"

// harnessAgentsRootValue is the historical canonical agents tree, kept when
// the configuration declares no agents root.
const harnessAgentsHistory = ".agents/agents/"

// harnessSkillsRoot is the canonical skills tree discovery always reads.
const harnessSkillsRoot = ".agents/skills/"

// harnessAllowMap is the dispatch format that writes a deny-all entry and
// one allow per name.
const harnessAllowMap = "allow-map"

// harnessNamesPlaceholder is the placeholder a dispatch member template
// replaces with the names.
const harnessNamesPlaceholder = "{names}"

// harnessGeneratedMarker is the phrase that claims a file, or a region of
// one, as RHINO output. Matched case-insensitively on any line. RHINO
// writes it nowhere, so a file outside every adapter family that carries it
// tells a maintainer the region is machine-owned when nothing owns it.
const harnessGeneratedMarker = "rhino generated"

// Whether an agent pattern writes one file per agent inside the canonical
// agents tree instead of replacing a family directory.
//
// The shape is exactly one `{name}` placeholder with a literal path segment
// after it, under the canonical agents directory: `.agents/agents/{name}`
// plus `/` and more. A flat `.agents/agents/{name}.md` has no such segment
// and stays invalid, so generation can never overwrite a canonical source.
func isExactHarnessAgentPattern(pattern string) bool {
	head, tail, found := strings.Cut(pattern, "{name}")
	if !found {
		return false
	}
	if strings.Count(pattern, "{name}") != 1 {
		return false
	}
	if !strings.HasPrefix(tail, "/") || len(tail) <= 1 {
		return false
	}
	if strings.ContainsAny(head, "{}") || strings.ContainsAny(tail, "{}") {
		return false
	}
	sample := strings.ReplaceAll(pattern, "{name}", "adapter")
	normalized, foundValue := normalHarnessPath(sample)
	if !foundValue || normalized != sample {
		return false
	}
	root := strings.TrimSuffix(head, "/")
	normalizedRoot, foundValue := normalHarnessPath(root)
	// The sample already normalized to itself, so its root, the text before
	// `{name}` without its separator, normalizes to itself too.
	if !foundValue {
		return false
	}
	return normalizedRoot == strings.TrimSuffix(harnessAgentsHistory, "/")
}

func validateHarnessAdapter(profile string, adapter *harnessAdapter, agent bool) (string, string, bool) {
	root, ok := harnessAdapterRoot(adapter.path)
	if !ok {
		return "", fmt.Sprintf("profile `%s` has an invalid adapter path", profile), true
	}
	if strings.HasPrefix(root, ".agents/") || root == harnessRootInstruction {
		return "", fmt.Sprintf("profile `%s` has an invalid adapter path", profile), true
	}
	if reason, failed := validateHarnessAdapterFields(profile, adapter, agent); failed {
		return "", reason, true
	}
	return root, "", false
}

func validateHarnessAdapterFields(profile string, adapter *harnessAdapter, agent bool) (string, bool) {
	if reason, failed := validateHarnessRoute(profile, adapter.route); failed {
		return reason, true
	}
	reason := harnessAdapterFormatReason(adapter)
	if reason == "" {
		reason = harnessAdapterTierReason(adapter, agent)
	}
	if reason == "" {
		reason = harnessAdapterSkillReason(adapter, agent)
	}
	if reason == "" {
		reason = harnessAdapterFieldsReason(adapter)
	}
	if reason != "" {
		return fmt.Sprintf("profile `%s` %s", profile, reason), true
	}
	return "", false
}

// harnessAdapterFormatReason refuses a route field that does not suit the
// adapter format.
func harnessAdapterFormatReason(adapter *harnessAdapter) string {
	if (adapter.format == formatFrontMatter) != (adapter.routeField == "body") {
		return "has a route field incompatible with its adapter format"
	}
	if strings.TrimSpace(adapter.routeField) == "" {
		return "has an empty adapter route field"
	}
	return ""
}

// harnessAdapterTierReason refuses tier projection a skill adapter cannot
// hold, and effort or empty-tier values with no field to carry them.
func harnessAdapterTierReason(adapter *harnessAdapter, agent bool) string {
	tier := adapter.tierFields
	switch {
	case !agent && tier != nil:
		return "projects a tier into a skill adapter"
	case !agent && adapter.emptyTier != nil:
		return "projects an empty tier into a skill adapter"
	case adapter.effortValues != nil && harnessLacksEffortField(tier):
		return "declares effort values without an effort field"
	case adapter.emptyTier != nil && tier == nil:
		return "declares empty-tier values without tier fields"
	}
	return ""
}

// harnessLacksEffortField reports whether the tier fields carry no effort,
// neither as a field nor as a model suffix.
func harnessLacksEffortField(tier *harnessTierFields) bool {
	return tier == nil || !tier.hasEffort && tier.effortSuffix == ""
}

// harnessAdapterSkillReason refuses agent-only keys in a skill adapter, and
// an invalid dispatches declaration.
func harnessAdapterSkillReason(adapter *harnessAdapter, agent bool) string {
	switch {
	case !agent && len(adapter.lists) != 0:
		return "projects an agent list into a skill adapter"
	case !agent && adapter.agents != nil:
		return "selects agents in a skill adapter"
	case !agent && adapter.dispatches != nil:
		return "projects a dispatch list into a skill adapter"
	case adapter.dispatches != nil && !validHarnessDispatches(adapter.dispatches):
		return "has an invalid dispatches declaration"
	}
	return ""
}

// harnessAdapterFieldsReason refuses a repeated or empty field name, an
// invalid capability translation, and invalid tier fields.
func harnessAdapterFieldsReason(adapter *harnessAdapter) string {
	directFields, valid := harnessDirectFieldNames(adapter)
	if !valid {
		return "repeats or omits an adapter field"
	}
	if reason := harnessTranslationsReason(adapter.translations, directFields); reason != "" {
		return reason
	}
	if adapter.tierFields != nil && !harnessTierFieldsValid(adapter.tierFields) {
		return "has invalid tier fields"
	}
	return ""
}

// harnessDirectFieldNames gathers the identity, fixed and list field names,
// and reports false when one is empty, repeats, or holds the dispatch root.
func harnessDirectFieldNames(adapter *harnessAdapter) (map[string]bool, bool) {
	directFields := map[string]bool{}
	for _, names := range [][]string{
		sortedHarnessMapKeys(adapter.identity),
		sortedHarnessMapKeys(adapter.fixed),
		sortedHarnessMapKeys(adapter.lists),
	} {
		for _, field := range names {
			if strings.TrimSpace(field) == "" || directFields[field] {
				return nil, false
			}
			directFields[field] = true
		}
	}
	if adapter.dispatches != nil {
		root, _, _ := strings.Cut(adapter.dispatches.field, ".")
		if directFields[root] {
			return nil, false
		}
	}
	return directFields, true
}

// harnessTranslationsReason refuses an invalid capability translation, and
// two translations of one field that disagree on members.
func harnessTranslationsReason(translations []harnessTranslation, directFields map[string]bool) string {
	translationFields := map[string]bool{}
	for _, translation := range translations {
		members := len(translation.members) != 0 || len(translation.absentMembers) != 0
		if !harnessTranslationValid(&translation, members, directFields) {
			return "has an invalid capability translation"
		}
		if previous, present := translationFields[translation.field]; present && previous != members {
			return "mixes incompatible capability translations"
		}
		translationFields[translation.field] = members
	}
	return ""
}

// harnessTranslationValid reports whether a translation names a field of its
// own, writes either members or entries, and names a capability exactly when
// its condition needs one.
func harnessTranslationValid(translation *harnessTranslation, members bool, directFields map[string]bool) bool {
	entries := len(translation.entries) != 0
	capability := translation.when == whenAlways || translation.when == whenNoDispatches
	return strings.TrimSpace(translation.field) != "" &&
		members != entries &&
		capability == (translation.capability == nil) &&
		!directFields[translation.field]
}

// harnessTierFieldsValid reports whether the model field is named and the
// effort field, when present, is named apart from it.
func harnessTierFieldsValid(fields *harnessTierFields) bool {
	if strings.TrimSpace(fields.model) == "" {
		return false
	}
	return !fields.hasEffort || strings.TrimSpace(fields.effort) != "" && fields.model != fields.effort
}

// sortedHarnessMapKeys lists one native field map's keys in the sorted
// order the oracle's ordered maps compare them in.
func sortedHarnessMapKeys(group map[string]string) []string {
	names := make([]string, 0, len(group))
	for name := range group {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// A dispatch field is one native field, or one map field and its key; an
// allow map may nest, and a member template adds to a top-level member list
// and names the list exactly once.
func validHarnessDispatches(dispatches *harnessDispatches) bool {
	segments := strings.Split(dispatches.field, ".")
	if len(segments) > len([]string{"map", "key"}) {
		return false
	}
	for _, segment := range segments {
		if strings.TrimSpace(segment) == "" {
			return false
		}
	}
	return dispatches.format == harnessAllowMap ||
		(len(segments) == 1 && strings.Count(dispatches.format, harnessNamesPlaceholder) == 1)
}

func validateHarnessRoute(profile, route string) (string, bool) {
	if strings.Count(route, "{path}") != 1 {
		return fmt.Sprintf("profile `%s` must declare exactly one `{path}` route placeholder", profile), true
	}
	return "", false
}

func harnessAdapterRoot(pattern string) (string, bool) {
	if strings.Count(pattern, "{name}") != 1 {
		return "", false
	}
	sample := strings.ReplaceAll(pattern, "{name}", "adapter")
	normalized, found := normalHarnessPath(sample)
	if !found || normalized != sample {
		return "", false
	}
	head, _, _ := strings.Cut(pattern, "{name}")
	root := strings.TrimSuffix(head, "/")
	normalizedRoot, found := normalHarnessPath(root)
	if !found {
		return "", false
	}
	return normalizedRoot, true
}

func requireHarnessAxis(profile, axis string, required, supported []string) (string, bool) {
	support := map[string]bool{}
	for _, item := range supported {
		support[item] = true
	}
	for _, item := range required {
		if strings.TrimSpace(item) == "" {
			return fmt.Sprintf("harness: required %s is empty", axis), true
		}
		if !support[item] {
			return fmt.Sprintf("profile `%s` cannot represent required %s `%s`", profile, axis, item), true
		}
	}
	return "", false
}

// harnessAgentsRoot reports the canonical agents root this run discovers,
// with its trailing separator. An omitted `agents-root` keeps the
// historical `.agents/agents/` tree, so a repository that declares nothing
// discovers exactly what it always did. A declared root is normalized like
// every other repository path; one that climbs out of the repository, or is
// empty, refuses here before discovery reads it.
func harnessAgentsRoot(decoded *harnessConfig) (string, string, bool) {
	if decoded.agentsRoot == nil {
		return harnessAgentsHistory, "", false
	}
	root, ok := normalHarnessPath(*decoded.agentsRoot)
	if !ok {
		return "", fmt.Sprintf("harness: invalid canonical agents root `%s`", *decoded.agentsRoot), true
	}
	return root + "/", "", false
}

func containsHarnessPath(paths []string, path string) bool {
	return slices.Contains(paths, path)
}

// normalHarnessPath normalizes one repository path the way every adapter
// path is normalized: trimmed of separators, with no empty, current-dir,
// parent-dir, or backslash segments.
func normalHarnessPath(path string) (string, bool) {
	trimmed := strings.Trim(path, "/")
	if trimmed == "" {
		return "", false
	}
	for segment := range strings.SplitSeq(trimmed, "/") {
		if segment == "" || segment == "." || segment == ".." || strings.ContainsRune(segment, '\\') {
			return "", false
		}
	}
	return trimmed, true
}

func underHarnessRoot(path, root string) bool {
	return path == root || (strings.HasPrefix(path, root) && len(path) > len(root) && path[len(root)] == '/')
}

// harnessAdapterRoots normalizes family roots and refuses duplicates and
// nesting: one family inside another would make ownership ambiguous.
func harnessAdapterRoots(roots []string) ([]string, error) {
	normalized := make([]string, 0, len(roots))
	for _, root := range roots {
		path, ok := normalHarnessPath(root)
		if !ok {
			return nil, fmt.Errorf("%w `%s`", errInvalidAdapterRoot, root)
		}
		normalized = append(normalized, path)
	}
	sort.Strings(normalized)
	deduped := normalized[:0]
	for i, path := range normalized {
		if i == 0 || path != normalized[i-1] {
			deduped = append(deduped, path)
		}
	}
	normalized = deduped
	if len(normalized) != len(roots) {
		return nil, errAdapterRootsMustBeDistinct
	}
	for i := 1; i < len(normalized); i++ {
		if underHarnessRoot(normalized[i], normalized[i-1]) {
			return nil, errAdapterRootsMustBeDistinct
		}
	}
	return normalized, nil
}

// harnessExactPaths normalizes individually managed adapter files and
// refuses any overlap with a replaceable family. A path in a family is
// already covered by that family's atomic replacement; listing it twice
// would make ownership ambiguous.
func harnessExactPaths(roots, exact []string) ([]string, error) {
	normalized := make([]string, 0, len(exact))
	for _, path := range exact {
		clean, ok := normalHarnessPath(path)
		if !ok {
			return nil, fmt.Errorf("%w `%s`", errInvalidExactAdapterPath, path)
		}
		normalized = append(normalized, clean)
	}
	sort.Strings(normalized)
	deduped := normalized[:0]
	for i, path := range normalized {
		if i == 0 || path != normalized[i-1] {
			deduped = append(deduped, path)
		}
	}
	normalized = deduped
	if len(normalized) != len(exact) {
		return nil, errExactAdapterPathsMustBe
	}
	for _, path := range normalized {
		for _, root := range roots {
			if underHarnessRoot(path, root) {
				return nil, errExactAdapterPathsMustBe
			}
		}
	}
	return normalized, nil
}

// harnessUnderRoots reports whether a path sits under any adapter root.
func harnessUnderRoots(path string, roots []string) bool {
	for _, root := range roots {
		if underHarnessRoot(path, root) {
			return true
		}
	}
	return false
}
