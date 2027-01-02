package internal_test

import (
	"fmt"
	"maps"
	"regexp"
	"slices"
	"testing"

	"github.com/wahidyankf/rhino/internal/application"
)

// Some gates name directories by pattern, so a package that moves can leave a
// gate with nothing to judge, and the gate stays green. These checkers hold the
// patterns to the layout; gates_integration_test.go reads the real
// configuration. The coverage set is judged with the architecture rules.

// clockRuleGaps judges the path-except pattern of the core-clock lint rule. The
// rule is reported only where the pattern matches, so it must match every core
// file and no file outside the core.
func clockRuleGaps(pattern string, core, outer []string) []string {
	expression, err := regexp.Compile(pattern)
	if err != nil {
		return []string{fmt.Sprintf("core-clock pattern %q does not compile: %v", pattern, err)}
	}
	var gaps []string
	for _, file := range core {
		if !expression.MatchString(file) {
			gaps = append(gaps, "core-clock does not judge "+file)
		}
	}
	for _, file := range outer {
		if expression.MatchString(file) {
			gaps = append(gaps, "core-clock judges "+file+", which may read the clock")
		}
	}
	return gaps
}

// targetCoreFiles names a file at and below the domain and application of every
// context of the target layout.
func targetCoreFiles() []string {
	parts := []string{"domain", "application"}
	files := make([]string, 0, 2*len(parts)*len(contexts()))
	for _, context := range contexts() {
		for _, part := range parts {
			root := rulesDirectory + "/" + context + "/" + part
			files = append(files, root+"/planted.go", root+"/below/planted.go")
		}
	}
	return files
}

// outerFiles names files outside the core, which the clock rule must not judge.
func outerFiles() []string {
	return []string{
		"cmd/rhino/planted.go", "internal/platform/cli/planted.go", "internal/platform/host/planted.go",
		"internal/gate/adapters/inbound/planted.go", "internal/gate/adapters/outbound/planted.go",
		"internal/adapters/cli/planted.go", "internal/adapters/runtime/planted.go", "internal/bootstrap/planted.go",
	}
}

// levelGaps returns each file that the behaviour level globs do not count at
// exactly the one level wanted names for it.
func levelGaps(levels map[string][]string, wanted map[string]string) []string {
	var gaps []string
	for _, file := range slices.Sorted(maps.Keys(wanted)) {
		var counted []string
		for _, level := range slices.Sorted(maps.Keys(levels)) {
			if slices.ContainsFunc(levels[level], func(glob string) bool {
				matched, err := application.Match(glob, file)
				return err == nil && matched
			}) {
				counted = append(counted, level)
			}
		}
		if !slices.Equal(counted, []string{wanted[file]}) {
			gaps = append(gaps, fmt.Sprintf("%s counts at %v, want %s", file, counted, wanted[file]))
		}
	}
	return gaps
}

// plantedBindings names a binding file in every place the target layout holds
// one, with the level it counts at. A step or world package holds no suite, so
// none is named there.
func plantedBindings() map[string]string {
	wanted := map[string]string{
		"internal/platform/cli/a_test.go":       "unit",
		"internal/platform/host/a_test.go":      "unit",
		"internal/bdd/unit/a_test.go":           "unit",
		"internal/bdd/unit/below/a_test.go":     "unit",
		"internal/bdd/integration/a_test.go":    "integration",
		"internal/bdd/integration/b/a_test.go":  "integration",
		"internal/arch_test.go":                 "unit",
		"cmd/rhino/a_test.go":                   "unit",
		"scripts/lib/publicsafety/a_test.go":    "unit",
		"tests/bdd/vault/a_test.go":             "integration",
		"tests/e2e/publicsafety/a_test.go":      "e2e",
		"internal/application/config/a_test.go": "unit",
	}
	for _, context := range contexts() {
		for _, part := range []string{"domain", "application", "adapters/inbound", "adapters/outbound"} {
			wanted[rulesDirectory+"/"+context+"/"+part+"/a_test.go"] = "unit"
		}
	}
	return wanted
}

func TestClockRuleGapsReportAPatternThatMissesAContextOrJudgesAnAdapter(t *testing.T) {
	t.Parallel()
	core := []string{"internal/domain/a.go", "internal/gate/domain/a.go"}
	outer := []string{"internal/gate/adapters/outbound/a.go"}
	cases := []struct {
		pattern string
		want    []string
	}{
		{`(^|/)internal/([^/]+/)?(domain|application)/`, nil},
		{`(^|/)internal/(domain|application)/`, []string{"core-clock does not judge internal/gate/domain/a.go"}},
		{`(^|/)internal/`, []string{"core-clock judges internal/gate/adapters/outbound/a.go, which may read the clock"}},
	}
	for _, c := range cases {
		if got := clockRuleGaps(c.pattern, core, outer); !slices.Equal(got, c.want) {
			t.Errorf("clockRuleGaps(%q) = %q, want %q", c.pattern, got, c.want)
		}
	}
	if got := clockRuleGaps("(", core, outer); len(got) != 1 {
		t.Errorf("a pattern that does not compile reported %q", got)
	}
}

func TestLevelGapsReportAnIntegrationBindingCountedAsUnitAndALostOne(t *testing.T) {
	t.Parallel()
	levels := map[string][]string{"unit": {"internal/**/*_test.go"}, "integration": {"internal/bdd/integration/**/*_test.go"}}
	wanted := map[string]string{
		"internal/bdd/integration/a_test.go": "integration",
		"internal/gate/domain/a_test.go":     "unit",
		"cmd/rhino/a_test.go":                "unit",
	}
	want := []string{
		"cmd/rhino/a_test.go counts at [], want unit",
		"internal/bdd/integration/a_test.go counts at [integration unit], want integration",
	}
	if got := levelGaps(levels, wanted); !slices.Equal(got, want) {
		t.Errorf("gaps = %q, want %q", got, want)
	}
}
