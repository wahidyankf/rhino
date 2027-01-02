package outbound_test

import (
	"go/ast"
	"go/build"
	"go/parser"
	"go/token"
	"slices"
	"strings"
	"testing"
)

// The repository adapter only reads. This test holds the reach of its package to the code: no source file imports the
// process package, and the one call that could change the disk is the read-only open of a local file.

// reach is what the scan of a set of sources found: the imports, and each function that makes an os call that can
// create, change, or remove a file.
type reach struct {
	imports []string
	writers []string
}

func scan(t *testing.T, sources map[string]any) reach {
	t.Helper()
	writes := []string{
		"Chmod", "Chown", "Chtimes", "Create", "CreateTemp", "Lchown", "Link", "Mkdir", "MkdirAll", "MkdirTemp",
		"OpenFile", "Remove", "RemoveAll", "Rename", "Symlink", "Truncate", "WriteFile",
	}
	var found reach
	for name, source := range sources {
		file, err := parser.ParseFile(token.NewFileSet(), name, source, 0)
		if err != nil {
			t.Fatalf("parse %s: %v", name, err)
		}
		for _, spec := range file.Imports {
			found.imports = append(found.imports, strings.Trim(spec.Path.Value, `"`))
		}
		for _, decl := range file.Decls {
			function, ok := decl.(*ast.FuncDecl)
			if !ok {
				continue
			}
			ast.Inspect(function, func(node ast.Node) bool {
				selector, selected := node.(*ast.SelectorExpr)
				if !selected {
					return true
				}
				if pkg, named := selector.X.(*ast.Ident); named && pkg.Name == "os" && slices.Contains(writes, selector.Sel.Name) {
					found.writers = append(found.writers, function.Name.Name+":"+selector.Sel.Name)
				}
				return true
			})
		}
	}
	return found
}

func TestScanFindsAWriteAndAProcessImportInASyntheticFile(t *testing.T) {
	t.Parallel()

	got := scan(t, map[string]any{
		"synthetic.go": "package p\nimport (\n\t\"os\"\n\t\"os/exec\"\n)\nfunc bad() { _ = os.Remove(\"x\"); _ = exec.Command(\"y\") }\n",
	})
	if !slices.Contains(got.imports, "os/exec") || !slices.Equal(got.writers, []string{"bad:Remove"}) {
		t.Fatalf("control: the scan found %+v", got)
	}
}

func TestRepositoryAdapterStartsNoProcessAndOnlyOpensToRead(t *testing.T) {
	t.Parallel()

	found, err := build.ImportDir(".", 0)
	if err != nil {
		t.Fatalf("read the package: %v", err)
	}
	sources := map[string]any{}
	for _, name := range slices.Concat(found.GoFiles, found.CgoFiles, found.IgnoredGoFiles) {
		if !strings.HasSuffix(name, "_test.go") {
			sources[name] = nil
		}
	}
	// Positive control: the local-file reader is among the sources.
	if _, held := sources["localfile.go"]; !held {
		t.Fatalf("control: the package sources %v hold no localfile.go", sources)
	}
	got := scan(t, sources)
	if slices.Contains(got.imports, "os/exec") {
		t.Errorf("the repository adapter imports os/exec")
	}
	// The one open passes O_RDONLY, O_NOFOLLOW, and O_NONBLOCK, which the local-file tests exercise.
	if want := []string{"OpenLocal:OpenFile"}; !slices.Equal(got.writers, want) {
		t.Errorf("functions that can write to disk = %v, want %v", got.writers, want)
	}
}
