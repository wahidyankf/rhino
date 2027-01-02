// Decoding of the quality-gate declaration.

package application

import (
	"fmt"

	"github.com/wahidyankf/rhino/internal/application/config"
)

// decodeQualityGates projects the declared gate vocabulary. Unknown keys
// refuse: a policy the tool silently ignored would be a check that never ran.
func decodeQualityGates(mapping map[string]any) (qualityGatesPolicy, error) {
	var policy qualityGatesPolicy
	for key := range mapping {
		switch key {
		case keyRoot, keyAgents, "groups", "gate-group", "gate-headings",
			"verdict-heading", "verdicts", "retired-inputs",
			"propagation-headings", "defaults", "gates":
		default:
			return qualityGatesPolicy{}, fmt.Errorf("%w `%s`", errPoliciesGovernanceQualityGatesNames, key)
		}
	}
	if err := policy.decodeLayout(mapping); err != nil {
		return qualityGatesPolicy{}, err
	}
	if err := policy.decodeHeadings(mapping); err != nil {
		return qualityGatesPolicy{}, err
	}
	if err := checkQualityDefaults(mapping["defaults"]); err != nil {
		return qualityGatesPolicy{}, err
	}
	var err error
	if policy.gates, err = decodeQualityFamilies(mapping["gates"]); err != nil {
		return qualityGatesPolicy{}, err
	}
	if err = checkQualityDeclaration(policy); err != nil {
		return qualityGatesPolicy{}, err
	}
	return policy, nil
}

// decodeLayout decodes the workflow root, the agent directory and the
// workflow groups.
func (policy *qualityGatesPolicy) decodeLayout(mapping map[string]any) error {
	var err error
	if policy.root, err = qualityStringField(mapping, keyRoot, "workflow root"); err != nil {
		return err
	}
	if policy.agents, err = qualityStringField(mapping, keyAgents, "agent directory"); err != nil {
		return err
	}
	if policy.groups, err = qualityStringList(mapping, "groups", "workflow groups"); err != nil {
		return err
	}
	policy.gateGroup, err = qualityStringField(mapping, "gate-group", "gate group")
	return err
}

// decodeHeadings decodes the gate and propagation headings, the verdicts and
// the retired inputs.
func (policy *qualityGatesPolicy) decodeHeadings(mapping map[string]any) error {
	var err error
	if policy.gateHeadings, err = qualityStringList(mapping, "gate-headings", "gate headings"); err != nil {
		return err
	}
	if policy.verdictHeading, err = qualityStringField(mapping, "verdict-heading", "verdict heading"); err != nil {
		return err
	}
	if policy.verdicts, err = qualityStringList(mapping, "verdicts", "gate verdicts"); err != nil {
		return err
	}
	if policy.propagationHeading, err = qualityStringList(mapping, "propagation-headings", "propagation headings"); err != nil {
		return err
	}
	policy.retiredInputs, err = qualityOptionalStringList(mapping, "retired-inputs", "retired inputs")
	return err
}

// qualityStringField projects one required declared string.
func qualityStringField(mapping map[string]any, key, what string) (string, error) {
	value, ok := mapping[key].(string)
	if !ok {
		return "", fmt.Errorf("%w.%s names no %s", errQualityGates, key, what)
	}
	return value, nil
}

// qualityStringList projects one required declared list of strings.
func qualityStringList(mapping map[string]any, key, what string) ([]string, error) {
	raw, ok := mapping[key].([]any)
	if !ok {
		return nil, fmt.Errorf("%w.%s names no %s", errQualityGates, key, what)
	}
	var out []string
	for _, item := range raw {
		text, ok := item.(string)
		if !ok {
			return nil, fmt.Errorf("%w.%s names no %s", errQualityGates, key, what)
		}
		out = append(out, text)
	}
	return out, nil
}

// qualityOptionalStringList projects one optional declared list of strings.
func qualityOptionalStringList(mapping map[string]any, key, what string) ([]string, error) {
	raw, present := mapping[key]
	if !present || raw == nil {
		return nil, nil
	}
	items, ok := raw.([]any)
	if !ok {
		return nil, fmt.Errorf("%w.%s names no %s", errQualityGates, key, what)
	}
	var out []string
	for _, item := range items {
		text, ok := item.(string)
		if !ok {
			return nil, fmt.Errorf("%w.%s names no %s", errQualityGates, key, what)
		}
		out = append(out, text)
	}
	return out, nil
}

