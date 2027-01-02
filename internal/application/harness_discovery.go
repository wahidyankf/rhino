// Discovery of the canonical harness sources in the tree.

package application

import (
	"fmt"
	"sort"
	"strings"
)

func harnessDiscover(tree Tree, decoded *harnessConfig, agentsRoot string) ([]harnessSource, string, bool) {
	instruction, reason, failed := harnessReadSource(tree, harnessRootInstruction, "instruction", "instruction", nil)
	if failed {
		return nil, reason, true
	}
	// Source ids cannot repeat: the instruction is the only `instruction` id,
	// agent ids carry the `agent/` prefix and skill ids the `skill/` prefix,
	// and each name is distinct because each path is.
	sources := []harnessSource{instruction}
	needs := harnessNeeds(decoded.profiles)
	if needs.agents {
		agents, reason, failed := harnessDiscoverAgents(tree, decoded.canonical, agentsRoot)
		if failed {
			return nil, reason, true
		}
		sources = append(sources, agents...)
	}
	if needs.skills {
		skills, reason, failed := harnessDiscoverSkills(tree, decoded.canonical)
		if failed {
			return nil, reason, true
		}
		sources = append(sources, skills...)
	}
	sort.Slice(sources, func(i, j int) bool { return sources[i].path < sources[j].path })
	return sources, "", false
}

// harnessDiscoverAgents reads each canonical agent: a Markdown file directly
// under the agents root, its README aside.
func harnessDiscoverAgents(tree Tree, canonical *harnessCanonical, agentsRoot string) ([]harnessSource, string, bool) {
	if canonical == nil || canonical.agents == nil {
		return nil, "harness: agent adapters require a canonical agent field declaration", true
	}
	var sources []harnessSource
	for _, path := range tree.Files() {
		relative, found := strings.CutPrefix(path, agentsRoot)
		if !found || !isHarnessAgentFile(relative) {
			continue
		}
		name := harnessSourceID(relative)
		source, reason, failed := harnessReadSource(tree, path, "agent/"+name, sourceAgent, canonical.agents)
		if failed {
			return nil, reason, true
		}
		if source.metadata != nil && source.metadata.name != name {
			return nil, fmt.Sprintf("canonical agent `%s` has a name that does not match its path", path), true
		}
		sources = append(sources, source)
	}
	return sources, "", false
}

// isHarnessAgentFile reports whether a path under the agents root names an
// agent.
func isHarnessAgentFile(relative string) bool {
	return strings.HasSuffix(relative, ".md") && !strings.ContainsRune(relative, '/') && relative != "README.md"
}

// harnessDiscoverSkills reads each canonical skill: a SKILL.md one directory
// under the skills root.
func harnessDiscoverSkills(tree Tree, canonical *harnessCanonical) ([]harnessSource, string, bool) {
	if canonical == nil || canonical.skills == nil {
		return nil, "harness: skill adapters require a canonical skill field declaration", true
	}
	shape := harnessSkillShape(canonical.skills)
	var sources []harnessSource
	for _, path := range tree.Files() {
		relative, found := strings.CutPrefix(path, harnessSkillsRoot)
		if !found || !strings.HasSuffix(relative, "/SKILL.md") || strings.Count(relative, "/") != 1 {
			continue
		}
		name := strings.TrimSuffix(relative, "/SKILL.md")
		source, reason, failed := harnessReadSource(tree, path, "skill/"+name, "skill", shape)
		if failed {
			return nil, reason, true
		}
		if source.metadata != nil && source.metadata.name != name {
			return nil, fmt.Sprintf("canonical skill `%s` has a name that does not match its path", path), true
		}
		sources = append(sources, source)
	}
	return sources, "", false
}

// harnessSkillShape adapts a canonical skill document to the shared shape
// interface: skills declare only name and description.
func harnessSkillShape(document *harnessCanonicalDocument) *harnessCanonicalAgent {
	return &harnessCanonicalAgent{name: document.name, description: document.description}
}

func harnessSourceID(path string) string {
	// Without a dot, CutLast leaves the whole path before the cut.
	id, _, _ := strings.CutLast(path, ".")
	return id
}

func harnessReadSource(tree Tree, path, ident, kind string, shape *harnessCanonicalAgent) (harnessSource, string, bool) {
	fail := func(reason string) (harnessSource, string, bool) { return harnessSource{}, reason, true }
	contents, readErr := tree.Read(path)
	if readErr != nil {
		switch readErr.Kind {
		case ReadMissing:
			return fail(fmt.Sprintf("canonical source `%s` is missing", path))
		case ReadNotText:
			return fail(fmt.Sprintf("canonical source `%s` holds non-text bytes", path))
		default:
			return fail(fmt.Sprintf("canonical source `%s` cannot be read: %s", path, readErr.Reason))
		}
	}
	source := harnessSource{id: ident, path: path, digest: harnessDigest(contents), kind: kind}
	if shape != nil {
		metadata, reason, failed := harnessParseMetadata(path, contents, shape)
		if failed {
			return fail(reason)
		}
		source.metadata = metadata
	}
	return source, "", false
}
