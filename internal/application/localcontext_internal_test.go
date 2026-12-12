package application

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/wahidyankf/rhino/internal/application/config"
)

const localDeclared = "schema: rhino/repo-config/v2\ncontext:\n  file: agent-context.local.yml\n  example: agent-context.local.example.yml\n"

const localFullFile = "projects_root: \"~/example-projects\"\ncontexts:\n  - name: example-vault\n    when_to_use: When a task needs my personal notes.\n    path: ~/vaults/example-vault\n    access: read_only\n    notes:\n      - Prefer the agent that runs there.\nmachines:\n  - name: this-desk\n    when_to_use: When this desk runs a long check.\n    ssh: this-desk\n    path: ~/example-projects\n    hostname: this-desk\n  - name: example-server\n    when_to_use: When a long check should run off this machine.\n    ssh: example-server\n    path: ~/example-projects\n"

// localFileTree is a repository tree with a machine-local file boundary whose reads and hostname are fixed by
// the test.
type localFileTree struct {
	Tree

	read     func(string) ([]byte, error)
	primary  func(string) ([]byte, error)
	hostname string
	hostErr  error
}

// ReadPrimaryLocalFile reads the primary checkout's copy, or reports it absent when the test names no primary.
func (t localFileTree) ReadPrimaryLocalFile(name string) ([]byte, error) {
	if t.primary == nil {
		return nil, ErrLocalFileMissing
	}
	return t.primary(name)
}

// plainTree is a repository tree with no machine-local file boundary.
type plainTree struct{ Tree }

func (t localFileTree) ReadLocalFile(name string) ([]byte, error) { return t.read(name) }

func (t localFileTree) MachineHostname() (string, error) { return t.hostname, t.hostErr }

// localFiles answers reads of the named files, and reports every other name as absent.
func localFiles(files map[string]string) func(string) ([]byte, error) {
	return func(name string) ([]byte, error) {
		text, ok := files[name]
		if !ok {
			return nil, ErrLocalFileMissing
		}
		return []byte(text), nil
	}
}

func localTreeWith(read func(string) ([]byte, error), host string) localFileTree {
	return localFileTree{read: read, hostname: host}
}

func parseLocalDocument(t *testing.T, text string) *config.Document {
	t.Helper()
	document, err := config.Parse(text)
	if err != nil {
		t.Fatalf("document refused: %v", err)
	}
	return document
}

func TestContextListRefusesAnUndeclaredContext(t *testing.T) {
	t.Parallel()

	document := parseLocalDocument(t, "schema: rhino/repo-config/v2\n")
	out := contextList(document, localTreeWith(localFiles(nil), "example-desk"), false, Text)
	if out.ExitCode != 2 || !strings.Contains(out.Stderr, "context is not declared") {
		t.Fatalf("undeclared context = %+v", out)
	}
}

func TestContextListNeedsTheMachineLocalBoundary(t *testing.T) {
	t.Parallel()

	document := parseLocalDocument(t, localDeclared)
	out := contextList(document, plainTree{}, false, Text)
	if out.ExitCode != 2 || !strings.Contains(out.Stderr, "no machine-local file boundary") {
		t.Fatalf("tree without the boundary = %+v", out)
	}
}

func TestContextListReportsNoneWhenTheFileIsAbsent(t *testing.T) {
	t.Parallel()

	document := parseLocalDocument(t, localDeclared)
	text := contextList(document, localTreeWith(localFiles(nil), "example-desk"), false, Text)
	if text.ExitCode != 0 || text.Stdout != "context: none\n" {
		t.Fatalf("absent file text = %+v", text)
	}
	body := contextList(document, localTreeWith(localFiles(nil), "example-desk"), false, JSON)
	var listing map[string]any
	if err := json.Unmarshal([]byte(body.Stdout), &listing); err != nil || listing["status"] != "none" {
		t.Fatalf("absent file JSON = %q, %v", body.Stdout, err)
	}
}

