// Decoding of the harness tiers, translations, and model resolution.

package application

import (
	"fmt"
	"strings"
)

func decodeHarnessTierFields(mapping map[string]any, adapter string, machineLocal bool) (*harnessTierFields, error) {
	raw, present := mapping["tier-fields"]
	if !present || raw == nil {
		return nil, nil //nolint:nilnil // An absent optional declaration decodes to nil with no error.
	}
	entry, ok := raw.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("harness profiles %s %w", adapter, errTierFieldsNamesNoTier)
	}
	known := map[string]bool{keyModel: true, keyEffort: true, "effort-suffix": machineLocal}
	for name := range entry {
		if !known[name] {
			return nil, fmt.Errorf("harness profiles %s %w `%s`", adapter, errTierFieldsNamesUnknownKey, name)
		}
	}
	decoded := &harnessTierFields{}
	var err error
	if decoded.model, err = harnessRequiredString(entry, keyModel, fmt.Sprintf("harness profiles %s tier-fields names no model", adapter)); err != nil {
		return nil, err
	}
	if err = decoded.decodeEffort(entry, adapter, machineLocal); err != nil {
		return nil, err
	}
	if decoded.effortSuffix, err = decodeHarnessEffortSuffix(entry, adapter, decoded.hasEffort); err != nil {
		return nil, err
	}
	return decoded, nil
}

// decodeEffort decodes the effort field. Only a machine-local family may
// lack one.
func (decoded *harnessTierFields) decodeEffort(entry map[string]any, adapter string, machineLocal bool) error {
	noEffort := fmt.Sprintf("harness profiles %s tier-fields names no effort", adapter)
	effort, err := harnessOptionalString(entry, keyEffort, noEffort)
	if err != nil {
		return err
	}
	if effort == nil && !machineLocal {
		return reasonError(noEffort)
	}
	if effort != nil {
		decoded.effort, decoded.hasEffort = *effort, true
	}
	return nil
}

// decodeHarnessEffortSuffix decodes the optional effort suffix: a one-line
// text that stands instead of an effort field.
func decodeHarnessEffortSuffix(entry map[string]any, adapter string, hasEffort bool) (string, error) {
	suffix, err := harnessOptionalString(entry, "effort-suffix", fmt.Sprintf("harness profiles %s tier-fields names no effort-suffix", adapter))
	if err != nil || suffix == nil {
		return "", err
	}
	if *suffix == "" || strings.ContainsAny(*suffix, "\r\n") {
		return "", fmt.Errorf("harness profiles %s %w", adapter, errTierFieldsEffortSuffixMust)
	}
	if hasEffort {
		return "", fmt.Errorf("harness profiles %s %w", adapter, errTierFieldsNamesBothAn)
	}
	return *suffix, nil
}

// decodeHarnessEffortValues reads the effort levels a profile accepts from an override file. A declared list names
// at least one value.
func decodeHarnessEffortValues(mapping map[string]any, adapter string) ([]string, error) {
	values, err := decodeHarnessStringList(mapping, "effort-values", "effort values")
	if err != nil {
		return nil, err
	}
	if values != nil && (len(values) == 0 || containsHarnessString(values, "")) {
		return nil, fmt.Errorf("harness profiles %s %w", adapter, errEffortValuesMustListAt)
	}
	return values, nil
}

func decodeHarnessEmptyTier(mapping map[string]any, adapter string) (*harnessEmptyTier, error) {
	raw, present := mapping["empty-tier"]
	if !present || raw == nil {
		return nil, nil //nolint:nilnil // An absent optional declaration decodes to nil with no error.
	}
	entry, ok := raw.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("harness profiles %s %w", adapter, errEmptyTierNamesNoEmpty)
	}
	decoded := &harnessEmptyTier{}
	for name := range entry {
		if name != keyModel && name != keyEffort {
			return nil, fmt.Errorf("harness profiles %s %w `%s`", adapter, errEmptyTierNamesUnknownKey, name)
		}
	}
	var err error
	if decoded.model, err = harnessOptionalString(entry, keyModel, fmt.Sprintf("harness profiles %s empty-tier model names no model", adapter)); err != nil {
		return nil, err
	}
	if decoded.effort, err = harnessOptionalString(entry, keyEffort, fmt.Sprintf("harness profiles %s empty-tier effort names no effort", adapter)); err != nil {
		return nil, err
	}
	return decoded, nil
}

