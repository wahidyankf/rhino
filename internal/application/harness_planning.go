// Harness planning over the inspected tree.

package application

import (
	"fmt"
	"slices"
	"strings"
)

// harnessGather checks the declarations and reads the canonical sources. A
// refusal returns empty inputs, never nil.
func harnessGather(decoded *harnessConfig, tree Tree) (*harnessInputs, string, bool) {
	inputs := &harnessInputs{}
	if len(decoded.profiles) == 0 {
		return inputs, "harness: at least one adapter profile is required", true
	}
	roots, staticExact, reason, failed := validateHarnessProfiles(decoded)
	if failed {
		return inputs, reason, true
	}
	agentsRoot, reason, failed := harnessAgentsRoot(decoded)
	if failed {
		return inputs, reason, true
	}
	if reason = harnessMissingAgentsRoot(decoded, tree, agentsRoot); reason != "" {
		return inputs, reason, true
	}
	sources, reason, failed := harnessDiscover(tree, decoded, agentsRoot)
	if failed {
		return inputs, reason, true
	}
	for index := range decoded.profiles {
		if reason, failed := requireHarnessSelectedSources(&decoded.profiles[index], sources); failed {
			return inputs, reason, true
		}
	}
	if reason, failed := requireHarnessDeclaredTiers(decoded, sources); failed {
		return inputs, reason, true
	}
	inputs.roots, inputs.staticExact, inputs.sources = roots, staticExact, sources
	return inputs, "", false
}

// harnessMissingAgentsRoot refuses a declared agents root the repository does
// not hold: refusing it here keeps generation from writing adapters for an
// empty discovery. An omitted root keeps the historical tree, which every
// existing repository already holds, so no existence check applies there.
func harnessMissingAgentsRoot(decoded *harnessConfig, tree Tree, agentsRoot string) string {
	if decoded.agentsRoot == nil {
		return ""
	}
	if slices.ContainsFunc(tree.Files(), func(path string) bool { return strings.HasPrefix(path, agentsRoot) }) {
		return ""
	}
	return fmt.Sprintf("canonical agents root `%s` is missing", strings.TrimSuffix(agentsRoot, "/"))
}

// harnessPlan renders the gathered inputs. A refusal returns the plan so
// far, never nil.
func harnessPlan(decoded *harnessConfig, inputs *harnessInputs, tree Tree, models ModelResolver, recordOnly bool) (*harnessPlanResult, string, bool) {
	plan := &harnessPlanResult{desired: map[string]string{}}
	for i := range decoded.profiles {
		profile := &decoded.profiles[i]
		// Validation keeps the model each binding recorded and never starts
		// the declared command; generation resolves through the one boundary
		// that may start it.
		var modelsResolved harnessResolvedModels
		if recordOnly {
			modelsResolved = resolveHarnessRecorded(profile, tree)
		} else {
			modelsResolved = resolveHarnessModels(profile, tree, models, harnessOverriddenTiers(profile, inputs.sources), &plan.warnings)
		}
		if reason, failed := renderHarnessProfile(profile, inputs.sources, modelsResolved, plan.desired); failed {
			return plan, reason, true
		}
	}
	normalizedExact, err := harnessExactPaths(inputs.roots, harnessExactAgentPaths(plan.desired, inputs.roots, inputs.staticExact))
	if err != nil {
		return plan, "harness: " + err.Error(), true
	}
	files := make([]AdapterFile, 0, len(plan.desired))
	for _, path := range sortedHarnessMapKeys(plan.desired) {
		files = append(files, AdapterFile{Path: path, Contents: plan.desired[path]})
	}
	plan.transaction = AdapterTransaction{Roots: inputs.roots, ExactPaths: normalizedExact, Files: files}
	return plan, "", false
}
