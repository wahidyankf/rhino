package cli

import (
	"strings"
	"testing"
)

// TestScopeNoteIsEmptyWhenEveryMatchingCommandAcceptsTheFlag proves the note
// names only the commands that accept a flag when some do not, and is empty when
// all of them do.
func TestScopeNoteIsEmptyWhenEveryMatchingCommandAcceptsTheFlag(t *testing.T) {
	t.Parallel()

	matching := []*Leaf{
		{Path: []string{"gate", "run"}, Accepts: []Accepts{AcceptSurface}},
		{Path: []string{"gate", "list"}, Accepts: []Accepts{AcceptSurface}},
	}
	if note := scopeNote(matching, AcceptSurface); note != "" {
		t.Fatalf("a flag every command accepts produced a note: %q", note)
	}
	matching[1].Accepts = nil
	if note := scopeNote(matching, AcceptSurface); !strings.Contains(note, "`gate run`") || strings.Contains(note, "`gate list`") {
		t.Fatalf("a partial flag did not name only the accepting command: %q", note)
	}
}

func TestHelpListsTheExampleFlagForContextList(t *testing.T) {
	t.Parallel()

	text, ok := HelpFor([]string{"context", "list"})
	if !ok || !strings.Contains(text, "--example") {
		t.Fatalf("help for context list = %q, want the --example flag", text)
	}
}