func decodeHarnessDispatches(mapping map[string]any, adapter string) (*harnessDispatches, error) {
	raw, present := mapping[keyDispatches]
	if !present || raw == nil {
		return nil, nil //nolint:nilnil // An absent optional declaration decodes to nil with no error.
	}
	entry, ok := raw.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("harness profiles %s %w", adapter, errDispatchesNamesNoDispatches)
	}
	decoded := &harnessDispatches{}
	for name := range entry {
		if name != "field" && name != "format" {
			return nil, fmt.Errorf("harness profiles %s %w `%s`", adapter, errDispatchesNamesUnknownKey, name)
		}
	}
	var err error
	if decoded.field, err = harnessRequiredString(entry, "field", fmt.Sprintf("harness profiles %s dispatches names no field", adapter)); err != nil {
		return nil, err
	}
	if decoded.format, err = harnessRequiredString(entry, "format", fmt.Sprintf("harness profiles %s dispatches names no format", adapter)); err != nil {
		return nil, err
	}
	return decoded, nil
}

func decodeHarnessAgentSelection(mapping map[string]any, adapter string) (*[]string, error) {
	raw, present := mapping[keyAgents]
	if !present || raw == nil {
		return nil, nil //nolint:nilnil // An absent optional declaration decodes to nil with no error.
	}
	items, ok := raw.([]any)
	if !ok {
		return nil, fmt.Errorf("harness profiles %s %w", adapter, errAgentsNamesNoAgents)
	}
	selected := make([]string, 0, len(items))
	for _, item := range items {
		name, ok := item.(string)
		if !ok {
			return nil, fmt.Errorf("harness profiles %s %w", adapter, errAgentsNamesNoAgents)
		}
		selected = append(selected, name)
	}
	return &selected, nil
}

func decodeHarnessTranslations(mapping map[string]any, adapter string) ([]harnessTranslation, error) {
	raw, present := mapping["translations"]
	if !present || raw == nil {
		return nil, nil
	}
	items, ok := raw.([]any)
	if !ok {
		return nil, fmt.Errorf("harness profiles %s %w", adapter, errTranslationsNamesNoTranslations)
	}
	translations := make([]harnessTranslation, 0, len(items))
	for _, item := range items {
		entry, ok := item.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("harness profiles %s %w", adapter, errTranslationsNamesNoTranslation)
		}
		translation, err := decodeHarnessTranslation(entry, adapter)
		if err != nil {
			return nil, err
		}
		translations = append(translations, translation)
	}
	return translations, nil
}

func decodeHarnessTranslation(entry map[string]any, adapter string) (harnessTranslation, error) {
	translation := harnessTranslation{entries: map[string]string{}}
	for name := range entry {
		switch name {
		case "when", "capability", "field", "members", "absent-members", "entries":
		default:
			return translation, fmt.Errorf("harness profiles %s %w `%s`", adapter, errTranslationsNamesUnknownKey, name)
		}
	}
	var err error
	if translation.when, err = decodeHarnessOccasion(entry, adapter); err != nil {
		return translation, err
	}
	if translation.capability, err = harnessOptionalString(entry, "capability", fmt.Sprintf("harness profiles %s translations capability names no capability", adapter)); err != nil {
		return translation, err
	}
	if translation.field, err = harnessRequiredString(entry, "field", fmt.Sprintf("harness profiles %s translations names no field", adapter)); err != nil {
		return translation, err
	}
	if translation.members, err = decodeHarnessStringList(entry, "members", "members"); err != nil {
		return translation, err
	}
	if translation.absentMembers, err = decodeHarnessStringList(entry, "absent-members", "absent members"); err != nil {
		return translation, err
	}
	return translation, decodeHarnessTranslationEntries(entry["entries"], adapter, translation.entries)
}

