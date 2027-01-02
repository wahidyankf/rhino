// Harness model resolution.

package application

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

// resolveHarnessRecorded keeps the model each binding recorded, or the
// declared fallback when it never recorded one. Validation resolves this
// way, so checking bindings against a recorded model can never start a
// process.
func resolveHarnessRecorded(profile *harnessProfile, tree Tree) harnessResolvedModels {
	models := harnessResolvedModels{rendered: map[string]string{}, recorded: map[string]string{}}
	if profile.agentAdapter == nil {
		return models
	}
	// A machine-local family's provenance belongs to one machine, so validation does not read it.
	recorded := map[string]string{}
	if !profile.machineLocal {
		recorded = harnessRecordedModels(tree, profile.agentAdapter)
	}
	for _, tier := range sortedHarnessTierNames(profile.tiers) {
		mapping := profile.tiers[tier]
		if mapping.modelResolve == nil {
			continue
		}
		if last, ok := recorded[tier]; ok {
			models.recorded[tier] = last
			models.rendered[tier] = last
		} else {
			models.rendered[tier] = mapping.modelResolve.fallback
		}
	}
	return models
}

func sortedHarnessTierNames(tiers map[string]harnessTier) []string {
	names := make([]string, 0, len(tiers))
	for name := range tiers {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

func resolveHarnessModels(profile *harnessProfile, tree Tree, resolver ModelResolver, overridden map[string]bool, warnings *[]string) harnessResolvedModels {
	models := harnessResolvedModels{rendered: map[string]string{}, recorded: map[string]string{}}
	if profile.agentAdapter == nil {
		return models
	}
	recorded := harnessRecordedModels(tree, profile.agentAdapter)
	for _, tier := range sortedHarnessTierNames(profile.tiers) {
		mapping := profile.tiers[tier]
		if mapping.modelResolve == nil {
			continue
		}
		last, hasLast := recorded[tier]
		// A tier whose model the override file supplies needs no resolver. What was recorded stays recorded.
		if overridden[tier] {
			models.rendered[tier] = mapping.modelResolve.fallback
			if hasLast {
				models.recorded[tier], models.rendered[tier] = last, last
			}
			continue
		}
		resolved, reason, failed := harnessNewestModel(resolver, tree.Root(), mapping.modelResolve)
		var record *string
		if !failed {
			record = &resolved
		} else {
			model, source := mapping.modelResolve.fallback, "the fallback"
			if hasLast {
				model, source = last, "the last resolved model"
			}
			*warnings = append(*warnings, fmt.Sprintf("profile `%s` tier `%s` resolved no model (%s); using %s `%s`",
				profile.id, tier, reason, source, model))
			if hasLast {
				kept := last
				record = &kept
			}
		}
		if record != nil {
			models.recorded[tier] = *record
			models.rendered[tier] = *record
		} else {
			models.rendered[tier] = mapping.modelResolve.fallback
		}
	}
	return models
}

// The models a binding family's provenance recorded, by tier. A family that
// was never generated, or whose provenance holds no record, has none.
func harnessRecordedModels(tree Tree, adapter *harnessAdapter) map[string]string {
	recorded := map[string]string{}
	root, ok := harnessAdapterRoot(adapter.path)
	if !ok {
		return recorded
	}
	text, readErr := tree.Read(root + "/provenance.json")
	if readErr != nil {
		return recorded
	}
	var provenance struct {
		ResolvedModels map[string]string `json:"resolvedModels"`
	}
	if err := json.Unmarshal([]byte(text), &provenance); err != nil {
		return recorded
	}
	if provenance.ResolvedModels != nil {
		return provenance.ResolvedModels
	}
	return recorded
}

// Run the declared command and choose the newest model its output names.
func harnessNewestModel(resolver ModelResolver, directory string, resolve *harnessModelResolve) (string, string, bool) {
	output, err := resolver.Resolve(ModelLaunch{
		Arguments:      append([]string(nil), resolve.command...),
		Directory:      directory,
		TimeoutSeconds: harnessResolveTimeoutSeconds,
	})
	if err != nil {
		return "", err.Error(), true
	}
	prefix, suffix, _ := strings.Cut(resolve.pattern, "*")
	best, matched := harnessBestToken(harnessModelTokens(output), prefix, suffix)
	if !matched {
		return "", fmt.Sprintf("no output token matched `%s`", resolve.pattern), true
	}
	return best, "", false
}

// harnessBestToken picks the token with the greatest version between the
// prefix and suffix; equal versions fall to the greater token.
func harnessBestToken(tokens []string, prefix, suffix string) (string, bool) {
	var bestKey []harnessVersionPart
	var bestToken string
	matched := false
	for _, token := range tokens {
		version, ok := cutHarnessAffix(token, prefix, suffix)
		if !ok || version == "" || !isHarnessVersion(version) {
			continue
		}
		key := harnessVersionKey(version)
		if !matched || harnessVersionGreater(key, bestKey) ||
			(harnessVersionEqual(key, bestKey) && token > bestToken) {
			bestKey, bestToken, matched = key, token, true
		}
	}
	return bestToken, matched
}

// harnessResolveTimeoutSeconds bounds one declared model-listing command.
const harnessResolveTimeoutSeconds = 30

func harnessModelTokens(output string) []string {
	var tokens []string
	var current strings.Builder
	flush := func() {
		if current.Len() != 0 {
			tokens = append(tokens, current.String())
			current.Reset()
		}
	}
	for _, character := range output {
		if isModelCharacter(character) {
			current.WriteRune(character)
		} else {
			flush()
		}
	}
	flush()
	return tokens
}

func cutHarnessAffix(token, prefix, suffix string) (string, bool) {
	rest, found := strings.CutPrefix(token, prefix)
	if !found {
		return "", false
	}
	version, found := strings.CutSuffix(rest, suffix)
	if !found {
		return "", false
	}
	return version, true
}
