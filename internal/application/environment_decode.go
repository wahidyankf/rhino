// Decoding of the environment declaration.

package application

import (
	"fmt"

	"github.com/wahidyankf/rhino/internal/application/config"
	repository "github.com/wahidyankf/rhino/internal/repository/domain"
)

// decodeEnvironment projects the declared environment group. Unknown keys
// refuse: a policy the tool silently ignored would be a check that never ran.
func decodeEnvironment(document *config.Document) (*environmentPolicy, *RefusalError) {
	mapping, ok := document.Environment()
	if !ok {
		return nil, &RefusalError{Code: repository.ConfigUndeclared, Message: "environment section is not declared"}
	}
	policy := &environmentPolicy{}
	for key := range mapping {
		switch key {
		case "examples", "staged", "contracts", "detectors", "allowlists", classVault:
		default:
			return nil, &RefusalError{
				Code:    repository.ConfigUnusable,
				Message: fmt.Sprintf("environment names unknown key `%s`", key),
			}
		}
	}
	var err error
	if policy.examples, err = decodeEnvironmentExamples(mapping); err != nil {
		return nil, &RefusalError{Code: repository.ConfigUnusable, Message: err.Error()}
	}
	if policy.staged, err = decodeStagedPolicy(mapping); err != nil {
		return nil, &RefusalError{Code: repository.ConfigUnusable, Message: err.Error()}
	}
	if policy.contracts, err = decodeEnvironmentContracts(mapping); err != nil {
		return nil, &RefusalError{Code: repository.ConfigUnusable, Message: err.Error()}
	}
	if policy.detectors, err = decodeEnvironmentDetectors(mapping); err != nil {
		return nil, &RefusalError{Code: repository.ConfigUnusable, Message: err.Error()}
	}
	if policy.allowlists, err = decodeEnvironmentAllowlists(mapping); err != nil {
		return nil, &RefusalError{Code: repository.ConfigUnusable, Message: err.Error()}
	}
	return policy, nil
}

func decodeEnvironmentExamples(mapping map[string]any) ([]environmentExample, error) {
	raw, present := mapping["examples"]
	if !present {
		return nil, nil
	}
	items, ok := raw.([]any)
	if !ok {
		return nil, errEnvironmentExamplesNamesNoExamples
	}
	examples := make([]environmentExample, 0, len(items))
	for _, item := range items {
		entry, found := item.(map[string]any)
		if !found {
			return nil, errEnvironmentExamplesNamesNoSource
		}
		if unknown, stray := unknownKey(entry, "source", "target"); stray {
			return nil, fmt.Errorf("%w `%s`", errEnvironmentExamplesNamesUnknownKey, unknown)
		}
		source, found := entry["source"].(string)
		if !found {
			return nil, errEnvironmentExamplesNamesNoSource
		}
		target, found := entry["target"].(string)
		if !found {
			return nil, errEnvironmentExamplesNamesNoSource
		}
		examples = append(examples, environmentExample{source: source, target: target})
	}
	return examples, nil
}

func decodeEnvironmentStrings(mapping map[string]any, key string) ([]string, error) {
	raw, present := mapping[key]
	if !present {
		return nil, nil
	}
	items, ok := raw.([]any)
	if !ok {
		return nil, fmt.Errorf("environment.%s %w", key, errNamesNoPaths)
	}
	values := make([]string, 0, len(items))
	for _, item := range items {
		value, ok := environmentScalar(item)
		if !ok {
			return nil, fmt.Errorf("environment.%s %w", key, errNamesNoPaths)
		}
		values = append(values, value)
	}
	return values, nil
}

func decodeStagedPolicy(mapping map[string]any) (*stagedPolicy, error) {
	raw, present := mapping["staged"]
	if !present {
		return nil, nil //nolint:nilnil // An absent optional declaration decodes to nil with no error.
	}
	entry, ok := raw.(map[string]any)
	if !ok {
		return nil, errEnvironmentStagedNamesNoStaged
	}
	if unknown, stray := unknownKey(entry, "forbidden", "allowed"); stray {
		return nil, fmt.Errorf("%w `%s`", errEnvironmentStagedNamesUnknownKey, unknown)
	}
	staged := &stagedPolicy{}
	var err error
	if staged.forbidden, err = decodeEnvironmentStrings(entry, "forbidden"); err != nil {
		return nil, err
	}
	if staged.allowed, err = decodeEnvironmentStrings(entry, "allowed"); err != nil {
		return nil, err
	}
	return staged, nil
}