func TestContextListRefusesEachReadFailureByFileName(t *testing.T) {
	t.Parallel()

	document := parseLocalDocument(t, localDeclared)
	cases := []struct {
		name string
		err  error
		want string
	}{
		{"too large", ErrLocalFileTooLarge, "larger than the 64 KiB limit"},
		{"not a regular file", ErrLocalFileUnsafe, "must be a regular file"},
		{"unreadable", ErrLocalFileUnreadable, "cannot be read"},
		{"any other failure", errors.New("boom"), "cannot be read"},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			read := func(string) ([]byte, error) { return nil, testCase.err }
			out := contextList(document, localTreeWith(read, "example-desk"), false, Text)
			if out.ExitCode != 2 || !strings.Contains(out.Stderr, "agent-context.local.yml") || !strings.Contains(out.Stderr, testCase.want) {
				t.Fatalf("read failure = %+v", out)
			}
		})
	}
}

func TestContextListRefusesAnInvalidFileWithoutPrintingItsValue(t *testing.T) {
	t.Parallel()

	document := parseLocalDocument(t, localDeclared)
	tree := localTreeWith(localFiles(map[string]string{"agent-context.local.yml": "surprise: example-value-123\n"}), "example-desk")
	out := contextList(document, tree, false, Text)
	if out.ExitCode != 2 || !strings.Contains(out.Stderr, "unknown field") || strings.Contains(out.Stderr, "surprise") || strings.Contains(out.Stderr, "example-value-123") {
		t.Fatalf("invalid file = %+v", out)
	}
}

func TestContextListRefusesAnUnreadableHostname(t *testing.T) {
	t.Parallel()

	document := parseLocalDocument(t, localDeclared)
	tree := localFileTree{read: localFiles(map[string]string{"agent-context.local.yml": "contexts: []\n"}), hostErr: errors.New("no hostname")}
	out := contextList(document, tree, false, Text)
	if out.ExitCode != 2 || !strings.Contains(out.Stderr, "hostname cannot be read") {
		t.Fatalf("hostname failure = %+v", out)
	}
}

func TestContextListRendersTheTextListingForThisMachine(t *testing.T) {
	t.Parallel()

	document := parseLocalDocument(t, localDeclared)
	tree := localTreeWith(localFiles(map[string]string{"agent-context.local.yml": localFullFile}), "This-Desk.example")
	out := contextList(document, tree, false, Text)
	want := "projects_root: ~/example-projects\n" +
		"self: this-desk\n" +
		"contexts:\n" +
		"- example-vault [read_only]\n" +
		"  when_to_use: When a task needs my personal notes.\n" +
		"  path: ~/vaults/example-vault\n" +
		"  note: Prefer the agent that runs there.\n" +
		"machines:\n" +
		"- example-server\n" +
		"  when_to_use: When a long check should run off this machine.\n" +
		"  ssh: example-server\n" +
		"  path: ~/example-projects\n" +
		"reminder: an entry with access read_only is for reading; never write to its path.\n"
	if out.ExitCode != 0 || out.Stdout != want {
		t.Fatalf("text listing = %q (exit %d), want %q", out.Stdout, out.ExitCode, want)
	}
}

//nolint:cyclop // Each branch is an independent assertion that fails the test, so the test has no control flow of its own.
func TestContextListRendersTheJSONListingWithSchemaVersionOne(t *testing.T) {
	t.Parallel()

	document := parseLocalDocument(t, localDeclared)
	tree := localTreeWith(localFiles(map[string]string{"agent-context.local.yml": localFullFile}), "this-desk")
	out := contextList(document, tree, false, JSON)
	var listing struct {
		SchemaVersion int    `json:"schemaVersion"`
		Status        string `json:"status"`
		Self          string `json:"self"`
		ProjectsRoot  string `json:"projectsRoot"`
		Contexts      []struct {
			Name  string   `json:"name"`
			Notes []string `json:"notes"`
		} `json:"contexts"`
		Machines []struct {
			Name string `json:"name"`
		} `json:"machines"`
	}
	if err := json.Unmarshal([]byte(out.Stdout), &listing); err != nil {
		t.Fatalf("JSON listing = %q: %v", out.Stdout, err)
	}
	if listing.SchemaVersion != 1 || listing.Status != "listed" || listing.Self != "this-desk" || listing.ProjectsRoot != "~/example-projects" {
		t.Fatalf("JSON header = %+v", listing)
	}
	if len(listing.Contexts) != 1 || listing.Contexts[0].Name != "example-vault" || len(listing.Contexts[0].Notes) != 1 {
		t.Fatalf("JSON contexts = %+v", listing.Contexts)
	}
	if len(listing.Machines) != 1 || listing.Machines[0].Name != "example-server" {
		t.Fatalf("JSON machines = %+v", listing.Machines)
	}
}

