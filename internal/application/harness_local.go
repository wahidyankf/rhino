// Machine-local adapter families: the declared override file, requirement gaps, and the split between what is
// committed and what each machine generates. Everything here applies only when a repository declares
// the harness `machine-local` group.

package application

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/wahidyankf/rhino/internal/application/config"
	"github.com/wahidyankf/rhino/internal/domain"
)

// harnessLocalFiles names the declared override file and its tracked example, both at the repository root.
type harnessLocalFiles struct {
	file    string
	example string
}

// harnessGap names the first requirement of one canonical agent that a profile declares unsupported, or nothing.
func harnessGap(profile *harnessProfile, source *harnessSource) string {
	if profile.unsupported == nil || source.kind != sourceAgent || source.metadata == nil {
		return ""
	}
	for _, axis := range []struct {
		name        string
		unsupported []string
		needed      map[string]bool
	}{
		{"grant", profile.unsupported.grants, source.metadata.grants},
		{"denial", profile.unsupported.denials, source.metadata.denials},
		{"constraint", profile.unsupported.constraints, source.metadata.constraints},
	} {
		for _, item := range axis.unsupported {
			if axis.needed[item] {
				return fmt.Sprintf("unsupported %s `%s`", axis.name, item)
			}
		}
	}
	return ""
}

// harnessGapNotes names every agent a profile would render and does not, and every dispatch list that loses such
// an agent, so no capability is dropped in silence.
func harnessGapNotes(profiles []harnessProfile, sources []harnessSource) []string {
	var notes []string
	for i := range profiles {
		profile := &profiles[i]
		if profile.agentAdapter == nil {
			continue
		}
		for _, source := range harnessChosenSources(profile, sources) {
			if gap := harnessGap(profile, &source); gap != "" {
				notes = append(notes, fmt.Sprintf("profile `%s` does not render agent `%s`: it needs %s",
					profile.id, harnessSourceAgentName(&source), gap))
			}
		}
		notes = append(notes, harnessDroppedDispatchNotes(profile, sources)...)
	}
	return notes
}

// harnessUnrenderedAgents names the canonical agents a profile does not render.
func harnessUnrenderedAgents(profile *harnessProfile, sources []harnessSource) map[string]bool {
	rendered := map[string]bool{}
	for _, source := range harnessSelectedSources(profile, sources) {
		rendered[harnessSourceAgentName(&source)] = true
	}
	unrendered := map[string]bool{}
	for i := range sources {
		if name := harnessSourceAgentName(&sources[i]); name != "" && !rendered[name] {
			unrendered[name] = true
		}
	}
	return unrendered
}

// harnessRenderedDispatches is a dispatch list without the agents the profile does not render.
func harnessRenderedDispatches(profile *harnessProfile, names []string) []string {
	var rendered []string
	for _, name := range names {
		if !profile.unrendered[name] {
			rendered = append(rendered, name)
		}
	}
	return rendered
}

// harnessDroppedDispatchNotes names every dispatch a profile's lists leave out.
func harnessDroppedDispatchNotes(profile *harnessProfile, sources []harnessSource) []string {
	if profile.agentAdapter.dispatches == nil {
		return nil
	}
	unrendered := harnessUnrenderedAgents(profile, sources)
	var notes []string
	for _, source := range harnessSelectedSources(profile, sources) {
		if source.kind != sourceAgent || source.metadata == nil {
			continue
		}
		for _, name := range source.metadata.dispatches {
			if unrendered[name] {
				notes = append(notes, fmt.Sprintf("profile `%s` renders agent `%s` without its dispatch of `%s`, which the profile does not render",
					profile.id, source.metadata.name, name))
			}
		}
	}
	return notes
}

// harnessDispatchFieldHeld reports whether something already wrote the field, or the map key, a dispatch list uses.
func harnessDispatchFieldHeld(fields map[string]*harnessRenderField, field string) bool {
	parent, key, nested := strings.Cut(field, ".")
	entry, present := fields[parent]
	if !present || !nested {
		return present
	}
	_, present = entry.entries[key]
	return present
}

