// Rendering of harness adapter bytes.

package application

import (
	"fmt"
	"maps"
	"slices"
	"sort"
	"strings"
)

func renderHarnessProfile(profile *harnessProfile, sources []harnessSource, models harnessResolvedModels, desired map[string]string) (string, bool) {
	selected := harnessSelectedSources(profile, sources)
	if profile.machineLocal {
		profile.unrendered = harnessUnrenderedAgents(profile, sources)
	}
	if profile.instructionAdapter != nil {
		if reason, failed := renderHarnessInstruction(profile.instructionAdapter, selected, desired); failed {
			return reason, true
		}
	}
	if profile.agentAdapter != nil {
		if reason, failed := renderHarnessFamily(profile, profile.agentAdapter, sourceAgent, selected, models, desired); failed {
			return reason, true
		}
	}
	if profile.skillAdapter != nil {
		empty := harnessResolvedModels{rendered: map[string]string{}, recorded: map[string]string{}}
		if reason, failed := renderHarnessFamily(profile, profile.skillAdapter, "skill", selected, empty, desired); failed {
			return reason, true
		}
	}
	return "", false
}

// harnessInstructionPath names the first instruction source.
func harnessInstructionPath(selected []harnessSource) (string, bool) {
	for _, source := range selected {
		if source.kind == "instruction" {
			return source.path, true
		}
	}
	return "", false
}

// renderHarnessInstruction writes the instruction adapter: the route to the
// root instruction.
func renderHarnessInstruction(adapter *harnessInstructionAdapter, selected []harnessSource, desired map[string]string) (string, bool) {
	instruction, found := harnessInstructionPath(selected)
	if !found {
		return "harness: canonical discovery lost the root instruction", true
	}
	route, reason, failed := harnessRoute(adapter.route, instruction)
	if failed {
		return reason, true
	}
	return harnessAddFile(desired, adapter.path, route+"\n")
}

func renderHarnessFamily(profile *harnessProfile, adapter *harnessAdapter, kind string, sources []harnessSource, models harnessResolvedModels, desired map[string]string) (string, bool) {
	root, ok := harnessAdapterRoot(adapter.path)
	if !ok {
		return fmt.Sprintf("profile `%s` has an invalid adapter path", profile.id), true
	}
	for i := range sources {
		source := &sources[i]
		if source.kind != kind {
			continue
		}
		if source.metadata == nil {
			return fmt.Sprintf("profile `%s` renders a source with no canonical metadata", profile.id), true
		}
		rendered, reason, failed := renderHarnessAdapter(profile, adapter, source, models.rendered)
		if failed {
			return reason, true
		}
		path := strings.ReplaceAll(adapter.path, "{name}", source.metadata.name)
		if reason, failed := harnessAddFile(desired, path, rendered); failed {
			return reason, true
		}
	}
	catalog := harnessCatalogJSON(profile.id, sources)
	if reason, failed := harnessAddFile(desired, root+"/catalog.json", catalog); failed {
		return reason, true
	}
	provenance := harnessProvenanceJSON(profile.id, sources, models.recorded)
	if reason, failed := harnessAddFile(desired, root+"/provenance.json", provenance); failed {
		return reason, true
	}
	return "", false
}

// harnessRenderField is one native field value: a scalar, a member list, a
// map of entries, or an ordered sequence.
type harnessRenderField struct {
	scalar   *string
	members  []string
	isMember bool
	entries  map[string]harnessEntryValue
	isEntry  bool
	sequence []string
	isSeq    bool
	// binding marks a model or effort of a machine-local family, written so that YAML reads back the same text.
	binding bool
}

type harnessEntryValue struct {
	scalar *string
	nested map[string]string
}

func renderHarnessAdapter(profile *harnessProfile, adapter *harnessAdapter, source *harnessSource, resolved map[string]string) (string, string, bool) {
	metadata := source.metadata
	fields, reason, failed := harnessDirectFields(adapter, metadata)
	if failed {
		return "", reason, true
	}
	// bound names the fields the override file filled. The profile's absent list does not reach them.
	bound, reason, failed := harnessAddTierFields(fields, profile, adapter, source, resolved)
	if failed {
		return "", reason, true
	}
	// A list names only the agents this profile renders.
	dispatches := harnessRenderedDispatches(profile, metadata.dispatches)
	absentMembers, reason, failed := harnessApplyTranslations(fields, adapter, metadata, len(dispatches))
	if failed {
		return "", reason, true
	}
	if reason, failed := harnessAddAdapterDispatches(fields, adapter, metadata, dispatches); failed {
		return "", reason, true
	}
	if reason, failed := harnessRemoveAbsentMembers(fields, absentMembers); failed {
		return "", reason, true
	}
	if reason, failed := refuseHarnessUnscopedDispatch(profile, adapter, source, fields); failed {
		return "", reason, true
	}
	for _, field := range adapter.absent {
		if _, present := fields[field]; present && !bound[field] {
			return "", fmt.Sprintf("canonical source `%s` requires an absent adapter field", source.path), true
		}
	}
	return harnessRenderRoute(fields, adapter, source.path)
}

