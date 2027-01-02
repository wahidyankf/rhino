// Harness planning and profile rules: what a profile may declare and where it writes.

package application

import (
	"fmt"
	"strings"
)

// harnessPlan renders, without writing, every adapter family the
// configuration declares. Semantic loss happens here, before any store is
// referenced.
type harnessPlanResult struct {
	transaction AdapterTransaction
	desired     map[string]string
	warnings    []string
}

// harnessInputs is what a plan renders from: the declared families and the canonical sources.
type harnessInputs struct {
	roots       []string
	staticExact []string
	sources     []harnessSource
}

// harnessExactAgentPaths merges per-agent exact outputs into the exact set:
// every desired file outside every family root is an individually managed
// file. Family files stay under their roots; instruction files are the
// static exact set. The remainder is the exact agent set.
func harnessExactAgentPaths(desired map[string]string, roots, staticExact []string) []string {
	exactPaths := append([]string(nil), staticExact...)
	for path := range desired {
		if !harnessUnderRoots(path, roots) && !containsHarnessPath(exactPaths, path) {
			exactPaths = append(exactPaths, path)
		}
	}
	return exactPaths
}

// validateHarnessProfiles checks every adapter family declaration before any
// file is read. It returns the family roots and the static exact set.
func validateHarnessProfiles(decoded *harnessConfig) ([]string, []string, string, bool) {
	fail := func(reason string) ([]string, []string, string, bool) {
		return nil, nil, reason, true
	}
	if reason := harnessCanonicalReason(decoded); reason != "" {
		return fail(reason)
	}
	seen := map[string]bool{}
	paths := &harnessOutputPaths{roots: nil, exact: nil}
	for index := range decoded.profiles {
		if reason := paths.validateProfile(decoded, &decoded.profiles[index], seen); reason != "" {
			return fail(reason)
		}
	}
	normalizedRoots, err := harnessAdapterRoots(paths.roots)
	if err != nil {
		return fail("harness: " + err.Error())
	}
	normalizedExact, err := harnessExactPaths(normalizedRoots, paths.exact)
	if err != nil {
		return fail("harness: " + err.Error())
	}
	return normalizedRoots, normalizedExact, "", false
}

// harnessCanonicalNeeds names the canonical declarations the profiles need.
type harnessCanonicalNeeds struct {
	agents     bool
	skills     bool
	dispatches bool
}

// harnessNeeds gathers what the profiles' adapters need declared.
func harnessNeeds(profiles []harnessProfile) harnessCanonicalNeeds {
	needs := harnessCanonicalNeeds{agents: false, skills: false, dispatches: false}
	for _, profile := range profiles {
		needs.agents = needs.agents || profile.agentAdapter != nil
		needs.skills = needs.skills || profile.skillAdapter != nil
		needs.dispatches = needs.dispatches || profile.agentAdapter != nil && profile.agentAdapter.dispatches != nil
	}
	return needs
}

// harnessCanonicalReason refuses an adapter whose canonical field declaration
// is missing.
func harnessCanonicalReason(decoded *harnessConfig) string {
	needs := harnessNeeds(decoded.profiles)
	var agents *harnessCanonicalAgent
	var skills *harnessCanonicalDocument
	if decoded.canonical != nil {
		agents, skills = decoded.canonical.agents, decoded.canonical.skills
	}
	switch {
	case needs.agents && agents == nil:
		return "harness: agent adapters require a canonical agent field declaration"
	case needs.dispatches && (agents == nil || agents.dispatches == nil):
		return "harness: a dispatches adapter key requires a canonical dispatches field declaration"
	case needs.skills && skills == nil:
		return "harness: skill adapters require a canonical skill field declaration"
	}
	return ""
}

// harnessOutputPaths gathers the adapter roots and the exact output paths the
// profiles declare.
type harnessOutputPaths struct {
	roots []string
	exact []string
}

// validateProfile checks one profile's id, adapters and requirement axes, and
// gathers its output paths.
func (paths *harnessOutputPaths) validateProfile(decoded *harnessConfig, profile *harnessProfile, seen map[string]bool) string {
	if reason := harnessProfileIdentityReason(profile, seen); reason != "" {
		return reason
	}
	unsupported := harnessRequirements{}
	if profile.unsupported != nil {
		if profile.agentAdapter == nil {
			return fmt.Sprintf("profile `%s` declares unsupported requirements without an agent adapter", profile.id)
		}
		unsupported = *profile.unsupported
	}
	if reason := paths.addAdapters(profile); reason != "" {
		return reason
	}
	return harnessProfileAxesReason(&decoded.requirements, profile, &unsupported)
}

