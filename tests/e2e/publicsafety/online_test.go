//go:build online

package publicsafety_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The pinned scanner, downloaded, verified, and proved for real. It needs the
// network, so it is built only under the online tag, which the pull-request gate
// public-safety-tests sets. Every other run compiles it out.
func TestTheRealPinnedScannerBootstrapsAndDetects(t *testing.T) {
	t.Parallel()

	directory := t.TempDir()
	// Assembled at run time: fabricated locally, and issued by no service.
	marker := strings.Join([]string{"ghp", strings.Join([]string{"8nW3cP6aB", "4yL9dU2xD", "7eS0qJ5rG", "1tM8vK3fZ"}, "")}, "_")
	for name, content := range map[string]string{"inert.txt": marker + "\n", "clean.txt": "nothing private here\n"} {
		if err := os.WriteFile(filepath.Join(directory, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	cache := []string{"PUBLIC_SAFETY_CACHE=" + filepath.Join(directory, "cache")}
	status, output := wrapper(t, directory, "public-safety.sh", cache, "--surface", "release", "--file", "inert.txt")
	if status != 1 {
		t.Fatalf("status %d over an inert fixture, want 1\n%s", status, output)
	}
	if strings.Contains(output, marker) || strings.Contains(output, strings.TrimPrefix(marker, "ghp_")) {
		t.Fatal("the diagnostic discloses the marker")
	}
	status, output = wrapper(t, directory, "public-safety.sh", cache, "--surface", "release", "--file", "clean.txt")
	if status != 0 {
		t.Fatalf("status %d over clean content, want 0\n%s", status, output)
	}
}