// harnessDirectFields renders the identity, fixed and list fields, each in
// sorted field order. A refusal returns the fields so far, never nil.
func harnessDirectFields(adapter *harnessAdapter, metadata *harnessMetadata) (map[string]*harnessRenderField, string, bool) {
	fields := map[string]*harnessRenderField{}
	for _, field := range sortedHarnessMapKeys(adapter.identity) {
		value := metadata.description
		if adapter.identity[field] == keyName {
			value = metadata.name
		}
		// Identity keys are unique and fields starts empty, so this add cannot fail.
		_, _ = harnessAddScalar(fields, field, value)
	}
	for _, field := range sortedHarnessMapKeys(adapter.fixed) {
		if reason, failed := harnessAddScalar(fields, field, adapter.fixed[field]); failed {
			return fields, reason, true
		}
	}
	for _, field := range sortedHarnessMapKeys(adapter.lists) {
		values := metadata.lists[adapter.lists[field]]
		if len(values) == 0 {
			continue
		}
		if reason, failed := harnessAddField(fields, field, &harnessRenderField{sequence: append([]string(nil), values...), isSeq: true}); failed {
			return fields, reason, true
		}
	}
	return fields, "", false
}

// harnessAddTierFields writes the model and effort fields, and returns which
// of them the machine-local binding filled.
func harnessAddTierFields(fields map[string]*harnessRenderField, profile *harnessProfile, adapter *harnessAdapter, source *harnessSource, resolved map[string]string) (map[string]bool, string, bool) {
	bound := map[string]bool{}
	if adapter.tierFields == nil {
		return bound, "", false
	}
	model, effort, local := harnessTierPair(profile, adapter, source, resolved)
	for _, written := range []struct {
		field string
		value *string
	}{{adapter.tierFields.model, model}, {adapter.tierFields.effort, effort}} {
		if written.value == nil {
			continue
		}
		kept := *written.value
		if reason, failed := harnessAddField(fields, written.field, &harnessRenderField{scalar: &kept, binding: profile.machineLocal}); failed {
			return nil, reason, true
		}
		bound[written.field] = local
	}
	return bound, "", false
}

// harnessTierPair picks the model and effort to write, and reports whether
// they come from the machine-local binding: an agent's local binding wins,
// else the committed pair applies. An effort suffix folds the effort into
// the model.
func harnessTierPair(profile *harnessProfile, adapter *harnessAdapter, source *harnessSource, resolved map[string]string) (*string, *string, bool) {
	var model, effort *string
	local := false
	if source.kind == sourceAgent {
		if binding, found := harnessLocalBinding(profile, source.metadata); found {
			local, model, effort = true, &binding.Model, binding.Effort
		}
	}
	if !local {
		model, effort = harnessCommittedPair(profile, adapter, source.metadata, resolved)
	}
	if suffix := adapter.tierFields.effortSuffix; suffix != "" && model != nil && effort != nil {
		joined := *model + suffix + *effort
		model, effort = &joined, nil
	}
	return model, effort, local
}

// harnessApplyTranslations writes each capability translation that applies,
// and gathers the members the others remove, by field.
func harnessApplyTranslations(fields map[string]*harnessRenderField, adapter *harnessAdapter, metadata *harnessMetadata, dispatchCount int) (map[string]map[string]bool, string, bool) {
	absentMembers := map[string]map[string]bool{}
	for _, translation := range adapter.translations {
		if !harnessTranslationApplies(&translation, metadata, dispatchCount) {
			continue
		}
		if len(translation.absentMembers) == 0 {
			if reason, failed := harnessAddTranslation(fields, &translation); failed {
				return nil, reason, true
			}
			continue
		}
		held := absentMembers[translation.field]
		if held == nil {
			held = map[string]bool{}
			absentMembers[translation.field] = held
		}
		for _, member := range translation.absentMembers {
			held[member] = true
		}
	}
	return absentMembers, "", false
}

