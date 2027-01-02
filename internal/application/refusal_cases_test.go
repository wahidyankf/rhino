package application_test

import (
	"strings"
	"testing"

	"github.com/wahidyankf/rhino/internal/bdd/world"
)

// refusalCase is one configuration a validator refuses, with the text its
// stderr must hold.
type refusalCase struct {
	name   string
	config string
	stderr []string
}

// runRefusalCases runs each case's configuration through one validator and
// checks that the run exits 2 with every expected fragment on stderr.
func runRefusalCases(t *testing.T, cases []refusalCase, tree func(config string, files map[string]string) *memoryTree, argv ...string) {
	t.Helper()

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			outcome := world.Execute(tree(testCase.config, nil), args(argv...), nil, world.Ports{})
			if outcome.ExitCode != 2 {
				t.Fatalf("expected refusal: %+v", outcome)
			}
			for _, want := range testCase.stderr {
				if !strings.Contains(outcome.Stderr, want) {
					t.Fatalf("stderr misses %q: %+v", want, outcome)
				}
			}
		})
	}
}

// treeRefusalCase is one repository a validator refuses or fails closed on:
// its configuration, its files, the paths that cannot be read, hold no text,
// or pass through a link, and the exit and text the run must produce.
type treeRefusalCase struct {
	name     string
	config   string
	files    map[string]string
	unread   []string
	binary   []string
	links    []string
	exitCode int
	contains []string
}

// runTreeRefusalCases runs each case through one validator. A case whose name
// says "as JSON" asks for JSON output.
func runTreeRefusalCases(t *testing.T, cases []treeRefusalCase, tree func(config string, files map[string]string) *memoryTree, argv ...string) {
	t.Helper()

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			repository := tree(testCase.config, testCase.files)
			for _, path := range testCase.unread {
				repository.unreadable[path] = true
			}
			for _, path := range testCase.binary {
				repository.binary[path] = true
			}
			for _, path := range testCase.links {
				repository.links[path] = true
			}
			format := args(argv...)
			if strings.Contains(testCase.name, "as JSON") {
				format = args(append(append([]string(nil), argv...), "--output", "json")...)
			}
			outcome := world.Execute(repository, format, nil, world.Ports{})
			if outcome.ExitCode != testCase.exitCode {
				t.Fatalf("expected exit %d: %+v", testCase.exitCode, outcome)
			}
			for _, want := range testCase.contains {
				if !strings.Contains(outcome.Stdout+outcome.Stderr, want) {
					t.Fatalf("expected %q in %+v", want, outcome)
				}
			}
		})
	}
}
