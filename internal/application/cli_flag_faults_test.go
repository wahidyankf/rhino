package application_test

import (
	"strings"
	"testing"

	"github.com/wahidyankf/rhino/internal/application"
	repository "github.com/wahidyankf/rhino/internal/repository/domain"
)

// TestParseRefusesAValueFlagWithNoValue proves a value-taking flag at the end
// of the argument list refuses as incomplete, naming the flag, rather than
// reading the next argument or a missing one.
func TestParseRefusesAValueFlagWithNoValue(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name  string
		words []string
		flag  string
	}{
		{"an output flag with no value", []string{"repo-config", "validate", "--output"}, "--output"},
		{"a base flag with no value", []string{"gate", "run", "--surface", "pull-request", "--base"}, "--base"},
		{"a head flag with no value", []string{"gate", "run", "--surface", "pull-request", "--base", "aaaaaaa", "--head"}, "--head"},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			_, refusal := application.Parse(args(testCase.words...))
			if refusal == nil || refusal.Code != repository.ArgsIncomplete || !strings.Contains(refusal.Message, "`"+testCase.flag+"` needs a value") {
				t.Fatalf("expected incomplete refusal for %s: %+v", testCase.flag, refusal)
			}
		})
	}
}
