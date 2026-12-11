package config_test

import (
	"strings"
	"testing"

	"github.com/wahidyankf/rhino/internal/application/config"
)

// TestLicenseDigestKeepsItsWrittenText proves an all-digit digest reads as the
// text the file wrote. YAML would read it as a number and lose the zeros, which
// the oracle's string field never does.
func TestLicenseDigestKeepsItsWrittenText(t *testing.T) {
	t.Parallel()

	digest := strings.Repeat("0", 64)
	document, err := config.Parse("schema: rhino/repo-config/v2\npolicies:\n  conventions:\n    license:\n      paths:\n        - path: LICENSE\n          sha256: " + digest + "\n")
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}
	license, found := document.PolicyGroup("conventions", "license")
	if !found {
		t.Fatal("license policy not found")
	}
	paths, isList := license["paths"].([]any)
	if !isList || len(paths) != 1 {
		t.Fatalf("expected one license path, got %v", license["paths"])
	}
	entry, ok := paths[0].(map[string]any)
	if !ok {
		t.Fatalf("license path read as %#v, want a mapping", paths[0])
	}
	if got, ok := entry["sha256"].(string); !ok || got != digest {
		t.Fatalf("digest read as %#v, want the written text", entry["sha256"])
	}
}