// harnessProfileIdentityReason refuses an empty, repeated or reserved id.
func harnessProfileIdentityReason(profile *harnessProfile, seen map[string]bool) string {
	if strings.TrimSpace(profile.id) == "" {
		return "harness: an adapter profile has an empty id"
	}
	if seen[profile.id] {
		return fmt.Sprintf("harness: duplicated adapter profile `%s`", profile.id)
	}
	seen[profile.id] = true
	if profile.machineLocal && profile.id == keyTier {
		return "harness: a profile id of `tier` is reserved when the harness `machine-local` group is declared"
	}
	return ""
}

// addAdapters checks the profile's native adapters and gathers their paths;
// a profile must declare at least one.
func (paths *harnessOutputPaths) addAdapters(profile *harnessProfile) string {
	if profile.agentAdapter == nil && profile.skillAdapter == nil && profile.instructionAdapter == nil {
		return fmt.Sprintf("profile `%s` declares no native adapter representation", profile.id)
	}
	if profile.agentAdapter != nil {
		if reason := paths.addAgentAdapter(profile); reason != "" {
			return reason
		}
	}
	if profile.skillAdapter != nil {
		root, reason, failed := validateHarnessAdapter(profile.id, profile.skillAdapter, false)
		if failed {
			return reason
		}
		paths.roots = append(paths.roots, root)
	}
	if profile.instructionAdapter != nil {
		return paths.addInstructionAdapter(profile)
	}
	return ""
}

// addAgentAdapter checks the agent adapter. An exact path names one output
// file; a pattern names a root.
func (paths *harnessOutputPaths) addAgentAdapter(profile *harnessProfile) string {
	if isExactHarnessAgentPattern(profile.agentAdapter.path) {
		if reason, failed := validateHarnessAdapterFields(profile.id, profile.agentAdapter, true); failed {
			return reason
		}
		return ""
	}
	root, reason, failed := validateHarnessAdapter(profile.id, profile.agentAdapter, true)
	if failed {
		return reason
	}
	paths.roots = append(paths.roots, root)
	return ""
}

// addInstructionAdapter checks the instruction adapter's path and route.
func (paths *harnessOutputPaths) addInstructionAdapter(profile *harnessProfile) string {
	adapter := profile.instructionAdapter
	path, ok := normalHarnessPath(adapter.path)
	if !ok || path != adapter.path || path == harnessRootInstruction || strings.HasPrefix(path, ".agents/") {
		return fmt.Sprintf("profile `%s` has an invalid instruction adapter path", profile.id)
	}
	if reason, failed := validateHarnessRoute(profile.id, adapter.route); failed {
		return reason
	}
	paths.exact = append(paths.exact, path)
	return ""
}

// harnessProfileAxesReason checks that the profile answers every declared
// requirement, and declares no item both supported and unsupported.
func harnessProfileAxesReason(required *harnessRequirements, profile *harnessProfile, unsupported *harnessRequirements) string {
	for _, axis := range []struct {
		name        string
		required    []string
		support     []string
		unsupported []string
	}{
		{"capability", required.capabilities, profile.supports.capabilities, nil},
		{"grant", required.grants, profile.supports.grants, unsupported.grants},
		{"denial", required.denials, profile.supports.denials, unsupported.denials},
		{"constraint", required.constraints, profile.supports.constraints, unsupported.constraints},
		{keyRoute, required.routes, profile.supports.routes, nil},
		{"identity", required.identities, profile.supports.identities, nil},
	} {
		for _, item := range axis.unsupported {
			if containsHarnessString(axis.support, item) {
				return fmt.Sprintf("profile `%s` declares %s `%s` both supported and unsupported", profile.id, axis.name, item)
			}
		}
		// A requirement the profile declares unsupported is answered: its agents are not rendered there.
		satisfied := append(append([]string(nil), axis.support...), axis.unsupported...)
		if reason, failed := requireHarnessAxis(profile.id, axis.name, axis.required, satisfied); failed {
			return reason
		}
	}
	return ""
}
