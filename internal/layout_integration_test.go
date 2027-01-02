// Integration level: this file reads the real source tree, so the default build omits it (see .golangci.yml).

//go:build integration

package internal_test

import "testing"

func TestRealTreeKeepsTheLayout(t *testing.T) {
	t.Parallel()
	tree := walkModule(t, rulesDirectory)
	// Positive control: the walk reached internal.
	if len(tree.folders) == 0 || len(tree.files) == 0 {
		t.Fatalf("control: %d folders and %d Go files under %s", len(tree.folders), len(tree.files), rulesDirectory)
	}
	for _, breach := range layoutBreaches(tree, legacyDirectories()) {
		t.Error(breach)
	}
}
