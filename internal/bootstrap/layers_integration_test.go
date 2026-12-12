// Integration level: this file reads the real source tree, so the default build omits it (see .golangci.yml).

//go:build integration

package bootstrap_test

import (
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// skippedDirectory reports whether a directory holds no source of this module:
// version-control and tool state, installed packages, nested worktrees, local
// scratch, and test data.
func skippedDirectory(name string) bool {
	return name != "." && (strings.HasPrefix(name, ".") ||
		slices.Contains([]string{"node_modules", "worktrees", "local-tmp", "testdata", "vendor"}, name))
}

// moduleSources parses every Go file of the module under root, whatever its
// build tags, keyed by module-relative slash path.
func moduleSources(t *testing.T, root string) []sourceFile {
	t.Helper()
	var files []sourceFile
	err := filepath.WalkDir(root, func(name string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			if name != root && skippedDirectory(entry.Name()) {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(name, ".go") {
			return nil
		}
		relative, err := filepath.Rel(root, name)
		if err != nil {
			return err
		}
		src, err := os.ReadFile(name)
		if err != nil {
			return err
		}
		parsed, err := parseSource(filepath.ToSlash(relative), src)
		if err != nil {
			return err
		}
		files = append(files, parsed)
		return nil
	})
	if err != nil {
		t.Fatalf("walk %s: %v", root, err)
	}
	return files
}

func TestEveryPackageHasALayerAndKeepsTheDependencyRule(t *testing.T) {
	t.Parallel()
	files := moduleSources(t, filepath.Join("..", ".."))
	var reached []layer
	unclassified := map[string]bool{}
	for _, file := range files {
		owner := layerOf(file.dir)
		if !slices.Contains(reached, owner) {
			reached = append(reached, owner)
		}
		if owner == layerNone && !unclassified[file.dir] {
			unclassified[file.dir] = true
			t.Errorf("package directory %s has no layer; give it one in layerRules", file.dir)
		}
		for _, breach := range breaches(file) {
			t.Error(breach)
		}
	}
	// Positive control: the walk reached the module's packages, so a tree
	// that reports nothing is a tree that keeps the rule, not an empty walk.
	for _, want := range []layer{layerDomain, layerApplication, layerInbound, layerOutbound, layerComposition, layerEntry} {
		if !slices.Contains(reached, want) {
			t.Errorf("control: the walk found no %s package", want)
		}
	}
}
