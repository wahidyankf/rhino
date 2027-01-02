// Decoding of the harness declaration: tiers, canonical sources, and requirements.

package application

import (
	"fmt"
	"strings"

	"github.com/wahidyankf/rhino/internal/application/config"
	repository "github.com/wahidyankf/rhino/internal/repository/domain"
)

// decodeHarness projects the declared harness group. An absent or null group
// is undeclared; an explicitly empty mapping is a declared empty policy,
// which the planner refuses with its own reason. Unknown keys refuse: a
// policy the tool silently ignored would be a check that never ran.
func decodeHarness(document *config.Document) (*harnessConfig, *RefusalError) {
	mapping, ok := document.Harness()
	if !ok {
		return nil, &RefusalError{
			Code:    repository.ConfigUndeclared,
			Message: "[harness-adapters] harness: no adapter profiles are declared",
		}
	}
	for key := range mapping {
		switch key {
		case "canonical", "agents-root", "requirements", "profiles", "marker-surfaces", "machine-local":
		default:
			return nil, &RefusalError{
				Code:    repository.ConfigUnusable,
				Message: fmt.Sprintf("harness names unknown key `%s`", key),
			}
		}
	}
	decoded := &harnessConfig{}
	if err := decoded.decode(document, mapping); err != nil {
		return nil, &RefusalError{Code: repository.ConfigUnusable, Message: err.Error()}
	}
	return decoded, nil
}

// decode decodes each harness group, then checks the declared tiers.
func (decoded *harnessConfig) decode(document *config.Document, mapping map[string]any) error {
	file, example, declared, err := document.HarnessLocalFiles()
	if err != nil {
		return err
	}
	if declared {
		decoded.localFiles = &harnessLocalFiles{file: file, example: example}
	}
	if decoded.canonical, err = decodeHarnessCanonical(mapping); err != nil {
		return err
	}
	if decoded.agentsRoot, err = decodeHarnessAgentsRoot(mapping); err != nil {
		return err
	}
	if decoded.requirements, err = decodeHarnessRequirements(mapping, "harness.requirements"); err != nil {
		return err
	}
	if decoded.profiles, err = decodeHarnessProfiles(mapping, decoded.localFiles != nil); err != nil {
		return err
	}
	if decoded.markerSurfaces, err = decodeHarnessStringList(mapping, "marker-surfaces", "marker surfaces"); err != nil {
		return err
	}
	return validateHarnessTiers(decoded)
}

// harnessSemanticError reports a refusal against the repository
// configuration file. The oracle pins every harness semantic refusal to
// line 1, so this port does the same.
func harnessSemanticError(format string, args ...any) error {
	return reasonError(config.Path + ": line 1: " + fmt.Sprintf(format, args...))
}

// validateHarnessTiers pins a tier model and effort together or pins
// neither, refused here, before any file is read, by every harness command.
func validateHarnessTiers(decoded *harnessConfig) error {
	for _, profile := range decoded.profiles {
		for _, name := range sortedHarnessTierNames(profile.tiers) {
			tier := profile.tiers[name]
			key := fmt.Sprintf("harness.profiles.%s.tiers.%s", profile.id, name)
			if tier.model != nil && tier.modelResolve != nil {
				return harnessSemanticError("%s: declares both a model and a model-resolve; a tier names one model", key)
			}
			if (tier.model != nil || tier.modelResolve != nil) != (tier.effort != nil) {
				return harnessSemanticError("%s: declares a model or an effort without the other; a tier pins both or neither", key)
			}
			if tier.modelResolve != nil {
				if err := validateHarnessModelResolve(key, tier.modelResolve); err != nil {
					return err
				}
			}
		}
		if err := validateHarnessEffortCarriers(&profile); err != nil {
			return err
		}
	}
	return nil
}

// validateHarnessEffortCarriers refuses a pinned or empty-tier effort that the profile has no field to write, so no
// declared effort is dropped.
func validateHarnessEffortCarriers(profile *harnessProfile) error {
	adapter := profile.agentAdapter
	if !profile.machineLocal || adapter == nil || adapter.tierFields == nil {
		return nil
	}
	if harnessLacksEffortField(adapter.tierFields) {
		if err := harnessEffortWithoutField(profile); err != nil {
			return err
		}
	}
	empty := adapter.emptyTier
	if adapter.tierFields.effortSuffix != "" && empty != nil && empty.effort != nil && empty.model == nil {
		return harnessSemanticError("harness.profiles.%s: empty-tier names an effort without a model for the effort-suffix to join", profile.id)
	}
	return nil
}

// harnessEffortWithoutField refuses an effort pinned by a tier or the empty
// tier when the tier fields carry no effort.
func harnessEffortWithoutField(profile *harnessProfile) error {
	for _, name := range sortedHarnessTierNames(profile.tiers) {
		if profile.tiers[name].effort != nil {
			return harnessSemanticError("harness.profiles.%s.tiers.%s: pins an effort, but the profile's tier-fields name no effort field", profile.id, name)
		}
	}
	if empty := profile.agentAdapter.emptyTier; empty != nil && empty.effort != nil {
		return harnessSemanticError("harness.profiles.%s: empty-tier names an effort, but the profile's tier-fields name no effort field", profile.id)
	}
	return nil
}