func decodeEnvironmentContracts(mapping map[string]any) ([]environmentContract, error) {
	raw, present := mapping["contracts"]
	if !present {
		return nil, nil
	}
	items, ok := raw.([]any)
	if !ok {
		return nil, errEnvironmentContractsNamesNoContracts
	}
	contracts := make([]environmentContract, 0, len(items))
	for _, item := range items {
		entry, found := item.(map[string]any)
		if !found {
			return nil, errEnvironmentContractsNamesNoContracts
		}
		if unknown, stray := unknownKey(entry, keyPath, "keys"); stray {
			return nil, fmt.Errorf("%w `%s`", errEnvironmentContractsNamesUnknownKey, unknown)
		}
		path, found := entry[keyPath].(string)
		if !found {
			return nil, errEnvironmentContractsNamesNoPath
		}
		keys, err := decodeEnvironmentStrings(entry, "keys")
		if err != nil {
			return nil, err
		}
		contracts = append(contracts, environmentContract{path: path, keys: keys})
	}
	return contracts, nil
}

func decodeEnvironmentDetectors(mapping map[string]any) ([]environmentDetector, error) {
	raw, present := mapping["detectors"]
	if !present {
		return nil, nil
	}
	items, ok := raw.([]any)
	if !ok {
		return nil, errEnvironmentDetectorsNamesNoDetectors
	}
	detectors := make([]environmentDetector, 0, len(items))
	for _, item := range items {
		detector, err := decodeEnvironmentDetector(item)
		if err != nil {
			return nil, err
		}
		detectors = append(detectors, detector)
	}
	return detectors, nil
}

// decodeEnvironmentDetector decodes one detector: a known language and its
// source paths.
func decodeEnvironmentDetector(item any) (environmentDetector, error) {
	var none environmentDetector
	entry, found := item.(map[string]any)
	if !found {
		return none, errEnvironmentDetectorsNamesNoDetectors
	}
	if unknown, stray := unknownKey(entry, "language", keyPaths); stray {
		return none, fmt.Errorf("%w `%s`", errEnvironmentDetectorsNamesUnknownKey, unknown)
	}
	language, found := entry["language"].(string)
	if !found {
		return none, errEnvironmentDetectorsNamesNoLanguage
	}
	switch language {
	case "rust", "type-script", "f-sharp", "go", "terraform", "ansible":
	default:
		return none, fmt.Errorf("%w `%s`", errEnvironmentDetectorsNamesUnknownLanguage, language)
	}
	paths, err := decodeEnvironmentStrings(entry, keyPaths)
	if err != nil {
		return none, err
	}
	return environmentDetector{language: language, paths: paths}, nil
}

func decodeEnvironmentAllowlists(mapping map[string]any) ([]environmentAllowlist, error) {
	raw, present := mapping["allowlists"]
	if !present {
		return nil, nil
	}
	items, ok := raw.([]any)
	if !ok {
		return nil, errEnvironmentAllowlistsNamesNoAllowlists
	}
	allowlists := make([]environmentAllowlist, 0, len(items))
	for _, item := range items {
		allow, err := decodeEnvironmentAllowlist(item)
		if err != nil {
			return nil, err
		}
		allowlists = append(allowlists, allow)
	}
	return allowlists, nil
}

// decodeEnvironmentAllowlist decodes one allowlist entry, every field
// required.
func decodeEnvironmentAllowlist(item any) (environmentAllowlist, error) {
	allow := environmentAllowlist{}
	entry, ok := item.(map[string]any)
	if !ok {
		return allow, errEnvironmentAllowlistsNamesNoAllowlists
	}
	if unknown, stray := unknownKey(entry, "rule", keyPath, "key", "reason", "owner", "expiry"); stray {
		return allow, fmt.Errorf("%w `%s`", errEnvironmentAllowlistsNamesUnknownKey, unknown)
	}
	var okRule, okPath, okKey, okReason, okOwner, okExpiry bool
	allow.rule, okRule = entry["rule"].(string)
	allow.path, okPath = entry[keyPath].(string)
	allow.key, okKey = entry["key"].(string)
	allow.reason, okReason = entry["reason"].(string)
	allow.owner, okOwner = entry["owner"].(string)
	allow.expiry, okExpiry = environmentScalar(entry["expiry"])
	if !okRule || !okPath || !okKey || !okReason || !okOwner || !okExpiry {
		return allow, errEnvironmentAllowlistsNamesNoRule
	}
	return allow, nil
}
