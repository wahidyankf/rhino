// Quality-gate declaration rules that need no tree.

package application

import (
	"fmt"
	"slices"
	"strings"

	"github.com/wahidyankf/rhino/internal/application/config"
)

// declarationKey is the dotted policy path every declaration refusal names.
const declarationKey = "policies.governance.quality-gates"

// declarationRefusal prefixes a declaration reason the way a configuration
// read error reads: file, line, key, then reason.
func declarationRefusal(reason string) error {
	return fmt.Errorf("%s: %w: %s: %s", config.Path, errLine1, declarationKey, reason)
}

// qualityTextsUnique reports whether the headings, verdicts and retired
// inputs are non-empty and unique.
func qualityTextsUnique(policy *qualityGatesPolicy) bool {
	return uniqueText(policy.gateHeadings) && uniqueText(policy.propagationHeading) &&
		uniqueText(policy.verdicts) && !hasBlank(policy.retiredInputs)
}

// checkQualityFamilies requires unique simple family names, and simple
// agent names for each judge and repairer.
func checkQualityFamilies(gates []qualityGateFamily) error {
	families := make([]string, 0, len(gates))
	for _, gate := range gates {
		families = append(families, gate.family)
	}
	if !uniqueSimpleNames(families) {
		return declarationRefusal("every `gates[].family` must be a unique simple name")
	}
	for _, gate := range gates {
		if gate.hasJudge && !isLayerSimpleName(gate.judge) || gate.hasFixer && !isLayerSimpleName(gate.repairer) {
			return declarationRefusal("every `gates[].judge` and `gates[].repairer` must be a simple agent name")
		}
	}
	return nil
}

// uniqueSimpleNames answers whether every name is a simple name exactly once.
func uniqueSimpleNames(names []string) bool {
	seen := map[string]bool{}
	for _, name := range names {
		if !isLayerSimpleName(name) || seen[name] {
			return false
		}
		seen[name] = true
	}
	return true
}

// containsName answers whether a declared list names a value.
func containsName(names []string, value string) bool {
	return slices.Contains(names, value)
}

// uniqueText answers whether every value is non-blank exactly once.
func uniqueText(values []string) bool {
	if len(values) == 0 {
		return false
	}
	seen := map[string]bool{}
	for _, value := range values {
		if strings.TrimSpace(value) == "" || seen[value] {
			return false
		}
		seen[value] = true
	}
	return true
}

// hasBlank answers whether any value is blank.
func hasBlank(values []string) bool {
	for _, value := range values {
		if strings.TrimSpace(value) == "" {
			return true
		}
	}
	return false
}
