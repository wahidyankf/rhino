// Selection among the discovered harness sources.

package application

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"slices"
)

func harnessDigest(contents string) string {
	sum := sha256.Sum256([]byte(contents))
	return hex.EncodeToString(sum[:])
}

// A selection naming an agent with no canonical source fails closed, rather
// than rendering fewer agents than the repository asked for.
func requireHarnessSelectedSources(profile *harnessProfile, sources []harnessSource) (string, bool) {
	for _, name := range harnessAgentSelectionOf(profile) {
		found := false
		for _, source := range sources {
			if harnessSourceAgentName(&source) == name {
				found = true
				break
			}
		}
		if !found {
			return fmt.Sprintf("profile `%s` selects agent `%s` with no canonical source", profile.id, name), true
		}
	}
	return "", false
}

// Every canonical agent names a tier when the canonical shape declares a
// tier field, and every profile with a `tiers` block declares each tier its
// rendered agents name. A profile without a `tiers` block maps no tier, so
// it is exempt; an explicitly empty mapping is a declaration like any other.
func requireHarnessDeclaredTiers(decoded *harnessConfig, sources []harnessSource) (string, bool) {
	if decoded.canonical != nil && decoded.canonical.agents != nil && decoded.canonical.agents.tier != nil {
		tierField := *decoded.canonical.agents.tier
		for _, source := range sources {
			if source.kind == sourceAgent && harnessSourceAgentTier(&source) == "" {
				return fmt.Sprintf("harness-tier-missing: canonical agent `%s` declares no tier in its `%s` field", source.path, tierField), true
			}
		}
	}
	for index := range decoded.profiles {
		if reason := harnessUndeclaredTier(&decoded.profiles[index], sources); reason != "" {
			return reason, true
		}
	}
	return "", false
}

// harnessUndeclaredTier refuses an agent this profile renders whose tier the
// profile does not declare. A profile with no tiers or no agent adapter
// checks none.
func harnessUndeclaredTier(profile *harnessProfile, sources []harnessSource) string {
	if profile.agentAdapter == nil || len(profile.tiers) == 0 {
		return ""
	}
	for _, source := range harnessSelectedSources(profile, sources) {
		tier := harnessSourceAgentTier(&source)
		if _, declared := profile.tiers[tier]; tier != "" && !declared {
			return fmt.Sprintf("harness-tier-undeclared: profile `%s` declares no tier `%s` for canonical agent `%s`", profile.id, tier, source.path)
		}
	}
	return ""
}

// harnessSourceAgentTier is a canonical agent's tier; every other source
// kind has none.
func harnessSourceAgentTier(source *harnessSource) string {
	if source.kind != sourceAgent || source.metadata == nil || source.metadata.tier == nil {
		return ""
	}
	return *source.metadata.tier
}

// The sources one profile renders: every source, less any canonical agent
// its agent adapter does not select and any agent that needs a requirement the
// profile declares unsupported. Both of the profile's catalogs read this set.
func harnessSelectedSources(profile *harnessProfile, sources []harnessSource) []harnessSource {
	chosen := harnessChosenSources(profile, sources)
	if profile.unsupported == nil {
		return chosen
	}
	rendered := make([]harnessSource, 0, len(chosen))
	for _, source := range chosen {
		if harnessGap(profile, &source) == "" {
			rendered = append(rendered, source)
		}
	}
	return rendered
}

// harnessChosenSources is every source less the agents the adapter's own
// selection leaves out.
func harnessChosenSources(profile *harnessProfile, sources []harnessSource) []harnessSource {
	selection := harnessAgentSelectionOf(profile)
	if selection == nil {
		return sources
	}
	selected := make([]harnessSource, 0, len(sources))
	for _, source := range sources {
		if name := harnessSourceAgentName(&source); name != "" {
			keep := slices.Contains(selection, name)
			if !keep {
				continue
			}
		}
		selected = append(selected, source)
	}
	return selected
}

// harnessAgentSelectionOf returns the agent names a profile's agent adapter
// selects, or nil when it declares none.
func harnessAgentSelectionOf(profile *harnessProfile) []string {
	if profile.agentAdapter == nil || profile.agentAdapter.agents == nil {
		return nil
	}
	return *profile.agentAdapter.agents
}

// harnessSourceAgentName is a canonical agent's name; every other source
// kind has none.
func harnessSourceAgentName(source *harnessSource) string {
	if source.kind != sourceAgent || source.metadata == nil {
		return ""
	}
	return source.metadata.name
}
