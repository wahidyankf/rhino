package config

import (
	"errors"
	"strings"
	"testing"
)

const validLocal = `projects_root: "~/example-projects"
contexts:
  - name: example-vault
    when_to_use: When a task needs my personal notes.
    path: ~/vaults/example-vault
    access: read_only
    notes:
      - Prefer the agent that runs there.
    hosts: ["Example-Desk"]
machines:
  - name: example-server
    when_to_use: When a long check should run off this machine.
    ssh: example-server
    path: ~/example-projects/work.v2
    notes: [Keep the cache warm.]
    hosts: [example-desk]
    hostname: example-desk
`

//nolint:cyclop // Each branch is an independent assertion that fails the test, so the test has no control flow of its own.
func TestDecodeLocalContextReadsEveryField(t *testing.T) {
	t.Parallel()

	local, err := DecodeLocalContext("agent-context.local.yml", []byte(validLocal))
	if err != nil {
		t.Fatalf("valid file refused: %v", err)
	}
	if local.ProjectsRoot != "~/example-projects" {
		t.Fatalf("projects root = %q", local.ProjectsRoot)
	}
	entry := local.Contexts[0]
	if entry.Name != "example-vault" || entry.Access != "read_only" || entry.Path != "~/vaults/example-vault" {
		t.Fatalf("entry = %+v", entry)
	}
	if len(entry.Notes) != 1 || len(entry.Hosts) != 1 || entry.Hosts[0] != "Example-Desk" {
		t.Fatalf("entry lists = %+v", entry)
	}
	machine := local.Machines[0]
	if machine.SSH != "example-server" || machine.Hostname != "example-desk" || machine.Path != "~/example-projects/work.v2" {
		t.Fatalf("machine = %+v", machine)
	}
}

func TestDecodeLocalContextAcceptsAnEmptyFile(t *testing.T) {
	t.Parallel()

	for _, text := range []string{"", "projects_root: \"\"\n", "contexts:\nmachines:\n", "contexts: []\nmachines: []\n"} {
		local, err := DecodeLocalContext("agent-context.local.yml", []byte(text))
		if err != nil {
			t.Fatalf("%q refused: %v", text, err)
		}
		if local.ProjectsRoot != "" || len(local.Contexts) != 0 || len(local.Machines) != 0 {
			t.Fatalf("%q decoded to %+v", text, local)
		}
	}
}

func TestDecodeLocalContextRefusesEachShapeByFieldNeverByValue(t *testing.T) {
	t.Parallel()

	entry := func(extra string) string {
		return "contexts:\n  - name: example-vault\n    when_to_use: When a task needs notes.\n    path: ~/vaults/a\n    access: read_only\n" + extra
	}
	machine := func(extra string) string {
		return "machines:\n  - name: example-server\n    when_to_use: When a long check runs.\n    ssh: example-server\n    path: ~/example-projects\n" + extra
	}
	cases := decodeLocalContextRefusesEachShapeByFieldNeverByValueCases(entry, machine)
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			_, err := DecodeLocalContext("agent-context.local.yml", []byte(testCase.text))
			if err == nil {
				t.Fatalf("accepted %q", testCase.text)
			}
			if !strings.Contains(err.Error(), testCase.want) {
				t.Fatalf("error = %q, want it to contain %q", err, testCase.want)
			}
			if !strings.Contains(err.Error(), "agent-context.local.yml") {
				t.Fatalf("error %q does not name the file", err)
			}
		})
	}
}

// decodeLocalContextRefusesEachShapeByFieldNeverByValueCase is one case TestDecodeLocalContextRefusesEachShapeByFieldNeverByValue checks.
type decodeLocalContextRefusesEachShapeByFieldNeverByValueCase struct {
	name, text, want string
}

