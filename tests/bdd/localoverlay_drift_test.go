package bdd

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/wahidyankf/rhino/internal/application/config"
)

// TestTrackedOverlayExampleStaysValid decodes the harness override example shipped in the schema folder with the
// decoder that harness generation uses, so the default suite catches a drift between the example and the reader.
func TestTrackedOverlayExampleStaysValid(t *testing.T) {
	t.Parallel()

	text, err := os.ReadFile(filepath.FromSlash("../../schemas/repo-config/repo-config.local.example.yml"))
	if err != nil {
		t.Fatal(err)
	}
	overlay, err := config.DecodeLocalOverlay("repo-config.local.example.yml", text)
	if err != nil {
		t.Fatalf("schema example refused: %v", err)
	}
	if len(overlay.Tiers) == 0 || len(overlay.Agents) == 0 {
		t.Fatalf("schema example decodes to %+v, want at least one tier and one agent", overlay)
	}
}
