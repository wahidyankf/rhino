// Integration level: this file reads the real source tree, so the default build omits it (see .golangci.yml).

//go:build integration

package internal_test

import (
	"maps"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"

	"github.com/wahidyankf/rhino/internal/application/config"
)

// clockPatterns returns the path-except pattern of each core-clock lint rule.
func clockPatterns(t *testing.T) []string {
	t.Helper()
	var configuration struct {
		Linters struct {
			Exclusions struct {
				Rules []struct {
					PathExcept string `yaml:"path-except"`
					Text       string `yaml:"text"`
				} `yaml:"rules"`
			} `yaml:"exclusions"`
		} `yaml:"linters"`
	}
	if err := yaml.Unmarshal(readModuleFile(t, ".golangci.yml"), &configuration); err != nil {
		t.Fatalf("decode the lint configuration: %v", err)
	}
	var patterns []string
	for _, rule := range configuration.Linters.Exclusions.Rules {
		if rule.Text == "core-clock" && rule.PathExcept != "" {
			patterns = append(patterns, rule.PathExcept)
		}
	}
	return patterns
}

func TestRealTreeClockRuleJudgesEveryCore(t *testing.T) {
	t.Parallel()
	legacy := legacyDirectories()
	inner := productDirectories(walkModule(t, ".").files, func(directory string) bool {
		found := placeOf(directory, legacy).layer
		return found == layerDomain || found == layerApplication
	})
	// Positive control: the tree holds core directories today.
	if len(inner) == 0 {
		t.Fatal("control: the walk found no core directory")
	}
	core := targetCoreFiles()
	for _, directory := range inner {
		core = append(core, directory+"/planted.go")
	}
	patterns := clockPatterns(t)
	if len(patterns) != 1 {
		t.Fatalf("core-clock path-except patterns = %q, want one", patterns)
	}
	for _, gap := range clockRuleGaps(patterns[0], core, outerFiles()) {
		t.Error(gap)
	}
}

// presentBindings names the level each test file of the tree counts at today.
// The planted bindings judge the suites below internal/bdd.
func presentBindings(files []string) map[string]string {
	wanted := map[string]string{}
	for _, file := range files {
		if !strings.HasSuffix(file, "_test.go") || strings.HasPrefix(file, stepsRoot+"/") {
			continue
		}
		switch {
		case strings.HasPrefix(file, "tests/bdd/"):
			wanted[file] = "integration"
		case strings.HasPrefix(file, "tests/e2e/"):
			wanted[file] = "e2e"
		default:
			wanted[file] = "unit"
		}
	}
	return wanted
}

func TestRealTreeBehaviourLevelsCountEveryBinding(t *testing.T) {
	t.Parallel()
	document, err := config.Parse(string(readModuleFile(t, config.Path)))
	if err != nil {
		t.Fatalf("parse %s: %v", config.Path, err)
	}
	behaviour, declared, err := document.Behaviour()
	if err != nil || !declared {
		t.Fatalf("read the behaviour policy: declared %t, %v", declared, err)
	}
	wanted := plantedBindings()
	maps.Copy(wanted, presentBindings(walkModule(t, ".").files))
	for _, gap := range levelGaps(behaviour.Levels, wanted) {
		t.Error(gap)
	}
}
