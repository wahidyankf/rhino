package cli_test

import (
	"testing"

	"github.com/wahidyankf/rhino/internal/platform/cli"
)

func args(words ...string) []string { return words }

func TestParseCoversEveryLeaf(t *testing.T) {
	t.Parallel()

	commands := [][]string{
		{"repo-config", "validate"},
		{"gate", "run", "--surface", "pre-commit"},
		{"gate", "list"},
		{"gate", "validate"},
		{"governance", "vendor", "validate"},
		{"governance", "layers", "validate"},
		{"governance", "traceability", "validate"},
		{"governance", "quality-gates", "validate"},
		{"governance", "word-budget", "validate"},
		{"governance", "directory-map", "validate", "--directory", "docs"},
		{"harness", "adapters", "validate"},
		{"harness", "adapters", "generate"},
		{"env", "backup", "--dir", "backups"},
		{"env", "validate"},
		{"env", "init", "--apply"},
		{"env", "restore", "--dir", "backups", "--force"},
		{"toolchain", "validate"},
		{"toolchain", "provision", "--apply"},
		{"md", "frontmatter", "validate"},
		{"md", "heading-hierarchy", "validate"},
		{"metadata", "validate"},
		{"md", "internal-link", "validate"},
		{"md", "mermaid", "validate", "--file", "docs/a.md"},
		{"md", "naming", "validate"},
		{"md", "readme-index", "validate"},
		{"convention", "emoji", "validate"},
		{"convention", "license", "validate"},
		{"version", "--json"},
	}
	for _, command := range commands {
		parsed, refusal := cli.Parse(args(command...))
		if refusal != nil {
			t.Fatalf("%v refused: %v", command, refusal)
		}
		if parsed.Run == nil {
			t.Fatalf("%v did not run", command)
		}
	}
}