// validateHarnessModelResolve checks a resolving tier against the closed
// model-name vocabulary before any command reads it.
func validateHarnessModelResolve(key string, resolve *harnessModelResolve) error {
	if len(resolve.command) == 0 || strings.TrimSpace(resolve.command[0]) == "" {
		return harnessSemanticError("%s: declares a model-resolve command with no executable", key)
	}
	if strings.Count(resolve.pattern, "*") != 1 || !isModelPattern(resolve.pattern) {
		return harnessSemanticError("%s: declares a model-resolve pattern that is not one `*` among model-name characters", key)
	}
	if !isModelName(resolve.fallback) {
		return harnessSemanticError("%s: declares a model-resolve fallback that is not a model name", key)
	}
	return nil
}

// isModelCharacter reports whether a character may appear in a model name,
// the way a resolving tier reads command output.
func isModelCharacter(character rune) bool {
	return character >= 'a' && character <= 'z' ||
		character >= 'A' && character <= 'Z' ||
		character >= '0' && character <= '9' ||
		character == '.' || character == '_' || character == '-'
}

func isModelName(value string) bool {
	if value == "" {
		return false
	}
	for _, character := range value {
		if !isModelCharacter(character) {
			return false
		}
	}
	return true
}

func isModelPattern(value string) bool {
	for _, character := range value {
		if character != '*' && !isModelCharacter(character) {
			return false
		}
	}
	return true
}

func decodeHarnessCanonical(mapping map[string]any) (*harnessCanonical, error) {
	raw, present := mapping["canonical"]
	if !present || raw == nil {
		return nil, nil //nolint:nilnil // An absent optional declaration decodes to nil with no error.
	}
	entry, ok := raw.(map[string]any)
	if !ok {
		return nil, errHarnessCanonicalNamesNoCanonical
	}
	if unknown, stray := unknownKey(entry, keyAgents, keySkills); stray {
		return nil, fmt.Errorf("%w `%s`", errHarnessCanonicalNamesUnknownKey, unknown)
	}
	decoded := &harnessCanonical{}
	var err error
	if decoded.agents, err = decodeHarnessCanonicalAgents(entry[keyAgents]); err != nil {
		return nil, err
	}
	if decoded.skills, err = decodeHarnessCanonicalSkills(entry[keySkills]); err != nil {
		return nil, err
	}
	return decoded, nil
}

// decodeHarnessCanonicalAgents decodes the canonical agent field names; an
// absent declaration decodes to nil.
func decodeHarnessCanonicalAgents(raw any) (*harnessCanonicalAgent, error) {
	if raw == nil {
		return nil, nil //nolint:nilnil // An absent optional declaration decodes to nil with no error.
	}
	agents, ok := raw.(map[string]any)
	if !ok {
		return nil, errHarnessCanonicalAgentsNamesNo
	}
	for key := range agents {
		switch key {
		case keyName, keyDescription, keyTier, keyGrants, keyDenials, keyConstraints, keyDispatches:
		default:
			return nil, fmt.Errorf("%w `%s`", errHarnessCanonicalAgentsNamesUnknown, key)
		}
	}
	decoded := &harnessCanonicalAgent{}
	var err error
	if decoded.name, err = harnessRequiredString(agents, keyName, "harness canonical agents names no name"); err != nil {
		return nil, err
	}
	if decoded.description, err = harnessRequiredString(agents, keyDescription, "harness canonical agents names no description"); err != nil {
		return nil, err
	}
	if decoded.tier, err = harnessOptionalString(agents, keyTier, "harness canonical agents tier names no tier"); err != nil {
		return nil, err
	}
	return decoded, decodeHarnessCanonicalCapabilities(agents, decoded)
}

// decodeHarnessCanonicalCapabilities decodes the grant, denial, constraint
// and dispatch field names.
func decodeHarnessCanonicalCapabilities(agents map[string]any, decoded *harnessCanonicalAgent) error {
	var err error
	if decoded.grants, err = harnessRequiredString(agents, keyGrants, "harness canonical agents names no grants"); err != nil {
		return err
	}
	decoded.hasGrants = true
	if decoded.denials, err = harnessRequiredString(agents, keyDenials, "harness canonical agents names no denials"); err != nil {
		return err
	}
	decoded.hasDenials = true
	if decoded.constraints, err = harnessRequiredString(agents, keyConstraints, "harness canonical agents names no constraints"); err != nil {
		return err
	}
	decoded.hasConstraints = true
	decoded.dispatches, err = harnessOptionalString(agents, keyDispatches, "harness canonical agents dispatches names no dispatches")
	return err
}