// harnessTranslationApplies reports whether a translation's condition holds
// for this agent.
func harnessTranslationApplies(translation *harnessTranslation, metadata *harnessMetadata, dispatchCount int) bool {
	switch translation.when {
	case whenAlways:
		return true
	case whenNoDispatches:
		return dispatchCount == 0
	}
	if translation.capability == nil {
		return false
	}
	held := map[string]map[string]bool{
		"requires":   metadata.grants,
		"denies":     metadata.denials,
		"constrains": metadata.constraints,
	}[translation.when]
	return held[*translation.capability]
}

// harnessAddAdapterDispatches writes the dispatch field. An allow map that
// loses every name still denies every agent, unless a translation already
// wrote the field.
func harnessAddAdapterDispatches(fields map[string]*harnessRenderField, adapter *harnessAdapter, metadata *harnessMetadata, dispatches []string) (string, bool) {
	if adapter.dispatches == nil {
		return "", false
	}
	if len(dispatches) == 0 && !harnessDeniesAll(fields, adapter.dispatches, metadata) {
		return "", false
	}
	return harnessAddDispatches(fields, adapter.dispatches, dispatches)
}

// harnessDeniesAll reports whether an allow map must still deny every agent.
func harnessDeniesAll(fields map[string]*harnessRenderField, dispatches *harnessDispatches, metadata *harnessMetadata) bool {
	return len(metadata.dispatches) != 0 && dispatches.format == harnessAllowMap && !harnessDispatchFieldHeld(fields, dispatches.field)
}

// harnessRemoveAbsentMembers removes the gathered members from their member
// fields; a field no translation declared refuses.
func harnessRemoveAbsentMembers(fields map[string]*harnessRenderField, absentMembers map[string]map[string]bool) (string, bool) {
	for _, field := range sortedHarnessKeys(absentMembers) {
		entry, present := fields[field]
		if !present || !entry.isMember {
			return fmt.Sprintf("adapter output cannot remove members from undeclared field `%s`", field), true
		}
		kept := entry.members[:0]
		for _, member := range entry.members {
			if !absentMembers[field][member] {
				kept = append(kept, member)
			}
		}
		entry.members = kept
	}
	return "", false
}

// harnessRenderRoute renders the fields in the adapter's format, the route
// written as the body or as its route field.
func harnessRenderRoute(fields map[string]*harnessRenderField, adapter *harnessAdapter, path string) (string, string, bool) {
	route, reason, failed := harnessRoute(adapter.route, path)
	if failed {
		return "", reason, true
	}
	if adapter.format == formatFrontMatter {
		return renderHarnessFrontMatter(fields, route)
	}
	if reason, failed := harnessAddScalar(fields, adapter.routeField, route); failed {
		return "", reason, true
	}
	return renderHarnessTOML(fields)
}

// harnessCommittedPair is the model and effort the configuration gives an agent's tier, or neither.
func harnessCommittedPair(profile *harnessProfile, adapter *harnessAdapter, metadata *harnessMetadata, resolved map[string]string) (*string, *string) {
	tier := harnessEffectiveTier(profile.overlay, metadata)
	mapping, declared := profile.tiers[tier]
	if !declared || metadata.tier == nil && tier == "" {
		return nil, nil
	}
	// A mapping pins both or neither, so an unpinned one is the explicitly
	// empty mapping, which renders only the profile's empty-tier values. A
	// resolving mapping pins the model this run resolved for its tier.
	pinned := mapping.model
	if pinned == nil && mapping.modelResolve != nil {
		if model, found := resolved[tier]; found {
			pinned = &model
		}
	}
	if pinned != nil && mapping.effort != nil {
		return pinned, mapping.effort
	}
	if adapter.emptyTier != nil {
		return adapter.emptyTier.model, adapter.emptyTier.effort
	}
	return nil, nil
}

func sortedHarnessKeys(values map[string]map[string]bool) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

func harnessAddScalar(fields map[string]*harnessRenderField, field, value string) (string, bool) {
	kept := value
	return harnessAddField(fields, field, &harnessRenderField{scalar: &kept})
}

// harnessAddField places one whole native field, refusing a second writer
// of the same field.
func harnessAddField(fields map[string]*harnessRenderField, field string, value *harnessRenderField) (string, bool) {
	if _, present := fields[field]; present {
		return fmt.Sprintf("adapter output repeats field `%s`", field), true
	}
	fields[field] = value
	return "", false
}

