// Integration level: this file reads the real source tree, so the default build omits it (see .golangci.yml).

//go:build integration

package internal_test

import (
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// The TestRealTree tests here and in the files beside them are run by name in
// scripts/test-quick.sh, as well as by test:integration.

// moduleDirectory is the module root as seen from this package.
const moduleDirectory = ".."

// skippedDirectory reports whether a directory holds no source of this module:
// version-control and tool state, installed packages, nested worktrees, local
// scratch, and test data.
func skippedDirectory(name string) bool {
	return strings.HasPrefix(name, ".") ||
		slices.Contains([]string{"node_modules", "worktrees", "local-tmp", "testdata", "vendor"}, name)
}

// walkModule lists the folders and Go files under one directory of the module,
// module-relative and slash-separated.
func walkModule(t *testing.T, under string) moduleTree {
	t.Helper()
	tree := moduleTree{folders: nil, files: nil}
	start := filepath.Join(moduleDirectory, under)
	err := filepath.WalkDir(start, func(name string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if name == start {
			return nil
		}
		if entry.IsDir() && skippedDirectory(entry.Name()) {
			return filepath.SkipDir
		}
		relative, err := filepath.Rel(moduleDirectory, name)
		if err != nil {
			return err
		}
		switch {
		case entry.IsDir():
			tree.folders = append(tree.folders, filepath.ToSlash(relative))
		case strings.HasSuffix(name, ".go"):
			tree.files = append(tree.files, filepath.ToSlash(relative))
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk %s: %v", start, err)
	}
	return tree
}

// readModuleFile reads one file named from the module root.
func readModuleFile(t *testing.T, name string) []byte {
	t.Helper()
	text, err := os.ReadFile(filepath.Join(moduleDirectory, filepath.FromSlash(name)))
	if err != nil {
		t.Fatalf("read %s: %v", name, err)
	}
	return text
}

// moduleSources parses every Go file of the module, whatever its build tags.
func moduleSources(t *testing.T) []sourceFile {
	t.Helper()
	names := walkModule(t, ".").files
	files := make([]sourceFile, 0, len(names))
	for _, name := range names {
		parsed, err := parseSource(name, readModuleFile(t, name))
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, parsed)
	}
	return files
}

func TestRealTreeKeepsTheDependencyRule(t *testing.T) {
	t.Parallel()
	legacy := legacyDirectories()
	files := moduleSources(t)
	for _, breach := range treeBreaches(files, legacy) {
		t.Error(breach)
	}
	// Positive control: the walk reached the module's packages, so a tree
	// that reports nothing is a tree that keeps the rule, not an empty walk.
	want := []layer{
		layerDomain, layerApplication, layerInbound, layerOutbound, layerEntry, layerTool,
		layerGateEntry, layerGateCore, layerGateAdapter, layerTestOnly,
	}
	if hasComposition(legacy) {
		want = append(want, layerComposition)
	}
	for _, wanted := range want {
		if !slices.ContainsFunc(files, func(file sourceFile) bool { return placeOf(file.dir, legacy).layer == wanted }) {
			t.Errorf("control: the walk found no %s package", wanted)
		}
	}
}

// productDirectories lists the directories of the product sources under cmd,
// internal, and scripts that keep accepts.
func productDirectories(files []string, keep func(directory string) bool) []string {
	var directories []string
	for _, file := range files {
		directory := path.Dir(file)
		root, _, _ := strings.Cut(directory, "/")
		product := root == "cmd" || root == "internal" || root == "scripts"
		if product && !strings.HasSuffix(file, "_test.go") && keep(directory) && !slices.Contains(directories, directory) {
			directories = append(directories, directory)
		}
	}
	return directories
}

func TestRealTreeCoverageMeasuresEveryProductionPackageAndNoStepPackage(t *testing.T) {
	t.Parallel()
	production := productDirectories(walkModule(t, ".").files, func(directory string) bool {
		return placeOf(directory, legacyDirectories()).layer != layerSteps
	})
	// Positive control: the command and a core package are production.
	if !slices.Contains(production, "cmd/rhino") || len(production) < 2 {
		t.Fatalf("control: production directories = %v", production)
	}
	for _, gap := range coverageGaps(string(readModuleFile(t, "scripts/test-quick.sh")), production, stepDirectories()) {
		t.Error(gap)
	}
}
