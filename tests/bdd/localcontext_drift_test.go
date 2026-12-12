package bdd

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/wahidyankf/rhino/internal/application/config"
)

// TestTrackedSchemaExampleStaysValid decodes the example shipped in the schema folder with the decoder that
// context list uses. It runs in the default suite, so the full gate catches a drift between the example and the
// reader.
func TestTrackedSchemaExampleStaysValid(t *testing.T) {
	t.Parallel()

	text, err := os.ReadFile(filepath.FromSlash("../../schemas/repo-config/agent-context.local.example.yml"))
	if err != nil {
		t.Fatal(err)
	}
	local, err := config.DecodeLocalContext("agent-context.local.example.yml", text)
	if err != nil {
		t.Fatalf("schema example refused: %v", err)
	}
	if len(local.Contexts) == 0 || len(local.Machines) == 0 {
		t.Fatalf("schema example decodes to %+v, want at least one context and one machine", local)
	}
}

// TestSchemaContextAcceptsNullAsTheReaderDoes pins the schema's context property to the reader: the reader
// treats an absent or null context group as undeclared, so the schema must accept null too.
func TestSchemaContextAcceptsNullAsTheReaderDoes(t *testing.T) {
	t.Parallel()

	text, err := os.ReadFile(filepath.FromSlash("../../schemas/repo-config/v2.schema.json"))
	if err != nil {
		t.Fatal(err)
	}
	branches := schemaContextBranches(t, text)
	for _, branch := range branches {
		if object, ok := branch.(map[string]any); ok && object["type"] == "null" {
			return
		}
	}
	if !strings.Contains(string(text), "\"context\"") || len(branches) == 0 {
		t.Fatal("schema has no context property with an anyOf that allows null")
	}
	t.Fatalf("schema context anyOf = %v, want a null branch", branches)
}

// schemaContextBranches reads the anyOf branches of the schema's context
// property.
func schemaContextBranches(t *testing.T, text []byte) []any {
	t.Helper()
	var schema map[string]any
	if err := json.Unmarshal(text, &schema); err != nil {
		t.Fatal(err)
	}
	properties, isMapping := schema["properties"].(map[string]any)
	if !isMapping {
		t.Fatal("schema has no properties mapping")
	}
	context, isMapping := properties["context"].(map[string]any)
	if !isMapping {
		t.Fatal("schema has no context property")
	}
	branches, isList := context["anyOf"].([]any)
	if !isList {
		t.Fatal("schema context property has no anyOf")
	}
	return branches
}
