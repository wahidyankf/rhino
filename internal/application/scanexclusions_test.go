package application_test

import (
	"maps"
	"strings"
	"testing"

	"github.com/wahidyankf/rhino/internal/bdd/world"
)

func scanExclusionTree(config string, files map[string]string) *memoryTree {
	tree := newMemoryTree("/root")
	tree.files["repo-config.yml"] = config
	maps.Copy(tree.files, files)
	return tree
}

const scanExcluded = "schema: rhino/repo-config/v2\nscan:\n  exclude-directories: [generated]\n"

func TestScanExcludedDirectoryIsNotScanned(t *testing.T) {
	t.Parallel()

	for _, tc := range scanExcludedDirectoryIsNotScannedCases() {
		if outcome := world.Execute(scanExclusionTree(tc.config, tc.files), args(tc.command...), nil, world.Ports{}); outcome.ExitCode != 0 {
			t.Fatalf("shared exclusion did not silence %s: %+v", tc.name, outcome)
		}
	}
}

// scanExclusionCase is one validator a shared scan exclusion must silence.
type scanExclusionCase struct {
	name    string
	config  string
	files   map[string]string
	command []string
}

// scanExcludedDirectoryIsNotScannedCases lists the cases
// TestScanExcludedDirectoryIsNotScanned checks.
func scanExcludedDirectoryIsNotScannedCases() []scanExclusionCase {
	return []scanExclusionCase{
		{
			name:    "internal-link",
			config:  scanExcluded + "policies:\n  markdown:\n    internal-link:\n      exclude-sources: []\n",
			files:   map[string]string{"generated/broken.md": "[missing](missing.md)\n"},
			command: []string{"md", "internal-link", "validate"},
		},
		{
			name:    "mermaid",
			config:  scanExcluded + "policies:\n  markdown:\n    mermaid:\n      node-label-graphemes: 4\n      edge-label-graphemes: 3\n      fill-colors: [\"#FFFFFF\"]\n      edge-colors: [\"#000000\"]\n      text-colors: [\"#000000\"]\n      authoring-rule: plain-text\n",
			files:   map[string]string{"generated/diagram.md": "```mermaid\nflowchart LR\nA --> B\n```\n"},
			command: []string{"md", "mermaid", "validate"},
		},
		{
			name:    "frontmatter",
			config:  scanExcluded + "policies:\n  markdown:\n    frontmatter:\n      surfaces:\n        - glob: \"**/*.md\"\n          require: [title]\n",
			files:   map[string]string{"generated/page.md": "# no front matter\n"},
			command: []string{"md", "frontmatter", "validate"},
		},
		{
			name:    "heading-hierarchy",
			config:  scanExcluded + "policies:\n  markdown:\n    heading-hierarchy:\n      surfaces:\n        - glob: \"**/*.md\"\n      single-h1: true\n      max-level-jump: 1\n",
			files:   map[string]string{"generated/page.md": "## no level one\n"},
			command: []string{"md", "heading-hierarchy", "validate"},
		},
		{
			name:    "metadata",
			config:  scanExcluded + "policies:\n  markdown:\n    metadata:\n      surfaces:\n        - glob: \"**/*.md\"\n          schema: governance\n",
			files:   map[string]string{"generated/page.md": "# no front matter\n"},
			command: []string{"metadata", "validate"},
		},
		{
			name:    "naming",
			config:  scanExcluded + "policies:\n  markdown:\n    naming:\n      surfaces:\n        - glob: \"**/*.md\"\n          style: kebab-case\n      exempt: []\n",
			files:   map[string]string{"generated/BADNAME.md": "# shouty\n"},
			command: []string{"md", "naming", "validate"},
		},
		{
			name:    "emoji",
			config:  scanExcluded + "policies:\n  conventions:\n    emoji:\n      prohibited:\n        - glob: \"**/*.md\"\n",
			files:   map[string]string{"generated/mood.md": "a \U0001F600 moment\n"},
			command: []string{"convention", "emoji", "validate"},
		},
	}
}

func TestScanExcludedDirectoryIsNeverRead(t *testing.T) {
	t.Parallel()

	config := scanExcluded + "policies:\n  markdown:\n    internal-link:\n      exclude-sources: []\n"
	tree := scanExclusionTree(config, map[string]string{
		"docs/a.md":         "# clean\n",
		"generated/dark.md": "[missing](missing.md)\n",
	})
	tree.unreadable["generated/dark.md"] = true
	if outcome := world.Execute(tree, args("md", "internal-link", "validate"), nil, world.Ports{}); outcome.ExitCode != 0 {
		t.Fatalf("unreadable shared-excluded file refused the run: %+v", outcome)
	}
}

func TestScanExclusionMatchesDirectoryNamesOnly(t *testing.T) {
	t.Parallel()

	config := scanExcluded + "policies:\n  markdown:\n    internal-link:\n      exclude-sources: []\n"
	// A file merely named like the directory, a sibling with a shared
	// prefix, and a differently-cased directory are all still scanned:
	// the oracle matches exact directory names at any depth.
	tree := scanExclusionTree(config, map[string]string{
		"generated":                     "[missing](missing.md)\n",
		"generated-docs/a.md":           "[missing](missing.md)\n",
		"Generated/case.md":             "[missing](missing.md)\n",
		"docs/nested/generated/deep.md": "[missing](missing.md)\n",
	})
	outcome := world.Execute(tree, args("md", "internal-link", "validate"), nil, world.Ports{})
	if outcome.ExitCode != 1 {
		t.Fatalf("expected findings outside the excluded directory: %+v", outcome)
	}
	for _, want := range []string{"generated-docs/a.md", "Generated/case.md"} {
		if !strings.Contains(outcome.Stderr, want) {
			t.Fatalf("stderr misses still-scanned %q: %+v", want, outcome)
		}
	}
	if strings.Contains(outcome.Stderr, "nested/generated/deep.md") {
		t.Fatalf("nested excluded directory was scanned: %+v", outcome)
	}
}

func TestMermaidDeclaredExcludeReplacesSharedExclusions(t *testing.T) {
	t.Parallel()

	config := scanExcluded + "policies:\n  markdown:\n    mermaid:\n      node-label-graphemes: 4\n      edge-label-graphemes: 3\n      fill-colors: [\"#FFFFFF\"]\n      edge-colors: [\"#000000\"]\n      text-colors: [\"#000000\"]\n      authoring-rule: plain-text\n      exclude: [\"other/**\"]\n"
	// The validator list replaces the shared one: a diagram under the
	// shared-excluded directory is inspected again, while the declared
	// exclusion stays silent.
	tree := scanExclusionTree(config, map[string]string{
		"generated/diagram.md": "```mermaid\nflowchart LR\nA --> B\n```\n",
		"other/skipped.md":     "```mermaid\nflowchart LR\nA --> B\n```\n",
	})
	outcome := world.Execute(tree, args("md", "mermaid", "validate"), nil, world.Ports{})
	if outcome.ExitCode != 1 {
		t.Fatalf("declared mermaid exclude did not replace the shared one: %+v", outcome)
	}
	if !strings.Contains(outcome.Stderr, "generated/diagram.md") {
		t.Fatalf("shared-excluded file was not re-inspected: %+v", outcome)
	}
	if strings.Contains(outcome.Stderr, "other/skipped.md") {
		t.Fatalf("declared mermaid exclusion was not honoured: %+v", outcome)
	}
}