// decodeLocalContextRefusesEachShapeByFieldNeverByValueCases lists the cases TestDecodeLocalContextRefusesEachShapeByFieldNeverByValue checks.
func decodeLocalContextRefusesEachShapeByFieldNeverByValueCases(entry, machine func(extra string) string) []decodeLocalContextRefusesEachShapeByFieldNeverByValueCase {
	return []decodeLocalContextRefusesEachShapeByFieldNeverByValueCase{
		{"invalid YAML", "contexts: [\n", "is not valid YAML at line"},
		{"unknown top-level field", "surprise: example-value-123\n", "field at position 1: unknown field"},
		{"projects_root not text", "projects_root: 3\n", "field `projects_root`: expected text"},
		{"projects_root outside tilde form", "projects_root: /srv/example\n", "field `projects_root`"},
		{"contexts not a list", "contexts: nope\n", "field `contexts`: expected a list"},
		{"contexts entry not a mapping", "contexts:\n  - nope\n", "contexts entry 1: expected a mapping"},
		{"context entry unknown field", entry("    color: red\n"), "field at position 2: unknown field"},
		{"context name missing", "contexts:\n  - when_to_use: x\n", "contexts entry 1, field `name`: is required"},
		{"context name not text", "contexts:\n  - name: 3\n", "field `name`: expected text"},
		{"context name blank", "contexts:\n  - name: \"  \"\n", "field `name`: must not be empty"},
		{"context name charset", "contexts:\n  - name: \"a b\"\n", "field `name`: holds only letters"},
		{"context duplicate name", "contexts:\n  - name: a\n    when_to_use: x\n    path: ~/a\n    access: read_only\n  - name: a\n    when_to_use: x\n    path: ~/b\n    access: read_only\n", "duplicate name"},
		{"when_to_use two lines", "contexts:\n  - name: a\n    when_to_use: |\n      one\n      two\n    path: ~/a\n    access: read_only\n", "field `when_to_use`: must be one line"},
		{"access unknown", "contexts:\n  - name: a\n    when_to_use: x\n    path: ~/a\n    access: rw\n", "field `access`: expected `read_only` or `read_write`"},
		{"notes not a list", entry("    notes: nope\n"), "field `notes`: expected a list"},
		{"notes item not text", entry("    notes: [3]\n"), "field `notes`: every item must be text"},
		{"notes item two lines", entry("    notes: [\"a\\nb\"]\n"), "field `notes`: must be one line"},
		{"notes item blank", entry("    notes: [\"  \"]\n"), "field `notes`: every item must be non-empty"},
		{"hosts not a list", entry("    hosts: box\n"), "field `hosts`: expected a list"},
		{"hosts item not text", entry("    hosts: [3]\n"), "field `hosts`: expected text"},
		{"hosts item with a domain", entry("    hosts: [box.example]\n"), "field `hosts`: a machine name holds only letters"},
		{"machine entry not a mapping", "machines:\n  - nope\n", "machines entry 1: expected a mapping"},
		{"machine unknown field", machine("    color: red\n"), "field at position 1: unknown field"},
		{"machine ssh starts with a dash", "machines:\n  - name: a\n    when_to_use: x\n    ssh: \"-example\"\n    path: ~/a\n", "field `ssh`: must not start with `-`"},
		{"machine ssh is an address", "machines:\n  - name: a\n    when_to_use: x\n    ssh: \"192.0.2.10\"\n    path: ~/a\n", "field `ssh`: must be an ssh alias, not an IP address"},
		{"machine ssh charset", "machines:\n  - name: a\n    when_to_use: x\n    ssh: \"a b\"\n    path: ~/a\n", "field `ssh`: holds only letters"},
		{"machine path absolute", "machines:\n  - name: a\n    when_to_use: x\n    ssh: a\n    path: /srv/example\n", "field `path`: expected `~`"},
		{"machine path dot-dot", "machines:\n  - name: a\n    when_to_use: x\n    ssh: a\n    path: \"~/a/../b\"\n", "field `path`: has an empty, `.`, or `..` segment"},
		{"machine path empty segment", "machines:\n  - name: a\n    when_to_use: x\n    ssh: a\n    path: \"~/a//b\"\n", "field `path`: has an empty, `.`, or `..` segment"},
		{"machine path bad segment", "machines:\n  - name: a\n    when_to_use: x\n    ssh: a\n    path: \"~/a b\"\n", "field `path`: has a segment outside"},
		{"machine ssh missing", "machines:\n  - name: a\n    when_to_use: x\n    path: ~/a\n", "field `ssh`: is required"},
		{"machine hostname not text", machine("    hostname: 3\n"), "field `hostname`: expected text"},
		{"machine hostname with a domain", machine("    hostname: box.example\n"), "field `hostname`: a machine name holds only letters"},
		{"machine duplicate name", "machines:\n  - name: a\n    when_to_use: x\n    ssh: a\n    path: ~/a\n  - name: a\n    when_to_use: x\n    ssh: b\n    path: ~/b\n", "duplicate name"},
		{"machine duplicate hostname", machine("    hostname: Box\n") + "  - name: b\n    when_to_use: x\n    ssh: b\n    path: ~/a\n    hostname: box\n", "field `hostname`: duplicate hostname"},
		{"machines not a list", "machines: nope\n", "field `machines`: expected a list"},
	}
}

