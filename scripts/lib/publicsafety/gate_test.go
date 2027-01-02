package publicsafety_test

import (
	"context"
	"strings"
	"testing"

	gate "github.com/wahidyankf/rhino/scripts/lib/publicsafety"
	"github.com/wahidyankf/rhino/tests/bdd/publicsafety"
)

const (
	repo     = "repo"
	gateHome = repo + "/scripts/public-safety"
)

// history is a repository with the gate installed and a range of two commits.
type history struct {
	bench

	base string
	head string
}

func newHistory(t *testing.T, added map[string]string) history {
	t.Helper()
	current := newBench(t)
	mustNot(t, current.Init(repo))
	mustNot(t, current.Write(gateHome+"/shapes.txt", shapeRow))
	mustNot(t, current.InstallScanner(current.program, gateHome+"/public-safety.sh"))
	base, err := current.Commit(repo, "base", map[string]string{"a.txt": "one\ntwo\n"})
	mustNot(t, err)
	head, err := current.Commit(repo, "head", added)
	mustNot(t, err)
	return history{bench: current, base: base, head: head}
}

func (h history) gate(surface, base, head string) publicsafety.Call {
	return publicsafety.Call{
		Gate: true, Directory: repo, Arguments: nil,
		Environment: map[string]string{
			"PUBLIC_SAFETY_SCANNER": h.program, "RHINO_GATE_SURFACE": surface,
			"PUBLIC_SAFETY_BASE": base, "PUBLIC_SAFETY_HEAD": head,
		},
	}
}

func (h history) ranged() publicsafety.Call { return h.gate("pre-push", h.base, h.head) }

func text() map[string]string { return map[string]string{"b.txt": "added\n"} }

func binary() map[string]string { return map[string]string{"b.bin": "\x00\n"} }

func TestEveryFailureOfTheGateBlocks(t *testing.T) {
	t.Parallel()

	git := func(operation string) func(history) {
		return func(h history) { h.git.failures[operation] = true }
	}
	disk := func(operation, match string) func(history) {
		return func(h history) { h.disk.failOn(operation, match) }
	}
	ranged := func(h history) publicsafety.Call { return h.ranged() }
	direct := func(surface string) func(history) publicsafety.Call {
		return func(h history) publicsafety.Call { return h.gate(surface, "", "") }
	}
	for _, each := range []struct {
		what    string
		added   map[string]string
		arrange func(history)
		call    func(history) publicsafety.Call
		says    string
	}{
		{"no repository", text(), git("Toplevel"), ranged, "not inside a Git repository"},
		{"no leaf", text(), disk("Executable", "public-safety.sh"), ranged, "the leaf wrapper is missing"},
		{"no branch name", text(), git("CurrentRef"), direct("pre-push"), "cannot name the current branch"},
		{"no commits", text(), git("Commits"), ranged, "cannot list the range's commits"},
		{"no empty tree", text(), git("EmptyTree"), ranged, "cannot resolve the empty tree"},
		{"no messages", text(), git("Messages"), ranged, "cannot read the range's messages"},
		{"no staging", text(), disk("MakeTemporary", "-range."), ranged, "cannot create a staging directory"},
		{"no cleanup", text(), disk("RemoveAll", "-range."), ranged, "cannot remove the working directory"},
		{"no change list", text(), git("Changes"), ranged, "cannot list a commit's changes"},
		{
			"a truncated change list", text(), func(h history) { h.git.changes = []byte("R100\x00a\x00") },
			ranged, "a commit's change list is truncated",
		},
		{"no staged directory", text(), disk("MakeDirectories", "/history/"), ranged, "cannot stage a commit's additions"},
		{"no patch", text(), git("Additions"), ranged, "cannot read a commit's additions"},
		{"no staged file", text(), disk("Write", "/history/"), ranged, "cannot stage a commit's additions"},
		{"no binary content", binary(), git("Blob"), ranged, "cannot read a binary addition"},
		{"no staged binary", binary(), disk("Write", "/history/"), ranged, "cannot read a binary addition"},
		{"no screen of the messages", text(), disk("Write", "/text-"), ranged, "cannot stage an outbound input"},
	} {
		t.Run(each.what, func(t *testing.T) {
			t.Parallel()

			current := newHistory(t, each.added)
			each.arrange(current)
			current.expect(t, each.call(current), 2, "blocked scan-error "+each.says)
		})
	}
}

// A patch that names no line adds nothing, so it stages an empty file.
func TestAPatchWithoutAUsableHunkAddsNoContent(t *testing.T) {
	t.Parallel()

	for _, patch := range []string{
		"@@ nonsense\n+" + syntheticHost + "\n",
		"@@ -1 +99999999999999999999 @@\n+" + syntheticHost + "\n",
	} {
		current := newHistory(t, text())
		current.git.patched = []byte(patch)
		current.expect(t, current.ranged(), 0, "pre-push range: clean")
	}
}

// A commit with no parent is compared with the empty tree.
func TestACommitWithoutAParentAddsEveryFile(t *testing.T) {
	t.Parallel()

	current := newHistory(t, text())
	found, err := current.repository(repo)
	if err != nil || found == nil {
		t.Fatal("no repository", err)
	}
	found.head = nil
	orphan, err := current.Commit(repo, "orphan", map[string]string{"c.txt": syntheticHost + "\n"})
	mustNot(t, err)
	current.expect(t, current.gate("pull-request", current.head, orphan), 1,
		"finding internal-host "+orphan[:12]+"/c.txt:1")
}

// stopping asks the run to stop as the named line is written.
type stopping struct {
	at     string
	cancel context.CancelFunc
	said   *strings.Builder
}

func (s stopping) Write(data []byte) (int, error) {
	if strings.Contains(string(data), s.at) {
		s.cancel()
	}
	return s.said.Write(data)
}

// A stop that arrives after the last screen still refuses, and says so.
func TestAStopAfterTheLastScreenBlocks(t *testing.T) {
	t.Parallel()

	current := newHistory(t, text())
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	var said strings.Builder
	result := current.run(ctx, current.ranged(), func(dependencies *gate.Dependencies) {
		dependencies.Stdout = stopping{at: "range: clean", cancel: cancel, said: &said}
	})
	if result.Status != 2 || !strings.Contains(result.Stderr, "interrupted before the scan completed") {
		t.Errorf("status %d, %s", result.Status, result.Output())
	}
}

// A run that was asked to stop is a scan error whatever it had found.
func TestAnInterruptedGateBlocks(t *testing.T) {
	t.Parallel()

	current := newHistory(t, text())
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	result := current.run(ctx, current.ranged())
	if result.Status != 2 || result.Stderr != "[public-safety] blocked scan-error interrupted before the scan completed\n" {
		t.Errorf("status %d, %s", result.Status, result.Output())
	}
}