// decodeHarnessCanonicalSkills decodes the canonical skill field names; an
// absent declaration decodes to nil.
func decodeHarnessCanonicalSkills(raw any) (*harnessCanonicalDocument, error) {
	if raw == nil {
		return nil, nil //nolint:nilnil // An absent optional declaration decodes to nil with no error.
	}
	skills, ok := raw.(map[string]any)
	if !ok {
		return nil, errHarnessCanonicalSkillsNamesNo
	}
	if unknown, stray := unknownKey(skills, keyName, keyDescription); stray {
		return nil, fmt.Errorf("%w `%s`", errHarnessCanonicalSkillsNamesUnknown, unknown)
	}
	decoded := &harnessCanonicalDocument{}
	var err error
	if decoded.name, err = harnessRequiredString(skills, keyName, "harness canonical skills names no name"); err != nil {
		return nil, err
	}
	if decoded.description, err = harnessRequiredString(skills, keyDescription, "harness canonical skills names no description"); err != nil {
		return nil, err
	}
	return decoded, nil
}

func decodeHarnessAgentsRoot(mapping map[string]any) (*string, error) {
	raw, present := mapping["agents-root"]
	if !present || raw == nil {
		return nil, nil //nolint:nilnil // An absent optional declaration decodes to nil with no error.
	}
	root, ok := raw.(string)
	if !ok {
		return nil, errHarnessAgentsRootNamesNo
	}
	return &root, nil
}

// decodeHarnessSupports reads one profile's declared support axes. An
// absent `supports` block supports nothing, never a refusal.
func decodeHarnessSupports(entry map[string]any) (harnessRequirements, error) {
	const key = "harness.profiles supports"
	var decoded harnessRequirements
	raw, present := entry["supports"]
	if !present || raw == nil {
		return decoded, nil
	}
	return decodeHarnessAxes(raw, key)
}

func decodeHarnessRequirements(mapping map[string]any, key string) (harnessRequirements, error) {
	var decoded harnessRequirements
	raw, present := mapping["requirements"]
	if !present || raw == nil {
		return decoded, nil
	}
	return decodeHarnessAxes(raw, key)
}

func decodeHarnessAxes(raw any, key string) (harnessRequirements, error) {
	var decoded harnessRequirements
	entry, ok := raw.(map[string]any)
	if !ok {
		return decoded, fmt.Errorf("%s %w", key, errNamesNoRequirementAxes)
	}
	for _, axis := range []struct {
		name   string
		target *[]string
	}{
		{keyCapabilities, &decoded.capabilities},
		{keyGrants, &decoded.grants},
		{keyDenials, &decoded.denials},
		{keyConstraints, &decoded.constraints},
		{"routes", &decoded.routes},
		{"identities", &decoded.identities},
	} {
		values, err := decodeHarnessAxis(entry, axis.name)
		if err != nil {
			return decoded, fmt.Errorf("%s %w", key, err)
		}
		*axis.target = values
	}
	for name := range entry {
		switch name {
		case keyCapabilities, keyGrants, keyDenials, keyConstraints, "routes", "identities":
		default:
			return decoded, fmt.Errorf("%s %w `%s`", key, errNamesUnknownKey, name)
		}
	}
	return decoded, nil
}

// decodeHarnessAxis reads one requirement axis. An absent key is an empty
// axis, never a refusal.
func decodeHarnessAxis(entry map[string]any, axis string) ([]string, error) {
	raw, present := entry[axis]
	if !present || raw == nil {
		return nil, nil
	}
	items, ok := raw.([]any)
	if !ok {
		return nil, fmt.Errorf("%s %w %s", axis, errNamesNo, axis)
	}
	values := make([]string, 0, len(items))
	for _, item := range items {
		value, ok := item.(string)
		if !ok {
			return nil, fmt.Errorf("%s %w %s", axis, errNamesNo, axis)
		}
		values = append(values, value)
	}
	return values, nil
}

// decodeHarnessStringList reads one declared string list. An absent key is
// an empty axis, never a refusal.
func decodeHarnessStringList(mapping map[string]any, key, what string) ([]string, error) {
	raw, present := mapping[key]
	if !present || raw == nil {
		return nil, nil
	}
	items, ok := raw.([]any)
	if !ok {
		return nil, fmt.Errorf("harness %s %w %s", key, errNamesNo, what)
	}
	values := make([]string, 0, len(items))
	for _, item := range items {
		value, ok := item.(string)
		if !ok {
			return nil, fmt.Errorf("harness %s %w %s", key, errNamesNo, what)
		}
		values = append(values, value)
	}
	return values, nil
}

// harnessRequiredString reads one required scalar. A missing or mistyped
// value refuses with the caller's reason.
func harnessRequiredString(mapping map[string]any, key, reason string) (string, error) {
	raw, present := mapping[key]
	if !present || raw == nil {
		return "", reasonError(reason)
	}
	value, ok := raw.(string)
	if !ok {
		return "", reasonError(reason)
	}
	return value, nil
}

// harnessOptionalString reads one optional scalar. An absent or null value
// is no declaration; a mistyped one refuses with the caller's reason.
func harnessOptionalString(mapping map[string]any, key, reason string) (*string, error) {
	raw, present := mapping[key]
	if !present || raw == nil {
		return nil, nil //nolint:nilnil // An absent optional declaration decodes to nil with no error.
	}
	value, ok := raw.(string)
	if !ok {
		return nil, reasonError(reason)
	}
	return &value, nil
}
