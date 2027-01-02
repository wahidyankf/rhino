package publicsafety_test

import (
	"testing"

	"github.com/wahidyankf/rhino/tests/bdd/publicsafety"
	"github.com/wahidyankf/rhino/tests/bdd/vault"
)

// TestEveryStepIsBoundOnce fails on a step that no binding, or more than one,
// matches, and on a binding that no scenario uses.
func TestEveryStepIsBoundOnce(t *testing.T) {
	t.Parallel()

	unbound, err := vault.Unbound(publicsafety.FeaturePath, publicsafety.Bindings())
	if err != nil {
		t.Fatal(err)
	}
	unused, err := vault.Unused([]string{publicsafety.FeaturePath}, publicsafety.Bindings())
	if err != nil {
		t.Fatal(err)
	}
	for _, problem := range append(unbound, unused...) {
		t.Error(problem)
	}
}
