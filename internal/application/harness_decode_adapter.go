// Decoding of the harness adapter profiles.

package application

import (
	"fmt"
)

// decodeHarnessProfiles reads the profiles. machineLocal is set when the repository declares the harness `machine-local` group: the keys
// that need machine-local families are known only then, so without the switch each stays an unknown key.
func decodeHarnessProfiles(mapping map[string]any, machineLocal bool) ([]harnessProfile, error) {
	raw, present := mapping["profiles"]
	if !present || raw == nil {
		return nil, nil
	}
	items, ok := raw.([]any)
	if !ok {
		return nil, errHarnessNoAdapterProfiles
	}
	profiles := make([]harnessProfile, 0, len(items))
	for _, item := range items {
		entry, ok := item.(map[string]any)
		if !ok {
			return nil, errHarnessNoAdapterProfile
		}
		profile, err := decodeHarnessProfile(entry, machineLocal)
		if err != nil {
			return nil, err
		}
		profiles = append(profiles, profile)
	}
	return profiles, nil
}

func decodeHarnessProfile(entry map[string]any, machineLocal bool) (harnessProfile, error) {
	profile := harnessProfile{machineLocal: machineLocal}
	known := map[string]bool{
		"id": true, "supports": true, "instruction-adapter": true, "agent-adapter": true,
		"skill-adapter": true, "tiers": true, "unsupported": machineLocal,
	}
	for key := range entry {
		if !known[key] {
			return profile, fmt.Errorf("%w `%s`", errHarnessProfilesNamesUnknownKey, key)
		}
	}
	var err error
	if profile.id, err = harnessRequiredString(entry, "id", "harness profiles id names no identifier"); err != nil {
		return profile, err
	}
	if profile.supports, err = decodeHarnessSupports(entry); err != nil {
		return profile, err
	}
	if profile.unsupported, err = decodeHarnessUnsupported(entry); err != nil {
		return profile, err
	}
	if err = profile.decodeAdapters(entry); err != nil {
		return profile, err
	}
	profile.tiers, err = decodeHarnessTiers(entry)
	return profile, err
}

// decodeAdapters decodes the instruction, agent and skill adapters.
func (profile *harnessProfile) decodeAdapters(entry map[string]any) error {
	var err error
	if profile.instructionAdapter, err = decodeHarnessInstructionAdapter(entry); err != nil {
		return err
	}
	if profile.agentAdapter, err = decodeHarnessAdapter(entry, "agent-adapter", profile.machineLocal); err != nil {
		return err
	}
	profile.skillAdapter, err = decodeHarnessAdapter(entry, "skill-adapter", profile.machineLocal)
	return err
}

// decodeHarnessUnsupported reads the requirements one profile declares it cannot represent. Only the axes a
// canonical agent states can be unsupported: grants, denials, and constraints.
func decodeHarnessUnsupported(entry map[string]any) (*harnessRequirements, error) {
	const key = "harness.profiles unsupported"
	raw, present := entry["unsupported"]
	if !present || raw == nil {
		return nil, nil //nolint:nilnil // An absent optional declaration decodes to nil with no error.
	}
	decoded, err := decodeHarnessAxes(raw, key)
	if err != nil {
		return nil, err
	}
	if len(decoded.capabilities)+len(decoded.routes)+len(decoded.identities) != 0 {
		return nil, fmt.Errorf("%s %w", key, errAcceptsOnlyGrantsDenialsAnd)
	}
	return &decoded, nil
}

func decodeHarnessInstructionAdapter(entry map[string]any) (*harnessInstructionAdapter, error) {
	raw, present := entry["instruction-adapter"]
	if !present || raw == nil {
		return nil, nil //nolint:nilnil // An absent optional declaration decodes to nil with no error.
	}
	mapping, ok := raw.(map[string]any)
	if !ok {
		return nil, errInstructionAdapterMissing
	}
	decoded := &harnessInstructionAdapter{}
	if unknown, stray := unknownKey(mapping, keyPath, keyRoute); stray {
		return nil, fmt.Errorf("%w `%s`", errInstructionAdapterUnknownKey, unknown)
	}
	var err error
	if decoded.path, err = harnessRequiredString(mapping, keyPath, "harness profiles instruction-adapter names no path"); err != nil {
		return nil, err
	}
	if decoded.route, err = harnessRequiredString(mapping, keyRoute, "harness profiles instruction-adapter names no route"); err != nil {
		return nil, err
	}
	return decoded, nil
}