func TestDecodeLocalContextNeverPrintsAValue(t *testing.T) {
	t.Parallel()

	_, err := DecodeLocalContext("agent-context.local.yml", []byte("machines:\n  - name: a\n    when_to_use: x\n    ssh: example-value-123\n    path: /srv/private-path\n"))
	if err == nil {
		t.Fatal("unsafe path accepted")
	}
	for _, leaked := range []string{"example-value-123", "/srv/private-path"} {
		if strings.Contains(err.Error(), leaked) {
			t.Fatalf("error %q prints %q", err, leaked)
		}
	}
}

func TestYAMLLineNamesALineOrSaysUnknown(t *testing.T) {
	t.Parallel()

	if got := yamlLine(errors.New("yaml: line 7: did not find")); got != "line 7" {
		t.Fatalf("yamlLine = %q", got)
	}
	if got := yamlLine(errors.New("boom")); got != "an unknown line" {
		t.Fatalf("yamlLine without a line = %q", got)
	}
}

func TestLocalContextFilesReadsTheDeclaredNames(t *testing.T) {
	t.Parallel()

	doc, err := Parse("schema: rhino/repo-config/v2\ncontext:\n  file: agent-context.local.yml\n  example: agent-context.local.example.yml\n")
	if err != nil {
		t.Fatal(err)
	}
	file, example, declared, err := doc.LocalContextFiles()
	if err != nil || !declared || file != "agent-context.local.yml" || example != "agent-context.local.example.yml" {
		t.Fatalf("LocalContextFiles = %q, %q, %v, %v", file, example, declared, err)
	}
}

func TestLocalContextFilesRefusesEachBadDeclaration(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name, group, want string
	}{
		{"absent group", "", ""},
		{"null group", "context:\n", ""},
		{"group not a mapping", "context: nope\n", "context must be a mapping"},
		{"unknown key", "context:\n  file: a.yml\n  example: b.yml\n  extra: c\n", "context names unknown key"},
		{"file missing", "context:\n  example: b.yml\n", "context.file must name a file at the repository root"},
		{"file with a folder", "context:\n  file: sub/a.yml\n  example: b.yml\n", "context.file must be a plain file name"},
		{"example dot-dot", "context:\n  file: a.yml\n  example: \"..\"\n", "context.example must be a plain file name"},
		{"same names", "context:\n  file: a.yml\n  example: a.yml\n", "must name different files"},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			doc, err := Parse("schema: rhino/repo-config/v2\n" + testCase.group)
			if err != nil {
				t.Fatal(err)
			}
			_, _, declared, err := doc.LocalContextFiles()
			if testCase.want == "" {
				if declared || err != nil {
					t.Fatalf("declared=%v err=%v, want undeclared", declared, err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), testCase.want) {
				t.Fatalf("error = %v, want %q", err, testCase.want)
			}
		})
	}
}

