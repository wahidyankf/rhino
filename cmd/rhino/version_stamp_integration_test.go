// Integration level: this file reaches the real host, so the default build omits it (see .golangci.yml).

//go:build integration

package main

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// releaseTool holds the linker flags a release is stamped with, as the constant
// linkerFlags. The linker ignores a -X symbol that does not exist, so only a
// build with those flags shows that the stamp still reaches the version the
// binary reports. The tool's own tests hold its build to that constant.
const releaseTool = "../../scripts/build-release/release.go"

// releaseLinkerFlags fills the version and then the commit into the flags the
// release tool holds, as the tool does.
func releaseLinkerFlags(t *testing.T, version, commit string) string {
	t.Helper()
	flags := releaseFlagsConstant(t)
	if verbs := strings.Count(flags, "%s"); verbs != 2 || strings.Count(flags, "%") != 2 {
		t.Fatalf("control: the release linker flags %q do not take a version and a commit", flags)
	}
	return fmt.Sprintf(flags, version, commit)
}

// releaseFlagsConstant reads the constant linkerFlags from the release tool's source.
func releaseFlagsConstant(t *testing.T) string {
	t.Helper()
	file, err := parser.ParseFile(token.NewFileSet(), releaseTool, nil, parser.SkipObjectResolution)
	if err != nil {
		t.Fatalf("read the release tool: %v", err)
	}
	var found []string
	ast.Inspect(file, func(node ast.Node) bool {
		spec, ok := node.(*ast.ValueSpec)
		if !ok || len(spec.Names) != 1 || spec.Names[0].Name != "linkerFlags" || len(spec.Values) != 1 {
			return true
		}
		if literal, isLiteral := spec.Values[0].(*ast.BasicLit); isLiteral {
			value, unquoteErr := strconv.Unquote(literal.Value)
			if unquoteErr != nil {
				t.Fatalf("read linkerFlags: %v", unquoteErr)
			}
			found = append(found, value)
		}
		return true
	})
	if len(found) != 1 {
		t.Fatalf("control: %s holds %d linkerFlags literals, want 1", releaseTool, len(found))
	}
	return found[0]
}

func TestReleaseLinkerFlagsStampTheReportedVersion(t *testing.T) {
	t.Parallel()

	const version = "v9.8.7"
	commit := strings.Repeat("a1b2", 10)
	binary := filepath.Join(t.TempDir(), "rhino")
	build := exec.CommandContext(t.Context(), "go", "build", "-ldflags", releaseLinkerFlags(t, version, commit), "-o", binary, ".")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build with the release linker flags: %v\n%s", err, out)
	}
	for _, check := range []struct {
		args []string
		want string
	}{
		{[]string{"version"}, version + "\n"},
		{[]string{"version", "--output", "json"}, `{"schemaVersion":1,"version":"` + version + `","commit":"` + commit + `"}` + "\n"},
	} {
		got, err := exec.CommandContext(t.Context(), binary, check.args...).Output()
		if err != nil {
			t.Fatalf("rhino %v: %v", check.args, err)
		}
		if string(got) != check.want {
			t.Errorf("rhino %v = %q, want %q", check.args, got, check.want)
		}
	}
}
