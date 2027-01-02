package publicsafety_test

import (
	"strings"
	"testing"

	"github.com/wahidyankf/rhino/tests/bdd/publicsafety"
)

// The unit level runs every scenario against in-memory ports.
//
// @scenario specs/behaviours/public-safety.feature: *

func TestPublicSafetyFeature(t *testing.T) {
	t.Parallel()

	publicsafety.RunFeature(t, openWorld)
}

func TestPublicSafetyCases(t *testing.T) {
	t.Parallel()

	publicsafety.RunCases(t, openWorld)
}

// The wiring check refuses each way a declaration can stop guarding.
func TestTheWiringCheckRefusesABrokenDeclaration(t *testing.T) {
	t.Parallel()

	broken := map[string]struct {
		name, old, new, says string
	}{
		"a hook that goes on":     {".husky/pre-push", "set -e", "", "does not stop"},
		"a hook with no dispatch": {".husky/pre-push", "--surface pre-push", "--surface other", "does not dispatch"},
		"another first gate":      {"repo-config.yml", "id: format-staged", "id: other", "the first gate on pre-commit"},
		"no message screen":       {"repo-config.yml", "id: public-safety-message", "id: x", "is not declared"},
		"an unreadable document":  {"repo-config.yml", "gates:", "gates: [", "parse repo-config.yml"},
		"a message path": {
			"scripts/public-safety/check-commit-message.sh", "--text x", "--file \"$1\"", "message path",
		},
	}
	for what, change := range broken {
		declared := declaration()
		declared[change.name] = strings.Replace(declared[change.name], change.old, change.new, 1)
		err := publicsafety.CheckWiring(readFrom(declared))
		if err == nil || !strings.Contains(err.Error(), change.says) {
			t.Errorf("%s: %v, want %q", what, err, change.says)
		}
	}
	for _, absent := range []string{
		"repo-config.yml", ".husky/commit-msg", "scripts/public-safety/check-commit-message.sh",
	} {
		declared := declaration()
		delete(declared, absent)
		if err := publicsafety.CheckWiring(readFrom(declared)); err == nil {
			t.Errorf("a repository without %s passes", absent)
		}
	}
}
