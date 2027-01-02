package application_test

import (
	"strings"
	"testing"

	"github.com/wahidyankf/rhino/internal/bdd/world"

	"github.com/wahidyankf/rhino/internal/application"
)

// TestWordBudgetRefusesABrokenScanOrAnEscapingSurface proves a word-budget run
// refuses rather than reporting a clean count when its exclusion list is
// malformed, or when a declared surface reaches a link that leaves the root.
func TestWordBudgetRefusesABrokenScanOrAnEscapingSurface(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name   string
		config string
		links  []application.TreeLink
		reason string
	}{
		{
			name:   "a scan section that is not a mapping refuses the exclusion list",
			config: wordBudgetBase + "      count: letters-and-digits\n      surfaces:\n        - glob: \"docs/**/*.md\"\n          fail: 1\nscan: 3\n",
			reason: "scan.exclude-directories names no directory",
		},
		{
			name:   "a surface that reaches a link leaving the root refuses as an escape",
			config: wordBudgetBase + "      count: letters-and-digits\n      surfaces:\n        - glob: \"linked/**/*.md\"\n          fail: 1\n",
			links:  []application.TreeLink{{Path: "linked", Kind: application.LinkOutside, Target: ""}},
			reason: "linked",
		},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			tree := newMemoryTree("/root")
			tree.files["repo-config.yml"] = testCase.config
			tree.files["docs/a.md"] = "one two three\n"
			tree.treeLinks = testCase.links
			outcome := world.Execute(tree, args("governance", "word-budget", "validate"), nil, world.Ports{})
			if outcome.ExitCode != 2 || !strings.Contains(outcome.Stdout+outcome.Stderr, testCase.reason) {
				t.Fatalf("expected refusal naming %q: %+v", testCase.reason, outcome)
			}
		})
	}
}