func TestContextListEmptyFileSaysNoneEverywhere(t *testing.T) {
	t.Parallel()

	document := parseLocalDocument(t, localDeclared)
	tree := localTreeWith(localFiles(map[string]string{"agent-context.local.yml": "contexts: []\n"}), "example-desk")
	text := contextList(document, tree, false, Text)
	want := "projects_root: none\nself: none\ncontexts: none\nmachines: none\nreminder: an entry with access read_only is for reading; never write to its path.\n"
	if text.Stdout != want {
		t.Fatalf("empty text listing = %q", text.Stdout)
	}
	body := contextList(document, tree, false, JSON)
	var listing map[string]any
	if err := json.Unmarshal([]byte(body.Stdout), &listing); err != nil || listing["status"] != "none" {
		t.Fatalf("empty JSON listing = %q, %v", body.Stdout, err)
	}
	if !strings.Contains(body.Stdout, "\"contexts\":[]") || !strings.Contains(body.Stdout, "\"machines\":[]") {
		t.Fatalf("empty JSON lists are not arrays: %q", body.Stdout)
	}
}

func TestContextListReadsTheExampleWhenAsked(t *testing.T) {
	t.Parallel()

	document := parseLocalDocument(t, localDeclared)
	var asked []string
	read := func(name string) ([]byte, error) {
		asked = append(asked, name)
		return []byte("contexts: []\n"), nil
	}
	out := contextList(document, localTreeWith(read, "example-desk"), true, Text)
	if out.ExitCode != 0 || len(asked) != 1 || asked[0] != "agent-context.local.example.yml" {
		t.Fatalf("example read asked %v, out %+v", asked, out)
	}
}

func TestLocalContextHelpersAgreeOnHostsAndEmptyValues(t *testing.T) {
	t.Parallel()

	if got := shortHostname("Box.Example.net"); got != "box" {
		t.Fatalf("shortHostname = %q", got)
	}
	if !appliesTo(nil, "box") || !appliesTo([]string{"Box"}, "box") || appliesTo([]string{"other"}, "box") {
		t.Fatal("appliesTo does not match hosts case-insensitively")
	}
	if valueOrNone("") != "none" || valueOrNone("x") != "x" {
		t.Fatal("valueOrNone")
	}
	if got := nonNil(nil); got == nil || len(got) != 0 {
		t.Fatalf("nonNil(nil) = %#v", got)
	}
}

func TestHelpListsTheExampleFlagForContextList(t *testing.T) {
	t.Parallel()

	text, ok := HelpFor([]string{"context", "list"})
	if !ok || !strings.Contains(text, "--example") {
		t.Fatalf("help for context list = %q, want the --example flag", text)
	}
}

func TestContextListRefusesAMissingTrackedExample(t *testing.T) {
	t.Parallel()

	document := parseLocalDocument(t, localDeclared)
	out := contextList(document, localTreeWith(localFiles(nil), "example-desk"), true, Text)
	if out.ExitCode != 2 || !strings.Contains(out.Stderr, "agent-context.local.example.yml") || !strings.Contains(out.Stderr, "tracked example is absent") {
		t.Fatalf("missing example = %+v", out)
	}
}

func TestContextListReadsThePrimaryCheckoutOnlyWhenTheWorktreeHasNoFile(t *testing.T) {
	t.Parallel()

	document := parseLocalDocument(t, localDeclared)
	primary := localFiles(map[string]string{"agent-context.local.yml": "contexts: []\n"})
	tree := localFileTree{read: localFiles(nil), primary: primary, hostname: "example-desk"}
	out := contextList(document, tree, false, Text)
	if out.ExitCode != 0 || out.Stdout == "context: none\n" {
		t.Fatalf("primary copy not read: %+v", out)
	}
	cases := []struct {
		name string
		err  error
		want string
	}{
		{"not owned", ErrLocalFileNotOwned, "not owned by the current user"},
		{"writable", ErrLocalFileWritable, "run chmod go-w on it"},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			refused := localFileTree{read: localFiles(nil), primary: func(string) ([]byte, error) { return nil, testCase.err }, hostname: "example-desk"}
			out := contextList(document, refused, false, Text)
			if out.ExitCode != 2 || !strings.Contains(out.Stderr, testCase.want) {
				t.Fatalf("primary refusal = %+v", out)
			}
		})
	}
}