func harnessAddTranslation(fields map[string]*harnessRenderField, translation *harnessTranslation) (string, bool) {
	fail := func(reason string) (string, bool) { return reason, true }
	if len(translation.absentMembers) != 0 {
		return fail(fmt.Sprintf("adapter output cannot add absent members at `%s`", translation.field))
	}
	if len(translation.members) != 0 {
		entry, present := fields[translation.field]
		if !present {
			fields[translation.field] = &harnessRenderField{members: append([]string(nil), translation.members...), isMember: true}
			return "", false
		}
		if !entry.isMember {
			return fail(fmt.Sprintf("adapter output conflicts at `%s`", translation.field))
		}
		entry.members = append(entry.members, translation.members...)
		return "", false
	}
	entry, present := fields[translation.field]
	if !present {
		fields[translation.field] = &harnessRenderField{entries: harnessScalarEntries(translation.entries), isEntry: true}
		return "", false
	}
	if !entry.isEntry {
		return fail(fmt.Sprintf("adapter output conflicts at `%s`", translation.field))
	}
	maps.Copy(entry.entries, harnessScalarEntries(translation.entries))
	return "", false
}

func harnessScalarEntries(entries map[string]string) map[string]harnessEntryValue {
	decoded := make(map[string]harnessEntryValue, len(entries))
	for name, value := range entries {
		kept := value
		decoded[name] = harnessEntryValue{scalar: &kept}
	}
	return decoded
}

// A member-template dispatch format `<P>({names})` declares `<P>` as the
// profile's spawn tool. A rendered agent whose dispatch field still holds a
// bare `<P>` may spawn any agent, whether or not it also carries a scoped
// list, so it is refused before anything is written. An allow map, or a
// template without that exact suffix, declares no spawn tool.
func refuseHarnessUnscopedDispatch(profile *harnessProfile, adapter *harnessAdapter, source *harnessSource, fields map[string]*harnessRenderField) (string, bool) {
	if adapter.dispatches == nil {
		return "", false
	}
	tool, found := strings.CutSuffix(adapter.dispatches.format, "("+harnessNamesPlaceholder+")")
	if !found {
		return "", false
	}
	if entry, present := fields[adapter.dispatches.field]; present && entry.isMember {
		if slices.Contains(entry.members, tool) {
			return fmt.Sprintf("harness-dispatch-unscoped: profile `%s` renders an unscoped `%s` for canonical agent `%s`",
				profile.id, tool, source.path), true
		}
	}
	return "", false
}

// Render a canonical dispatch list into its declared native field.
//
// A member template adds one member to a member list, after whatever the
// translations placed there. An allow map denies every agent and then allows
// each named one, either as the whole field or as one key of a map field.
func harnessAddDispatches(fields map[string]*harnessRenderField, dispatches *harnessDispatches, names []string) (string, bool) {
	fail := func(reason string) (string, bool) { return reason, true }
	if dispatches.format != harnessAllowMap {
		member := strings.ReplaceAll(dispatches.format, harnessNamesPlaceholder, strings.Join(names, ", "))
		entry, present := fields[dispatches.field]
		if !present {
			fields[dispatches.field] = &harnessRenderField{members: []string{}, isMember: true}
			entry = fields[dispatches.field]
		}
		if !entry.isMember {
			return fail(fmt.Sprintf("adapter output conflicts at `%s`", dispatches.field))
		}
		entry.members = append(entry.members, member)
		return "", false
	}
	allowed := map[string]string{"*": "deny"}
	for _, name := range names {
		allowed[name] = "allow"
	}
	parent, key, found := strings.Cut(dispatches.field, ".")
	if !found {
		return harnessAddField(fields, dispatches.field, &harnessRenderField{entries: harnessScalarEntries(allowed), isEntry: true})
	}
	entry, present := fields[parent]
	if !present {
		fields[parent] = &harnessRenderField{entries: map[string]harnessEntryValue{}, isEntry: true}
		entry = fields[parent]
	}
	if !entry.isEntry {
		return fail(fmt.Sprintf("adapter output conflicts at `%s`", dispatches.field))
	}
	if _, present := entry.entries[key]; present {
		return fail(fmt.Sprintf("adapter output conflicts at `%s`", dispatches.field))
	}
	entry.entries[key] = harnessEntryValue{nested: allowed}
	return "", false
}

func harnessAddFile(desired map[string]string, path, contents string) (string, bool) {
	clean, ok := normalHarnessPath(path)
	if !ok {
		return fmt.Sprintf("generated adapter path `%s` is invalid", path), true
	}
	if _, present := desired[clean]; present {
		return fmt.Sprintf("generated adapter path `%s` is duplicated", clean), true
	}
	desired[clean] = contents
	return "", false
}

func harnessRoute(template, path string) (string, string, bool) {
	if strings.Count(template, "{path}") != 1 {
		return "", "adapter route does not declare exactly one `{path}` placeholder", true
	}
	return strings.ReplaceAll(template, "{path}", path), "", false
}