// harnessContextFiles reads the declared context file names, and records every declared machine-local file on the
// configuration so that the marker scan never opens one. It returns the file and then its example.
func harnessContextFiles(document *config.Document, decoded *harnessConfig) (string, string, error) {
	file, example, declared, err := document.LocalContextFiles()
	if err != nil {
		return "", "", err
	}
	if decoded.localFiles != nil {
		decoded.unscanned = append(decoded.unscanned, decoded.localFiles.file)
	}
	if declared {
		decoded.unscanned = append(decoded.unscanned, file)
	}
	return file, example, nil
}

// harnessDeclaredTierNames lists the tiers the repository declares: every tier a profile maps and every tier a
// canonical agent names.
func harnessDeclaredTierNames(decoded *harnessConfig, sources []harnessSource) map[string]bool {
	declared := map[string]bool{}
	for _, profile := range decoded.profiles {
		for tier := range profile.tiers {
			declared[tier] = true
		}
	}
	for i := range sources {
		if tier := harnessSourceAgentTier(&sources[i]); tier != "" {
			declared[tier] = true
		}
	}
	return declared
}

// checkHarnessOverlay judges a decoded override file against the repository: its tiers, profiles, agents, and
// efforts. It returns the first problem as `<key path>: <reason>`, naming keys and never values.
func checkHarnessOverlay(decoded *harnessConfig, sources []harnessSource, overlay *config.LocalOverlay) string {
	declared := harnessDeclaredTierNames(decoded, sources)
	for _, tier := range sortedHarnessNames(overlay.Tiers) {
		where := "agent_tiers." + config.OverlayKey(tier)
		if !declared[tier] {
			return where + ": is not a tier this repository declares"
		}
		if reason := checkHarnessBindings(decoded, where, overlay.Tiers[tier]); reason != "" {
			return reason
		}
	}
	return checkHarnessAgentChoices(decoded, sources, overlay, declared)
}

// checkHarnessAgentChoices refuses an agent choice for an agent the
// repository lacks, or naming a tier it does not declare.
func checkHarnessAgentChoices(decoded *harnessConfig, sources []harnessSource, overlay *config.LocalOverlay, declared map[string]bool) string {
	agents := map[string]bool{}
	for i := range sources {
		if name := harnessSourceAgentName(&sources[i]); name != "" {
			agents[name] = true
		}
	}
	for _, name := range sortedHarnessNames(overlay.Agents) {
		where := "agents." + config.OverlayKey(name)
		if !agents[name] {
			return where + ": is not a canonical agent of this repository"
		}
		choice := overlay.Agents[name]
		if choice.Tier != "" && !declared[choice.Tier] {
			return where + ".tier: names no tier this repository declares"
		}
		if reason := checkHarnessBindings(decoded, where, choice.Profiles); reason != "" {
			return reason
		}
	}
	return ""
}

func checkHarnessBindings(decoded *harnessConfig, where string, bindings map[string]config.LocalBinding) string {
	for _, ident := range sortedHarnessNames(bindings) {
		path := where + "." + config.OverlayKey(ident)
		index := slices.IndexFunc(decoded.profiles, func(profile harnessProfile) bool { return profile.id == ident })
		if index < 0 {
			return path + ": is not a harness profile of this repository"
		}
		adapter := decoded.profiles[index].agentAdapter
		if adapter == nil || adapter.tierFields == nil {
			return path + ": the profile declares no tier fields to hold a model"
		}
		if reason := harnessEffortReason(adapter, bindings[ident].Effort); reason != "" {
			return path + ".effort: " + reason
		}
	}
	return ""
}

// harnessEffortReason refuses a bound effort the profile cannot carry or
// does not list.
func harnessEffortReason(adapter *harnessAdapter, effort *string) string {
	switch {
	case effort == nil:
		return ""
	case harnessLacksEffortField(adapter.tierFields):
		return "the profile has no effort field"
	case adapter.effortValues != nil && !containsHarnessString(adapter.effortValues, *effort):
		return "is not one of the effort values the profile declares"
	}
	return ""
}

