package publicsafety_test

import (
	"testing"

	"github.com/wahidyankf/rhino/tests/bdd/publicsafety"
)

// The end-to-end level runs every scenario against the built program.
//
// @scenario specs/behaviours/public-safety.feature: *

func TestPublicSafetyFeature(t *testing.T) {
	t.Parallel()

	publicsafety.RunFeature(t, openBuilt)
}

func TestPublicSafetyCases(t *testing.T) {
	t.Parallel()

	publicsafety.RunCases(t, openBuilt)
}