// linkedFiles is the git directory of a linked worktree at gitdir: its commondir and its back-link.
func linkedFiles(gitdir, common, back string) map[string]string {
	return map[string]string{gitdir + "/commondir": common, gitdir + "/gitdir": back}
}

func TestLinkedPrimaryRootResolvesOnlyALinkedWorktree(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name, gitFile string
		files         map[string]string
		want          string
		ok            bool
	}{
		{"absolute gitdir, relative commondir, back-link", "gitdir: /p/.git/worktrees/w\n", linkedFiles("/p/.git/worktrees/w", "../..\n", "/work/.git\n"), "/p", true},
		{"relative gitdir resolved from the worktree", "gitdir: ../p/.git/worktrees/w\n", linkedFiles("/p/.git/worktrees/w", "../..\n", "/work/.git\n"), "/p", true},
		{"absolute commondir", "gitdir: /p/.git/worktrees/w\n", linkedFiles("/p/.git/worktrees/w", "/p/.git\n", "/work/.git\n"), "/p", true},
		{"no gitdir prefix", "not a gitdir\n", linkedFiles("/p/.git/worktrees/w", "../..\n", "/work/.git\n"), "", false},
		{"empty gitdir", "gitdir:   \n", nil, "", false},
		{"no commondir (separate git directory)", "gitdir: /p/.git/worktrees/w\n", map[string]string{"/p/.git/worktrees/w/gitdir": "/work/.git\n"}, "", false},
		{"empty commondir", "gitdir: /p/.git/worktrees/w\n", linkedFiles("/p/.git/worktrees/w", "  \n", "/work/.git\n"), "", false},
		{"bare repository: common base name is not .git", "gitdir: /b/bare.git/worktrees/w\n", linkedFiles("/b/bare.git/worktrees/w", "../..\n", "/work/.git\n"), "", false},
		{"submodule: git directory is not under worktrees", "gitdir: /p/.git/modules/sub\n", linkedFiles("/p/.git/modules/sub", "../..\n", "/work/.git\n"), "", false},
		{"commondir names an unrelated repository", "gitdir: /p/.git/worktrees/w\n", linkedFiles("/p/.git/worktrees/w", "/other/.git\n", "/work/.git\n"), "", false},
		{"back-link names another worktree", "gitdir: /p/.git/worktrees/w\n", linkedFiles("/p/.git/worktrees/w", "../..\n", "/elsewhere/.git\n"), "", false},
		{"relative back-link, as git worktree --relative-paths writes it", "gitdir: ../p/.git/worktrees/w\n", linkedFiles("/p/.git/worktrees/w", "../..\n", "../../../../work/.git\n"), "/p", true},
		{"relative back-link names another worktree", "gitdir: /p/.git/worktrees/w\n", linkedFiles("/p/.git/worktrees/w", "../..\n", "../work/.git\n"), "", false},
		{"empty back-link", "gitdir: /p/.git/worktrees/w\n", linkedFiles("/p/.git/worktrees/w", "../..\n", "  \n"), "", false},
		{"no back-link", "gitdir: /p/.git/worktrees/w\n", map[string]string{"/p/.git/worktrees/w/commondir": "../..\n"}, "", false},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			got, ok := LinkedPrimaryRoot("/work", testCase.gitFile, func(file string) (string, bool) {
				text, found := testCase.files[file]
				return text, found
			})
			if got != testCase.want || ok != testCase.ok {
				t.Fatalf("LinkedPrimaryRoot = %q, %v; want %q, %v", got, ok, testCase.want, testCase.ok)
			}
		})
	}
}

func TestContextListNeverReadsThePrimaryCheckoutForTheExample(t *testing.T) {
	t.Parallel()

	document := parseLocalDocument(t, localDeclared)
	primary := localFiles(map[string]string{"agent-context.local.example.yml": "contexts: []\n"})
	tree := localFileTree{read: localFiles(nil), primary: primary, hostname: "example-desk"}
	out := contextList(document, tree, true, Text)
	if out.ExitCode != 2 || !strings.Contains(out.Stderr, "tracked example is absent") {
		t.Fatalf("example read from the primary checkout: %+v", out)
	}
}
