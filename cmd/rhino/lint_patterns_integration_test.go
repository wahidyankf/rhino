// Integration level: this file reaches the real host, so the default build omits it (see .golangci.yml).

//go:build integration

package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

// An exhaustruct pattern that matches no type is silent: the linter then checks
// nothing. These tests hold every pattern to a struct the module declares.

const (
	moduleImportPath = "github.com/wahidyankf/rhino"
	moduleRootPath   = "../.."
)

// exhaustructPatterns reads the enforced patterns of the lint configuration.
func exhaustructPatterns(t *testing.T) []string {
	t.Helper()
	text, err := os.ReadFile(filepath.Join(moduleRootPath, ".golangci.yml"))
	if err != nil {
		t.Fatalf("read the lint configuration: %v", err)
	}
	var configuration struct {
		Linters struct {
			Settings struct {
				Exhaustruct struct {
					Patterns []string `yaml:"enforce-patterns"`
				} `yaml:"exhaustruct_v5"`
			} `yaml:"settings"`
		} `yaml:"linters"`
	}
	if err := yaml.Unmarshal(text, &configuration); err != nil {
		t.Fatalf("decode the lint configuration: %v", err)
	}
	return configuration.Linters.Settings.Exhaustruct.Patterns
}

// structsIn lists the struct types one file declares, each behind the import
// path of its package.
func structsIn(t *testing.T, name string) []string {
	t.Helper()
	relative, err := filepath.Rel(moduleRootPath, name)
	if err != nil {
		t.Fatalf("relate %s to the module: %v", name, err)
	}
	file, err := parser.ParseFile(token.NewFileSet(), name, nil, parser.SkipObjectResolution)
	if err != nil {
		t.Fatalf("parse %s: %v", name, err)
	}
	imported := path.Join(moduleImportPath, path.Dir(filepath.ToSlash(relative)))
	var names []string
	ast.Inspect(file, func(node ast.Node) bool {
		if spec, ok := node.(*ast.TypeSpec); ok {
			if _, isStruct := spec.Type.(*ast.StructType); isStruct {
				names = append(names, imported+"."+spec.Name.Name)
			}
		}
		return true
	})
	return names
}

// skippedDirectory reports whether a directory holds no source of this module.
func skippedDirectory(name string) bool {
	return strings.HasPrefix(name, ".") && name != ".." ||
		slices.Contains([]string{"node_modules", "worktrees", "local-tmp", "testdata"}, name)
}

// declaredStructs lists every struct type the module's production files
// declare.
func declaredStructs(t *testing.T) []string {
	t.Helper()
	var names []string
	err := filepath.WalkDir(moduleRootPath, func(name string, entry fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return err
		case entry.IsDir() && name != moduleRootPath && skippedDirectory(entry.Name()):
			return filepath.SkipDir
		case entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go"):
			return nil
		}
		names = append(names, structsIn(t, name)...)
		return nil
	})
	if err != nil {
		t.Fatalf("walk the module: %v", err)
	}
	return names
}

// unmatchedPatterns returns the patterns that no declared type satisfies.
func unmatchedPatterns(t *testing.T, patterns, types []string) []string {
	t.Helper()
	var unmatched []string
	for _, pattern := range patterns {
		expression, err := regexp.Compile(pattern)
		if err != nil {
			t.Fatalf("compile pattern %q: %v", pattern, err)
		}
		if !slices.ContainsFunc(types, expression.MatchString) {
			unmatched = append(unmatched, pattern)
		}
	}
	return unmatched
}

func TestEveryExhaustructPatternNamesADeclaredStruct(t *testing.T) {
	t.Parallel()

	patterns, types := exhaustructPatterns(t), declaredStructs(t)
	// Positive controls: neither side is empty, so the check never passes on
	// nothing.
	if len(patterns) == 0 || len(types) == 0 {
		t.Fatalf("control: %d patterns and %d declared structs", len(patterns), len(types))
	}
	if unmatched := unmatchedPatterns(t, patterns, types); len(unmatched) != 0 {
		t.Errorf("exhaustruct patterns naming no declared struct: %q", unmatched)
	}
}

func TestUnmatchedPatternsReportsAPatternThatNamesNoType(t *testing.T) {
	t.Parallel()

	types := []string{moduleImportPath + "/internal/gate/application.Launch"}
	named := `^github\.com/wahidyankf/rhino/internal/gate/application\.Launch$`
	moved := `^github\.com/wahidyankf/rhino/internal/application\.Launch$`
	if got := unmatchedPatterns(t, []string{named, moved}, types); !slices.Equal(got, []string{moved}) {
		t.Errorf("unmatched = %q, want [%q]", got, moved)
	}
}