// decodeHarnessAdapter reads one native profile representation. The agent
// flag selects which key names it; a skill adapter never selects agents,
// tiers, or dispatch lists, which the planner refuses rather than this
// decoder, so the declaration order of refusals stays the planner's.
func decodeHarnessAdapter(entry map[string]any, key string, machineLocal bool) (*harnessAdapter, error) {
	raw, present := entry[key]
	if !present || raw == nil {
		return nil, nil //nolint:nilnil // An absent optional declaration decodes to nil with no error.
	}
	mapping, ok := raw.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("%w %s names no adapter", errHarnessProfiles, key)
	}
	known := map[string]bool{
		keyPath: true, "format": true, "route-field": true, keyRoute: true, "identity": true,
		"fixed": true, "tier-fields": true, "empty-tier": true, "lists": true, keyDispatches: true,
		keyAgents: true, "absent": true, "translations": true, "effort-values": machineLocal,
	}
	for name := range mapping {
		if !known[name] {
			return nil, fmt.Errorf("harness profiles %s %w `%s`", key, errNamesUnknownKey, name)
		}
	}
	decoded := &harnessAdapter{
		identity: map[string]string{},
		fixed:    map[string]string{},
		lists:    map[string]string{},
	}
	if err := decoded.decodeRoute(mapping, key); err != nil {
		return nil, err
	}
	if err := decoded.decodeFields(mapping, key, machineLocal); err != nil {
		return nil, err
	}
	if err := decoded.decodeSelections(mapping, key); err != nil {
		return nil, err
	}
	return decoded, nil
}

// decodeRoute decodes the adapter's path, format, route field and route.
func (decoded *harnessAdapter) decodeRoute(mapping map[string]any, key string) error {
	var err error
	if decoded.path, err = harnessRequiredString(mapping, keyPath, fmt.Sprintf("harness profiles %s names no path", key)); err != nil {
		return err
	}
	format, err := harnessRequiredString(mapping, "format", fmt.Sprintf("harness profiles %s names no format", key))
	if err != nil {
		return err
	}
	if format != formatFrontMatter && format != "toml" {
		return fmt.Errorf("harness profiles %s names unknown format `%s`: %w`", key, format, errExpectedFrontMatterOrToml)
	}
	decoded.format = format
	if decoded.routeField, err = harnessRequiredString(mapping, "route-field", fmt.Sprintf("harness profiles %s names no route field", key)); err != nil {
		return err
	}
	decoded.route, err = harnessRequiredString(mapping, keyRoute, fmt.Sprintf("harness profiles %s names no route", key))
	return err
}

// decodeFields decodes the identity, fixed, list and tier fields.
func (decoded *harnessAdapter) decodeFields(mapping map[string]any, key string, machineLocal bool) error {
	var err error
	if decoded.identity, err = decodeHarnessStringMap(mapping, "identity", key, decodeHarnessIdentity); err != nil {
		return err
	}
	if decoded.fixed, err = decodeHarnessStringMap(mapping, "fixed", key, decodeHarnessFixedValue); err != nil {
		return err
	}
	if decoded.lists, err = decodeHarnessStringMap(mapping, "lists", key, decodeHarnessListName); err != nil {
		return err
	}
	if decoded.tierFields, err = decodeHarnessTierFields(mapping, key, machineLocal); err != nil {
		return err
	}
	decoded.emptyTier, err = decodeHarnessEmptyTier(mapping, key)
	return err
}

// decodeSelections decodes the dispatches, agent selection, absent fields,
// effort values and capability translations.
func (decoded *harnessAdapter) decodeSelections(mapping map[string]any, key string) error {
	var err error
	if decoded.dispatches, err = decodeHarnessDispatches(mapping, key); err != nil {
		return err
	}
	if decoded.agents, err = decodeHarnessAgentSelection(mapping, key); err != nil {
		return err
	}
	if decoded.absent, err = decodeHarnessStringList(mapping, "absent", "absent fields"); err != nil {
		return err
	}
	if decoded.effortValues, err = decodeHarnessEffortValues(mapping, key); err != nil {
		return err
	}
	decoded.translations, err = decodeHarnessTranslations(mapping, key)
	return err
}

func decodeHarnessIdentity(raw any) (string, error) {
	value, ok := raw.(string)
	if !ok || (value != keyName && value != keyDescription) {
		return "", fmt.Errorf("%w `%v`: expected `name` or `description`", errHarnessProfilesIdentityNamesUnknown, raw)
	}
	return value, nil
}

func decodeHarnessFixedValue(raw any) (string, error) {
	value, ok := raw.(string)
	if !ok {
		return "", errHarnessProfilesFixedNamesNo
	}
	return value, nil
}

func decodeHarnessListName(raw any) (string, error) {
	value, ok := raw.(string)
	if !ok || value != keySkills {
		return "", fmt.Errorf("%w `%v`, expected `skills`", errHarnessProfilesListsUnknownVariant, raw)
	}
	return value, nil
}

// decodeHarnessStringMap reads one native field map keyed by native field.
// An absent key is an empty map, never a refusal.
func decodeHarnessStringMap(mapping map[string]any, key, adapter string, value func(any) (string, error)) (map[string]string, error) {
	raw, present := mapping[key]
	if !present || raw == nil {
		return map[string]string{}, nil
	}
	entry, ok := raw.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("%w %s %s names no %s", errHarnessProfiles, adapter, key, key)
	}
	decoded := make(map[string]string, len(entry))
	for name, item := range entry {
		projected, err := value(item)
		if err != nil {
			return nil, err
		}
		decoded[name] = projected
	}
	return decoded, nil
}
