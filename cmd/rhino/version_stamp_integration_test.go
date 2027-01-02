// Integration level: this file reaches the real host, so the default build omits it (see .golangci.yml).

//go:build integration

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// releaseScript holds the linker flags a release is stamped with. The linker
// ignores a -X symbol that does not exist, so only a build with those flags
// shows that the stamp still reaches the version the binary reports.
const releaseScript = "../../scripts/build-release.sh"

// releaseLinkerFlags reads the -ldflags value of the release build from its
// script, with the script's two variables replaced by the given identity.
func releaseLinkerFlags(t *testing.T, version, commit string) string {
	t.Helper()
	script, err := os.ReadFile(releaseScript)
	if err != nil {
		t.Fatalf("read the release script: %v", err)
	}
	found := regexp.MustCompile(`-ldflags "([^"]*)"`).FindAllStringSubmatch(string(script), -1)
	if len(found) != 1 {
		t.Fatalf("control: %s holds %d quoted -ldflags values, want 1", releaseScript, len(found))
	}
	flags := found[0][1]
	for _, variable := range []string{"${version}", "${commit}"} {
		if !strings.Contains(flags, variable) {
			t.Fatalf("control: the release linker flags %q do not use %s", flags, variable)
		}
	}
	return strings.NewReplacer("${version}", version, "${commit}", commit).Replace(flags)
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
