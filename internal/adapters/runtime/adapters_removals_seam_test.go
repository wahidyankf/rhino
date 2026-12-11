package runtime

import (
	"testing"

	"github.com/wahidyankf/rhino/internal/application"
)

// removalTransaction replaces one family and removes two stale exact adapters, one of which is already gone.
func removalTransaction() application.AdapterTransaction {
	transaction := adapterTransaction()
	transaction.Removals = []string{"tree/gone/AGENT.md", "tree/kept/AGENT.md", "tree/absent/AGENT.md"}
	return transaction
}

func removalRepository(log *callLog) *memFS {
	return repository(log, map[string]string{
		"AGENTS.md": "prior", "tree/gone/AGENT.md": "stale", "tree/kept/AGENT.md": "stale", "tree/kept/note": "n",
	})
}

//nolint:paralleltest // The test replaces package-level state that a parallel test would observe.
func TestDiskAdapterStoreReplaceRemovesStaleExactAdapters(t *testing.T) {
	m := removalRepository(&callLog{})
	useDoubles(t, m, nil, nil)
	if err := (DiskAdapterStore{}).Replace("/repo", removalTransaction()); err != nil {
		t.Fatalf("Replace = %v", err)
	}
	if m.get("/repo/tree/gone") != nil || m.get("/repo/tree/kept/AGENT.md") != nil {
		t.Fatal("a stale adapter or its emptied directory survived")
	}
	if m.get("/repo/tree/kept/note") == nil {
		t.Fatal("a file beside a stale adapter was removed")
	}
}

//nolint:paralleltest // The test replaces package-level state that a parallel test would observe.
func TestDiskAdapterStoreReplaceRefusesEachUnsafeRemoval(t *testing.T) {
	for name, removals := range map[string][]string{
		"invalid path":    {"../x"},
		"also generated":  {"AGENTS.md"},
		"inside a family": {"config/agents/x"},
		"crosses a link":  {"linked/AGENT.md"},
		"is a directory":  {"tree/kept"},
	} {
		m := removalRepository(&callLog{})
		symlink(m, "linked", "tree")
		useDoubles(t, m, nil, nil)
		transaction := adapterTransaction()
		transaction.Removals = removals
		if err := (DiskAdapterStore{}).Replace("/repo", transaction); err == nil {
			t.Errorf("Replace(%s) succeeded, want a refusal", name)
		}
		if got := string(m.get("/repo/AGENTS.md").data); got != "prior" {
			t.Errorf("%s: the refused transaction left AGENTS.md = %q", name, got)
		}
	}
}

//nolint:paralleltest // The test replaces package-level state that a parallel test would observe.
func TestDiskAdapterStoreReplaceRollsBackAFailedRemoval(t *testing.T) {
	// The final Remove only tidies an emptied directory, so its failure changes no outcome.
	faultSweep(t, func(t *testing.T, log *callLog) func() error {
		useDoubles(t, removalRepository(log), nil, nil)
		return func() error { return (DiskAdapterStore{}).Replace("/repo", removalTransaction()) }
	}, "Stat", "Remove")
}
