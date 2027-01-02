package application_test

import (
	"strings"
	"testing"

	"github.com/wahidyankf/rhino/internal/bdd/world"
)

// TestLayersRefusesAMalformedPolicy proves each malformed layer declaration
// refuses the run with the reason its decoder names, before any file is read.
func TestLayersRefusesAMalformedPolicy(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name   string
		fields string
		reason string
	}{
		{
			name:   "an unknown layer key refuses rather than being ignored",
			fields: "      bogus: x\n",
			reason: "policies.governance.layers names unknown key `bogus`",
		},
		{
			name:   "a root that is not a string names no layer root",
			fields: "      root: [1]\n",
			reason: "layers.root names no layer root",
		},
		{
			name:   "an order that is not a list names no layer order",
			fields: "      order: x\n",
			reason: "layers.order names no layer order",
		},
		{
			name:   "an order item that is not a string names no layer",
			fields: "      order: [1]\n",
			reason: "layers.order names no layer",
		},
		{
			name:   "categories that are not a mapping name no categories",
			fields: "      categories: x\n",
			reason: "layers.categories names no categories",
		},
		{
			name:   "a layer whose categories are not a list names no categories",
			fields: "      categories:\n        domain: x\n",
			reason: "layers.categories names no categories",
		},
		{
			name:   "a category that is not a string names no category",
			fields: "      categories:\n        domain: [1]\n",
			reason: "layers.categories names no category",
		},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			tree := newMemoryTree("/root")
			tree.files["repo-config.yml"] = "schema: rhino/repo-config/v2\npolicies:\n  governance:\n    layers:\n" + testCase.fields
			outcome := world.Execute(tree, args("governance", "layers", "validate"), nil, world.Ports{})
			if outcome.ExitCode != 2 || !strings.Contains(outcome.Stdout+outcome.Stderr, testCase.reason) {
				t.Fatalf("expected refusal naming %q: %+v", testCase.reason, outcome)
			}
		})
	}
}

// TestInternalLinkWithoutExcludedSourcesStillChecksEveryLink proves an
// internal-link policy that declares no exclusion list excludes nothing, so a
// broken link is still reported.
func TestInternalLinkWithoutExcludedSourcesStillChecksEveryLink(t *testing.T) {
	t.Parallel()

	tree := newMemoryTree("/root")
	tree.files["repo-config.yml"] = "schema: rhino/repo-config/v2\npolicies:\n  markdown:\n    internal-link: {}\n"
	tree.files["docs/a.md"] = "# A\n\nSee [Missing](missing.md).\n"
	outcome := world.Execute(tree, args("md", "internal-link", "validate"), nil, world.Ports{})
	if outcome.ExitCode != 1 || !strings.Contains(outcome.Stdout+outcome.Stderr, "docs/a.md") {
		t.Fatalf("broken link not reported with no exclusions declared: %+v", outcome)
	}
}

// TestInternalLinkRefusesAMalformedExclusionList proves an exclusion list that
// is not a list refuses rather than excluding nothing silently.
func TestInternalLinkRefusesAMalformedExclusionList(t *testing.T) {
	t.Parallel()

	tree := newMemoryTree("/root")
	tree.files["repo-config.yml"] = "schema: rhino/repo-config/v2\npolicies:\n  markdown:\n    internal-link:\n      exclude-sources: x\n"
	outcome := world.Execute(tree, args("md", "internal-link", "validate"), nil, world.Ports{})
	if outcome.ExitCode != 2 || !strings.Contains(outcome.Stdout+outcome.Stderr, "md-internal-link.exclude-sources names no glob") {
		t.Fatalf("malformed exclusion list not refused: %+v", outcome)
	}
}

// TestInternalLinkLinkShapes proves a link destination is judged as a relative
// path unless it carries a URI scheme, and a code span left open does not hide
// the link that follows it from the check.
func TestInternalLinkLinkShapes(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name     string
		text     string
		exitCode int
		contains string
	}{
		{
			name:     "a destination whose scheme holds an underscore is a relative path, and is broken",
			text:     "# A\n\nSee [Under](a_b:c.md).\n",
			exitCode: 1,
			contains: "a_b:c.md",
		},
		{
			name:     "a destination whose scheme starts with a digit is a relative path, and is broken",
			text:     "# A\n\nSee [Digit](1abc:c.md).\n",
			exitCode: 1,
			contains: "1abc:c.md",
		},
		{
			name:     "a destination with an empty scheme is a relative path, and is broken",
			text:     "# A\n\nSee [Empty](:c.md).\n",
			exitCode: 1,
			contains: ":c.md",
		},
		{
			name:     "a link after an unclosed code span is still checked",
			text:     "# A\n\n`open [Missing](missing.md)\n",
			exitCode: 1,
			contains: "missing.md",
		},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			tree := newMemoryTree("/root")
			tree.files["repo-config.yml"] = "schema: rhino/repo-config/v2\npolicies:\n  markdown:\n    internal-link: {}\n"
			tree.files["docs/a.md"] = testCase.text
			outcome := world.Execute(tree, args("md", "internal-link", "validate"), nil, world.Ports{})
			if outcome.ExitCode != testCase.exitCode || !strings.Contains(outcome.Stdout+outcome.Stderr, testCase.contains) {
				t.Fatalf("expected exit %d naming %q: %+v", testCase.exitCode, testCase.contains, outcome)
			}
		})
	}
}

// TestInternalLinkSkipsAFileThatVanishedAfterListing proves a markdown file the
// walk listed and the read found gone is skipped, neither accused nor refused.
func TestInternalLinkSkipsAFileThatVanishedAfterListing(t *testing.T) {
	t.Parallel()

	tree := newMemoryTree("/root")
	tree.files["repo-config.yml"] = "schema: rhino/repo-config/v2\npolicies:\n  markdown:\n    internal-link: {}\n"
	tree.files["docs/gone.md"] = "See [Missing](missing.md).\n"
	tree.vanished["docs/gone.md"] = true
	outcome := world.Execute(tree, args("md", "internal-link", "validate"), nil, world.Ports{})
	if outcome.ExitCode != 0 {
		t.Fatalf("a vanished file refused or was accused: %+v", outcome)
	}
}