// decodeHarnessOccasion decodes when a translation applies.
func decodeHarnessOccasion(entry map[string]any, adapter string) (string, error) {
	when, err := harnessRequiredString(entry, "when", fmt.Sprintf("harness profiles %s translations names no occasion", adapter))
	if err != nil {
		return "", err
	}
	switch when {
	case whenAlways, "requires", "denies", "constrains", whenNoDispatches:
		return when, nil
	default:
		return "", fmt.Errorf("harness profiles %s translations names unknown occasion `%s`: %w`", adapter, when, errExpectedAlwaysRequiresDeniesConstrains)
	}
}

// decodeHarnessTranslationEntries decodes the optional entries mapping, every
// value text, into entries.
func decodeHarnessTranslationEntries(raw any, adapter string, entries map[string]string) error {
	if raw == nil {
		return nil
	}
	mapping, ok := raw.(map[string]any)
	if !ok {
		return fmt.Errorf("harness profiles %s %w", adapter, errTranslationsEntriesNamesNoEntries)
	}
	for name, item := range mapping {
		value, ok := item.(string)
		if !ok {
			return fmt.Errorf("harness profiles %s %w", adapter, errTranslationsEntriesNamesNoEntry)
		}
		entries[name] = value
	}
	return nil
}

func decodeHarnessTiers(entry map[string]any) (map[string]harnessTier, error) {
	raw, present := entry["tiers"]
	if !present || raw == nil {
		return nil, nil //nolint:nilnil // An absent optional declaration decodes to nil with no error.
	}
	mapping, ok := raw.(map[string]any)
	if !ok {
		return nil, errHarnessNoTiers
	}
	tiers := make(map[string]harnessTier, len(mapping))
	for name, item := range mapping {
		declared, ok := item.(map[string]any)
		if !ok {
			return nil, errHarnessNoTier
		}
		tier, err := decodeHarnessTier(declared)
		if err != nil {
			return nil, err
		}
		tiers[name] = tier
	}
	return tiers, nil
}

func decodeHarnessTier(declared map[string]any) (harnessTier, error) {
	tier := harnessTier{}
	for name := range declared {
		switch name {
		case keyModel, "model-resolve", keyEffort:
		default:
			return tier, fmt.Errorf("%w `%s`", errHarnessProfilesTiersNamesUnknown, name)
		}
	}
	var err error
	if tier.model, err = harnessOptionalString(declared, keyModel, "harness profiles tiers model names no model"); err != nil {
		return tier, err
	}
	if tier.effort, err = harnessOptionalString(declared, keyEffort, "harness profiles tiers effort names no effort"); err != nil {
		return tier, err
	}
	if raw := declared["model-resolve"]; raw != nil {
		if tier.modelResolve, err = decodeHarnessModelResolve(raw); err != nil {
			return tier, err
		}
	}
	return tier, nil
}

// decodeHarnessModelResolve decodes a tier's model-resolve command, pattern
// and fallback.
func decodeHarnessModelResolve(raw any) (*harnessModelResolve, error) {
	mapping, found := raw.(map[string]any)
	if !found {
		return nil, errModelResolveMissing
	}
	for name := range mapping {
		switch name {
		case "command", "pattern", "fallback":
		default:
			return nil, fmt.Errorf("%w `%s`", errModelResolveUnknownKey, name)
		}
	}
	resolve := &harnessModelResolve{}
	var err error
	if resolve.command, err = decodeHarnessResolveCommand(mapping["command"]); err != nil {
		return nil, err
	}
	if resolve.pattern, err = harnessRequiredString(mapping, "pattern", "harness profiles tiers model-resolve names no pattern"); err != nil {
		return nil, err
	}
	if resolve.fallback, err = harnessRequiredString(mapping, "fallback", "harness profiles tiers model-resolve names no fallback"); err != nil {
		return nil, err
	}
	return resolve, nil
}

// decodeHarnessResolveCommand decodes the argv list, every item text.
func decodeHarnessResolveCommand(raw any) ([]string, error) {
	argv, found := raw.([]any)
	if !found {
		return nil, errModelResolveNoCommand
	}
	command := make([]string, 0, len(argv))
	for _, argument := range argv {
		text, ok := argument.(string)
		if !ok {
			return nil, errModelResolveNoCommand
		}
		command = append(command, text)
	}
	return command, nil
}