// checkQualityDefaults validates the optional run defaults without keeping
// them: the mode never changes what a gate file may declare, and the cycle
// ceiling was already refused while the configuration was read.
func checkQualityDefaults(raw any) error {
	if raw == nil {
		return nil
	}
	mapping, ok := raw.(map[string]any)
	if !ok {
		return errQualityGatesDefaultsNamesNo
	}
	if unknown, stray := unknownKey(mapping, "mode", "max-cycles"); stray {
		return fmt.Errorf("%w `%s`", errQualityGatesDefaultsNamesUnknown, unknown)
	}
	switch mapping["mode"] {
	case nil, "lax", "normal", "strict", "all":
	default:
		return errQualityGatesDefaultsModeNames
	}
	if ceiling := mapping["max-cycles"]; ceiling != nil {
		cycles, ok := ceiling.(int)
		if !ok || cycles < qualityCycleFloor || cycles > qualityCycleCeilingMax {
			return fmt.Errorf("%s: line 1: %s.%w", config.Path, declarationKey, errDefaultsMaxCyclesMustBe)
		}
	}
	return nil
}

// decodeQualityFamilies projects the declared gate families. An entry that
// is not a mapping, or that names no family, reads as empty and fails the
// declaration check below: the run still refuses, with the one message that
// describes what a family has to be.
func decodeQualityFamilies(raw any) ([]qualityGateFamily, error) {
	if raw == nil {
		return nil, nil
	}
	items, ok := raw.([]any)
	if !ok {
		return nil, errQualityGatesGatesNamesNo
	}
	families := make([]qualityGateFamily, 0, len(items))
	for _, item := range items {
		family, err := decodeQualityFamily(item)
		if err != nil {
			return nil, err
		}
		families = append(families, family)
	}
	return families, nil
}

// decodeQualityFamily decodes one gate family. An entry that is not a
// mapping decodes empty, for the declaration check to refuse.
func decodeQualityFamily(item any) (qualityGateFamily, error) {
	var family qualityGateFamily
	entry, ok := item.(map[string]any)
	if !ok {
		return family, nil
	}
	for key := range entry {
		if key != "family" && key != "subject" && key != "judge" && key != "repairer" {
			return family, fmt.Errorf("quality-gates.gates: unknown field `%s`, %w`", key, errExpectedOneOfFamilySubject)
		}
	}
	family.family = valueAs[string](entry["family"])
	family.subject = valueAs[string](entry["subject"])
	var err error
	if family.judge, family.hasJudge, err = qualityOptionalText(entry, "judge", errQualityGatesGatesJudgeNames); err != nil {
		return family, err
	}
	if family.repairer, family.hasFixer, err = qualityOptionalText(entry, "repairer", errQualityGatesGatesRepairerNames); err != nil {
		return family, err
	}
	_, _, err = qualityOptionalText(entry, "subject", errQualityGatesGatesSubjectNames)
	return family, err
}

// qualityOptionalText reads an optional text field and whether it is set; a
// value that is not text is the invalid error.
func qualityOptionalText(entry map[string]any, key string, invalid error) (string, bool, error) {
	raw := entry[key]
	if raw == nil {
		return "", false, nil
	}
	text, ok := raw.(string)
	if !ok {
		return "", false, invalid
	}
	return text, true, nil
}

// checkQualityDeclaration applies the declaration rules the structure check
// needs before it can read a file.
func checkQualityDeclaration(policy qualityGatesPolicy) error {
	if !isExactPath(policy.root) || !isExactPath(policy.agents) {
		return declarationRefusal("`root` and `agents` must be exact repository-relative paths")
	}
	if !uniqueSimpleNames(policy.groups) || !containsName(policy.groups, policy.gateGroup) {
		return declarationRefusal("`groups` must be unique simple names that include `gate-group`")
	}
	if err := checkQualityFamilies(policy.gates); err != nil {
		return err
	}
	if !qualityTextsUnique(&policy) {
		return declarationRefusal("headings, verdicts, and retired inputs must be non-empty and unique")
	}
	if !containsName(policy.gateHeadings, policy.verdictHeading) {
		return declarationRefusal("`verdict-heading` must be one of `gate-headings`")
	}
	return nil
}
