package application_test

import (
	"strings"
	"testing"

	platformcli "github.com/wahidyankf/rhino/internal/platform/cli"
)

// expectOutcome holds an outcome to its exit status, to the text its streams
// must hold, and to the text they must not.
func expectOutcome(t *testing.T, outcome platformcli.Outcome, exitCode int, contains, absent []string) {
	t.Helper()
	if outcome.ExitCode != exitCode {
		t.Fatalf("expected exit %d: %+v", exitCode, outcome)
	}
	for _, want := range contains {
		if !strings.Contains(outcome.Stdout+outcome.Stderr, want) {
			t.Fatalf("expected %q in %+v", want, outcome)
		}
	}
	for _, want := range absent {
		if strings.Contains(outcome.Stdout+outcome.Stderr, want) {
			t.Fatalf("expected %q absent from %+v", want, outcome)
		}
	}
}