func sortedHarnessNames[V any](items map[string]V) []string {
	names := make([]string, 0, len(items))
	for name := range items {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// harnessEffectiveTier is the tier an agent runs at on this machine: the local choice, else its own.
func harnessEffectiveTier(overlay *config.LocalOverlay, metadata *harnessMetadata) string {
	if overlay != nil {
		if tier := overlay.Agents[metadata.name].Tier; tier != "" {
			return tier
		}
	}
	if metadata.tier == nil {
		return ""
	}
	return *metadata.tier
}

// harnessLocalBinding is the local pair of one agent in one profile: the agent's own entry first, then its tier's.
func harnessLocalBinding(profile *harnessProfile, metadata *harnessMetadata) (config.LocalBinding, bool) {
	if profile.overlay == nil {
		return config.LocalBinding{}, false
	}
	if binding, ok := profile.overlay.Agents[metadata.name].Profiles[profile.id]; ok {
		return binding, true
	}
	binding, ok := profile.overlay.Tiers[harnessEffectiveTier(profile.overlay, metadata)][profile.id]
	return binding, ok
}

// harnessOverriddenTiers names the resolving tiers of one profile that no committed value is needed for: a tier the
// override file binds for the profile, and a tier every one of whose agents holds its own local pair.
func harnessOverriddenTiers(profile *harnessProfile, sources []harnessSource) map[string]bool {
	overridden := map[string]bool{}
	if profile.overlay == nil || profile.agentAdapter == nil {
		return overridden
	}
	used, needed := harnessTierUse(profile, sources)
	for tier := range profile.tiers {
		_, bound := profile.overlay.Tiers[tier][profile.id]
		if !needed[tier] && (used[tier] || bound) {
			overridden[tier] = true
		}
	}
	return overridden
}

// harnessTierUse gathers the tiers the profile's agents use, and those some
// agent still needs the committed binding for.
func harnessTierUse(profile *harnessProfile, sources []harnessSource) (map[string]bool, map[string]bool) {
	used, needed := map[string]bool{}, map[string]bool{}
	for _, source := range harnessSelectedSources(profile, sources) {
		if source.kind != sourceAgent || source.metadata == nil {
			continue
		}
		tier := harnessEffectiveTier(profile.overlay, source.metadata)
		used[tier] = true
		if _, local := harnessLocalBinding(profile, source.metadata); !local {
			needed[tier] = true
		}
	}
	return used, needed
}

// harnessUnusedBindingNotes names every per-agent binding that reaches no adapter, because its profile does not
// render that agent.
func harnessUnusedBindingNotes(decoded *harnessConfig, sources []harnessSource, overlay *config.LocalOverlay) []string {
	var notes []string
	for _, name := range sortedHarnessNames(overlay.Agents) {
		for i := range decoded.profiles {
			profile := &decoded.profiles[i]
			if _, bound := overlay.Agents[name].Profiles[profile.id]; !bound {
				continue
			}
			rendered := false
			for _, source := range harnessSelectedSources(profile, sources) {
				if harnessSourceAgentName(&source) == name {
					rendered = true
				}
			}
			if !rendered {
				notes = append(notes, fmt.Sprintf("profile `%s` does not render agent `%s`, so its local binding has no effect",
					profile.id, name))
			}
		}
	}
	return notes
}

// loadHarnessOverlay reads, decodes, and judges the override file. A missing file is no override. The outcome is
// set when the run must refuse, which happens before anything is written.
func loadHarnessOverlay(decoded *harnessConfig, tree Tree, sources []harnessSource, format Format) (*config.LocalOverlay, *Outcome) {
	name := decoded.localFiles.file
	refuse := func(code domain.ErrorCode, message string) (*config.LocalOverlay, *Outcome) {
		outcome := RefuseWith(format, code, "[harness-adapters] "+message)
		return nil, &outcome
	}
	data, readable, err := readDeclaredLocalFile(tree, name, true)
	switch {
	case !readable:
		return refuse(domain.RepositoryUnusable, "this tree has no machine-local file boundary")
	case errors.Is(err, ErrLocalFileMissing):
		return nil, nil
	case err != nil:
		return refuse(domain.FileUnreadable, name+": "+localFileReason(err))
	}
	overlay, err := config.DecodeLocalOverlay(name, data)
	if err != nil {
		return refuse(domain.ConfigUnusable, err.Error())
	}
	if reason := checkHarnessOverlay(decoded, sources, overlay); reason != "" {
		return refuse(domain.ConfigUnusable, name+": "+reason)
	}
	return overlay, nil
}

// harnessExampleFindings checks the tracked examples: the override example against its schema and this
// repository, and the context example, when context declares one, against its schema.
func harnessExampleFindings(decoded *harnessConfig, tree Tree, sources []harnessSource, contextExample string) ([]string, error) {
	checker := &harnessExampleCheck{tree: tree, findings: nil}
	name := decoded.localFiles.example
	if err := checker.check(name, func(data []byte) string {
		overlay, err := config.DecodeLocalOverlay(name, data)
		if err != nil {
			return strings.TrimPrefix(err.Error(), name+": ")
		}
		return checkHarnessOverlay(decoded, sources, overlay)
	}); err != nil {
		return nil, err
	}
	if contextExample == "" {
		return checker.findings, nil
	}
	if err := checker.check(contextExample, func(data []byte) string {
		if _, err := config.DecodeLocalContext(contextExample, data); err != nil {
			return strings.TrimPrefix(err.Error(), contextExample+": ")
		}
		return ""
	}); err != nil {
		return nil, err
	}
	return checker.findings, nil
}

// harnessExampleCheck gathers the findings about committed example files.
type harnessExampleCheck struct {
	tree     Tree
	findings []string
}

// check reads one example file and validates it; a missing or invalid one is
// a finding, and a tree that cannot hold machine-local files refuses.
func (checker *harnessExampleCheck) check(name string, validate func([]byte) string) error {
	data, readable, err := readDeclaredLocalFile(checker.tree, name, false)
	switch {
	case !readable:
		return errThisTreeHasNoMachine
	case errors.Is(err, ErrLocalFileMissing):
		checker.findings = append(checker.findings, name+": missing-example")
	case err != nil:
		checker.findings = append(checker.findings, name+": invalid-example: "+localFileReason(err))
	default:
		if reason := validate(data); reason != "" {
			checker.findings = append(checker.findings, name+": invalid-example: "+reason)
		}
	}
	return nil
}

// trackedNameTree answers which paths Git tracks, the one name query validation needs.
type trackedNameTree interface {
	TrackedFiles() ([]string, error)
}

// harnessFold is a path without its letter case. A case-insensitive disk, the macOS and Windows default, holds one
// file under every such spelling, so everything that protects a file compares paths this way, on every disk.
func harnessFold(path string) string {
	return strings.ToLower(strings.ToUpper(path))
}

// harnessFolded is the set of the given paths without their letter case.
func harnessFolded(paths []string) map[string]bool {
	folded := make(map[string]bool, len(paths))
	for _, path := range paths {
		folded[harnessFold(path)] = true
	}
	return folded
}

// machineLocalPaths is every path an agent adapter family owns. Each machine generates them, and none is committed.
type machineLocalPaths struct {
	roots    []string
	files    map[string]bool
	patterns [][2]string // the text before and after `{name}` of each per-agent exact pattern
}

func harnessMachineLocalPaths(decoded *harnessConfig) machineLocalPaths {
	paths := machineLocalPaths{files: map[string]bool{}}
	for _, profile := range decoded.profiles {
		if profile.agentAdapter == nil {
			continue
		}
		// The plan has already refused a pattern with no usable root.
		pattern := profile.agentAdapter.path
		root, _ := harnessAdapterRoot(pattern)
		if !isExactHarnessAgentPattern(pattern) {
			paths.roots = append(paths.roots, root)
			continue
		}
		head, tail, _ := strings.Cut(pattern, "{name}")
		paths.patterns = append(paths.patterns, [2]string{head, tail})
		paths.files[harnessFold(root+"/catalog.json")] = true
		paths.files[harnessFold(root+"/provenance.json")] = true
	}
	return paths
}

// agentFile reports whether path has the shape of a per-agent exact adapter.
func (m machineLocalPaths) agentFile(path string) bool {
	for _, pattern := range m.patterns {
		name, found := strings.CutPrefix(harnessFold(path), harnessFold(pattern[0]))
		if !found {
			continue
		}
		name, found = strings.CutSuffix(name, harnessFold(pattern[1]))
		if found && name != "" && !strings.Contains(name, "/") {
			return true
		}
	}
	return false
}

// holds reports whether path, in any letter case, is machine-local.
func (m machineLocalPaths) holds(path string) bool {
	return m.inFolder(path) || m.files[harnessFold(path)] || m.agentFile(path)
}

// inFolder reports whether path, in any letter case, lies in a folder that a machine-local family owns.
func (m machineLocalPaths) inFolder(path string) bool {
	for _, root := range m.roots {
		if underHarnessRoot(harnessFold(path), harnessFold(root)) {
			return true
		}
	}
	return false
}

// harnessTrackedFindings reports every machine-local adapter or declared local file that Git tracks.
func harnessTrackedFindings(decoded *harnessConfig, tree Tree, contextFile string) ([]string, error) {
	names, ok := tree.(trackedNameTree)
	if !ok {
		return nil, errThisTreeCannotSayWhich
	}
	tracked, err := names.TrackedFiles()
	if err != nil {
		return nil, err
	}
	local := harnessMachineLocalPaths(decoded)
	var findings []string
	for _, path := range tracked {
		switch {
		case strings.EqualFold(path, decoded.localFiles.file) || strings.EqualFold(path, contextFile):
			findings = append(findings, path+": tracked-local-file")
		case local.holds(path):
			findings = append(findings, path+": tracked-adapter")
		}
	}
	return findings, nil
}

// harnessCommittedPlan is the part of a plan that validation compares: the families that are committed.
func harnessCommittedPlan(decoded *harnessConfig, plan *harnessPlanResult) *harnessPlanResult {
	local := harnessMachineLocalPaths(decoded)
	committed := &harnessPlanResult{desired: map[string]string{}, warnings: plan.warnings}
	for path, contents := range plan.desired {
		if !local.holds(path) {
			committed.desired[path] = contents
		}
	}
	for _, root := range plan.transaction.Roots {
		if !local.holds(root) {
			committed.transaction.Roots = append(committed.transaction.Roots, root)
		}
	}
	return committed
}

// harnessRecordedAdapters is every machine-local path an earlier generation recorded, spelled as recorded: the
// adapters each family's catalog lists, and the catalog and provenance files that read as RHINO's own. RHINO
// overwrites or removes no other existing file.
func harnessRecordedAdapters(decoded *harnessConfig, tree Tree) map[string]bool {
	recorded := map[string]bool{}
	for _, profile := range decoded.profiles {
		if profile.agentAdapter == nil {
			continue
		}
		pattern := profile.agentAdapter.path
		root, _ := harnessAdapterRoot(pattern)
		for _, file := range []string{root + "/catalog.json", root + "/provenance.json"} {
			sources, ok := harnessReadRecord(tree, file)
			if !ok {
				continue
			}
			recorded[file] = true
			if strings.HasSuffix(file, "/catalog.json") {
				harnessRecordAgents(recorded, pattern, sources)
			}
		}
	}
	return recorded
}

// harnessCatalogRecord is the part of a generated catalog or provenance
// record that names its sources.
type harnessCatalogRecord struct {
	SchemaVersion int                    `json:"schemaVersion"`
	Sources       []harnessCatalogSource `json:"sources"`
}

// harnessCatalogSource is one source a generated record names.
type harnessCatalogSource struct {
	ID string `json:"id"`
}

// harnessReadRecord reads a generated record's sources; a record that is
// missing, malformed or of another schema is not one.
func harnessReadRecord(tree Tree, file string) ([]harnessCatalogSource, bool) {
	text, readErr := tree.Read(file)
	if readErr != nil {
		return nil, false
	}
	var catalog harnessCatalogRecord
	if json.Unmarshal([]byte(text), &catalog) != nil || catalog.SchemaVersion != 1 || catalog.Sources == nil {
		return nil, false
	}
	return catalog.Sources, true
}

// harnessRecordAgents records the adapter path of each agent a catalog
// names by a plain name.
func harnessRecordAgents(recorded map[string]bool, pattern string, sources []harnessCatalogSource) {
	for _, source := range sources {
		name, agent := strings.CutPrefix(source.ID, "agent/")
		if !agent || name == "" || name == "." || name == ".." || strings.Contains(name, "/") {
			continue
		}
		recorded[strings.ReplaceAll(pattern, "{name}", name)] = true
	}
}

// harnessRecordKey is a path as a record matches it: the folder in any letter case, and the file name as spelled. A
// folder that already existed in another case still holds what RHINO wrote there. A file name in another case is not
// the file RHINO wrote.
func harnessRecordKey(path string) string {
	name := path[strings.LastIndex(path, "/")+1:]
	return harnessFold(strings.TrimSuffix(path, name)) + name
}

func harnessRecordKeys[V any](paths map[string]V) map[string]bool {
	keys := make(map[string]bool, len(paths))
	for path := range paths {
		keys[harnessRecordKey(path)] = true
	}
	return keys
}

// harnessStaleAdapters names the recorded adapters this plan no longer holds and the disk still has.
func harnessStaleAdapters(tree Tree, plan *harnessPlanResult, recorded map[string]bool) []string {
	listed := map[string]bool{}
	for _, path := range tree.Files() {
		listed[harnessRecordKey(path)] = true
	}
	planned := harnessRecordKeys(plan.desired)
	stale := map[string]bool{}
	for path := range recorded {
		if key := harnessRecordKey(path); planned[key] || !listed[key] {
			continue
		}
		// The disk must also find a file under the recorded spelling: on a case-sensitive disk, a folder spelled
		// otherwise is another folder.
		if _, readErr := tree.Read(path); readErr != nil && readErr.Kind == ReadMissing {
			continue
		}
		stale[path] = true
	}
	return sortedHarnessNames(stale)
}

// harnessScopedTransaction narrows a planned transaction for a repository with machine-local families. A file or a
// committed family that already holds the planned bytes is not rewritten. A machine-local family is written file by
// file and never replaced as a folder, so a file RHINO did not generate stays; an agent adapter the plan no longer
// holds is removed only when the family's catalog records it. With localOnly set only machine-local paths are written.
func harnessScopedTransaction(decoded *harnessConfig, tree Tree, plan *harnessPlanResult, recorded map[string]bool, localOnly bool) AdapterTransaction {
	local := harnessMachineLocalPaths(decoded)
	changed := map[string]bool{}
	for _, difference := range harnessDifferences(tree, plan) {
		path, _, _ := strings.Cut(difference, ": ")
		changed[path] = true
	}
	scoped := AdapterTransaction{Removals: harnessStaleAdapters(tree, plan, recorded)}
	if !localOnly {
		scoped.Roots = harnessChangedRoots(plan.transaction.Roots, local, changed)
	}
	// A removal that differs from a planned path only in letter case may be the same file, so that path is written
	// again after the removal.
	removed := harnessFolded(scoped.Removals)
	for _, desired := range plan.transaction.Files {
		if harnessUnderRoots(desired.Path, scoped.Roots) {
			scoped.Files = append(scoped.Files, desired)
			continue
		}
		rewritten := changed[desired.Path] || removed[harnessFold(desired.Path)]
		if rewritten && (!localOnly || local.holds(desired.Path)) {
			scoped.ExactPaths = append(scoped.ExactPaths, desired.Path)
			scoped.Files = append(scoped.Files, desired)
		}
	}
	return scoped
}

// harnessChangedRoots names the committed adapter roots that hold a changed
// path.
func harnessChangedRoots(roots []string, local machineLocalPaths, changed map[string]bool) []string {
	var scoped []string
	for _, root := range roots {
		if !local.holds(root) && harnessAnyUnder(changed, root) {
			scoped = append(scoped, root)
		}
	}
	return scoped
}

// harnessAnyUnder reports whether any of the paths sits under the root.
func harnessAnyUnder(paths map[string]bool, root string) bool {
	for path := range paths {
		if underHarnessRoot(path, root) {
			return true
		}
	}
	return false
}

// harnessUnrecordedRefusal refuses a run that would overwrite a machine-local file no earlier generation recorded.
// The outcome is set when the run must refuse, which happens before anything is written.
func harnessUnrecordedRefusal(decoded *harnessConfig, tree Tree, transaction AdapterTransaction, recorded map[string]bool, format Format) *Outcome {
	local := harnessMachineLocalPaths(decoded)
	owned := harnessRecordKeys(recorded)
	present := map[string][]string{}
	for _, path := range tree.Files() {
		present[harnessFold(path)] = append(present[harnessFold(path)], path)
	}
	held := map[string]bool{}
	for _, file := range transaction.Files {
		if !local.holds(file.Path) {
			continue
		}
		for _, path := range present[harnessFold(file.Path)] {
			if !owned[harnessRecordKey(path)] {
				held[path] = true
			}
		}
	}
	if len(held) == 0 {
		return nil
	}
	outcome := harnessRefused(format, fmt.Sprintf(
		"generation would overwrite files that differ from its adapters, and no earlier generation recorded `%s`: move or delete them, then run this again",
		strings.Join(sortedHarnessNames(held), "`, `")))
	return &outcome
}

// harnessLeftNotes names every file in a machine-local family folder that RHINO neither generates nor removes.
func harnessLeftNotes(decoded *harnessConfig, tree Tree, plan *harnessPlanResult, removals []string) []string {
	local := harnessMachineLocalPaths(decoded)
	claimed := harnessFolded(removals)
	for path := range plan.desired {
		claimed[harnessFold(path)] = true
	}
	var notes []string
	for _, path := range tree.Files() {
		if !claimed[harnessFold(path)] && local.inFolder(path) {
			notes = append(notes, fmt.Sprintf("left `%s` in place: RHINO did not generate it", path))
		}
	}
	return notes
}

// harnessTrackedRefusal refuses a --local run that would write or remove a path Git tracks, or that cannot ask. The
// outcome is set when the run must refuse, which happens before anything is written.
func harnessTrackedRefusal(tree Tree, transaction AdapterTransaction, format Format) *Outcome {
	refuse := func(code domain.ErrorCode, message string) *Outcome {
		outcome := RefuseWith(format, code, "[harness-adapters] "+message)
		return &outcome
	}
	const unknown = "--local cannot tell which files Git tracks: "
	names, ok := tree.(trackedNameTree)
	if !ok {
		return refuse(domain.RepositoryUnusable, unknown+"this tree cannot answer")
	}
	tracked, err := names.TrackedFiles()
	if err != nil {
		return refuse(domain.RepositoryUnusable, unknown+err.Error())
	}
	touched := harnessFolded(transaction.Removals)
	for _, file := range transaction.Files {
		touched[harnessFold(file.Path)] = true
	}
	var held []string
	for _, path := range tracked {
		if touched[harnessFold(path)] {
			held = append(held, path)
		}
	}
	if len(held) == 0 {
		return nil
	}
	return refuse(domain.HarnessRefused, fmt.Sprintf(
		"--local writes no tracked file, and Git tracks `%s`: untrack them with `git rm --cached -- %s`, then run this again",
		strings.Join(held, "`, `"), strings.Join(held, " ")))
}
