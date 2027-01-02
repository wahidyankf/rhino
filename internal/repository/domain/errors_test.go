package domain_test

import (
	"strings"
	"testing"

	"github.com/wahidyankf/rhino/internal/repository/domain"
)

func TestErrorCodesAreClosedNamespacedAndUnique(t *testing.T) {
	t.Parallel()

	seen := map[string]bool{}
	for _, code := range domain.All() {
		text := code.String()
		parts := strings.Split(text, ".")
		if len(parts) != 3 {
			t.Fatalf("%s is not tool.area.reason", text)
		}
		if parts[0] != "rhino" {
			t.Fatalf("%s does not name the tool first", text)
		}
		if parts[1] == "" || parts[2] == "" {
			t.Fatalf("%s has an empty area or reason", text)
		}
		if seen[text] {
			t.Fatalf("%s appears twice", text)
		}
		seen[text] = true
	}
	if len(domain.All()) != 20 {
		t.Fatalf("expected 20 codes, got %d", len(domain.All()))
	}
}