func TestDecodeLocalContextRefusesASecondYAMLDocument(t *testing.T) {
	t.Parallel()

	cases := []struct{ name, text, want string }{
		{"second document with content", "contexts: []\n---\ncontexts: []\n", "more than one YAML document"},
		{"second empty document", "contexts: []\n---\n", "more than one YAML document"},
		{"broken trailing content", "contexts: []\n---\n: [\n", "is not valid YAML"},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			_, err := DecodeLocalContext("agent-context.local.yml", []byte(testCase.text))
			if err == nil || !strings.Contains(err.Error(), testCase.want) {
				t.Fatalf("error = %v, want it to contain %q", err, testCase.want)
			}
		})
	}
}

func TestDecodeLocalContextNeverEchoesAnUnknownKey(t *testing.T) {
	t.Parallel()

	for _, text := range []string{"surprise: example-value-123\n", "\"surprise\\ax\": example-value-123\n"} {
		_, err := DecodeLocalContext("agent-context.local.yml", []byte(text))
		if err == nil || !strings.Contains(err.Error(), "unknown field") {
			t.Fatalf("%q: error = %v, want an unknown field", text, err)
		}
		for _, leaked := range []string{"surprise", "example-value-123", "\a"} {
			if strings.Contains(err.Error(), leaked) {
				t.Fatalf("%q: error %q echoes %q", text, err, leaked)
			}
		}
	}
}

func TestOneLineRefusesSeparatorsAndControlCharacters(t *testing.T) {
	t.Parallel()

	values := map[string]string{
		"line separator":      `"a\Lb"`,
		"paragraph separator": `"a\Pb"`,
		"escape":              `"a\eb"`,
		"tab":                 `"a\tb"`,
		"bell":                `"a\ab"`,
	}
	for name, quoted := range values {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			text := "contexts:\n  - name: example-vault\n    when_to_use: " + quoted + "\n    path: ~/vaults/a\n    access: read_only\n"
			_, err := DecodeLocalContext("agent-context.local.yml", []byte(text))
			if err == nil || !strings.Contains(err.Error(), "must be one line") {
				t.Fatalf("error = %v, want a one-line refusal", err)
			}
		})
	}
}

func TestSSHAliasRefusesEveryNumericAddressForm(t *testing.T) {
	t.Parallel()

	for _, alias := range []string{"192.0.2.", "0x7f.0.0.1", "2130706433", "010.0.0.1", "0x7f000001", "192.0.2"} {
		text := "machines:\n  - name: example-server\n    when_to_use: x\n    ssh: \"" + alias + "\"\n    path: ~/example-projects\n"
		_, err := DecodeLocalContext("agent-context.local.yml", []byte(text))
		if err == nil || !strings.Contains(err.Error(), "not an IP address") {
			t.Fatalf("ssh %q: error = %v, want an IP-address refusal", alias, err)
		}
	}
}

func TestHostsRefusesAnEmptyList(t *testing.T) {
	t.Parallel()

	texts := []string{
		"contexts:\n  - name: example-vault\n    when_to_use: x\n    path: ~/vaults/a\n    access: read_only\n    hosts: []\n",
		"machines:\n  - name: example-server\n    when_to_use: x\n    ssh: example-server\n    path: ~/example-projects\n    hosts: []\n",
	}
	for _, text := range texts {
		_, err := DecodeLocalContext("agent-context.local.yml", []byte(text))
		if err == nil || !strings.Contains(err.Error(), "must not be empty") {
			t.Fatalf("error = %v, want an empty-hosts refusal", err)
		}
	}
}
