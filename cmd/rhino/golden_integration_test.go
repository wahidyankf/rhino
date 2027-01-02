// Integration level: this file reaches the real host, so the default build omits it (see .golangci.yml).

//go:build integration

package main

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/wahidyankf/rhino/tests/bdd/vault/fakebw"
)

// These tests hold the public output of the built binary to the golden files
// under testdata/golden: every leaf command in text and JSON, help at every
// level, and the refusals, each with its exit status and both streams. A run
// rewrites the files only when updateVariable is set to "1".

const (
	goldenDirectory = "testdata/golden"
	updateVariable  = "RHINO_UPDATE_GOLDEN"
	goldenSuffix    = ".golden"
)

// goldenScenario is one invocation against one synthetic repository.
type goldenScenario struct {
	name  string
	args  []string
	files map[string]string
	// private names repository files, with their content, that only their owner
	// may read, and tools names executables on PATH.
	private map[string]string
	tools   map[string]string
	// git makes the repository a Git repository with every file staged that
	// its ignore rules allow; commit also commits them.
	git, commit bool
	// after are rhino invocations run before the captured one, and staged are
	// files written and staged after the commit.
	after  [][]string
	staged map[string]string
	// vault is the state of the fake Bitwarden CLI on PATH, none when nil.
	vault *fakebw.Vault
	env   []string
	stdin string
}

// goldenGroup is the scenarios one golden file holds. Both formats of each
// scenario are captured when twoFormats is set.
type goldenGroup struct {
	name       string
	twoFormats bool
	scenarios  []goldenScenario
}

// goldenBinaries are the built executables every scenario runs.
type goldenBinaries struct {
	rhino, fakeBW string
}

func buildGoldenBinaries(t *testing.T) goldenBinaries {
	t.Helper()
	dir := t.TempDir()
	rhino := filepath.Join(dir, "rhino")
	if out, err := exec.CommandContext(t.Context(), "go", "build", "-o", rhino, ".").CombinedOutput(); err != nil {
		t.Fatalf("go build rhino: %v\n%s", err, out)
	}
	fake, err := fakebw.Build(dir)
	if err != nil {
		t.Fatalf("build the fake bw: %v", err)
	}
	return goldenBinaries{rhino: rhino, fakeBW: fake}
}

// goldenRun is one scenario's private directories.
type goldenRun struct {
	work, repo, bin, home, tmp string
	env                        []string
}

func writeGoldenFile(t *testing.T, root, path, content string, mode fs.FileMode) {
	t.Helper()
	full := filepath.Join(root, filepath.FromSlash(path))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatalf("create directory for %s: %v", path, err)
	}
	if err := os.WriteFile(full, []byte(content), mode); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
	if err := os.Chmod(full, mode); err != nil {
		t.Fatalf("set mode of %s: %v", path, err)
	}
}

// newGoldenRun lays out the scenario's repository, tools, and environment.
func newGoldenRun(t *testing.T, binaries goldenBinaries, scenario *goldenScenario) goldenRun {
	t.Helper()
	work := t.TempDir()
	run := goldenRun{
		work: work, repo: filepath.Join(work, "repository"), bin: filepath.Join(work, "bin"),
		home: filepath.Join(work, "home"), tmp: filepath.Join(work, "tmp"),
	}
	for _, dir := range []string{run.repo, run.bin, run.home, run.tmp} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatalf("create %s: %v", dir, err)
		}
	}
	for path, content := range scenario.files {
		writeGoldenFile(t, run.repo, path, content, 0o644)
	}
	for path, content := range scenario.private {
		writeGoldenFile(t, run.repo, path, content, 0o600)
	}
	for path, content := range scenario.tools {
		writeGoldenFile(t, run.bin, path, content, 0o755)
	}
	// The environment is closed: nothing the surrounding run exports, such as
	// a gate surface or a vault session, reaches the binary.
	run.env = append([]string{
		"PATH=" + run.bin + string(os.PathListSeparator) + os.Getenv("PATH"),
		"HOME=" + run.home, "TMPDIR=" + run.tmp, "LC_ALL=C", "TZ=UTC",
		"GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=" + os.DevNull,
		"GIT_AUTHOR_NAME=Golden", "GIT_AUTHOR_EMAIL=golden@example.invalid", "GIT_AUTHOR_DATE=2000-01-01T00:00:00Z",
		"GIT_COMMITTER_NAME=Golden", "GIT_COMMITTER_EMAIL=golden@example.invalid", "GIT_COMMITTER_DATE=2000-01-01T00:00:00Z",
	}, scenario.env...)
	if scenario.vault != nil {
		state := filepath.Join(work, "vault-state.json")
		if err := scenario.vault.Save(state); err != nil {
			t.Fatal(err)
		}
		if err := fakebw.InstallWrapper(run.bin, binaries.fakeBW, state, filepath.Join(work, "bw-calls.log")); err != nil {
			t.Fatal(err)
		}
	}
	run.prepare(t, binaries, scenario)
	return run
}

// prepare brings the repository to the state the captured invocation starts
// from.
func (run *goldenRun) prepare(t *testing.T, binaries goldenBinaries, scenario *goldenScenario) {
	t.Helper()
	if scenario.git {
		run.gitCommand(t, "init", "--quiet", "--initial-branch=main")
		run.gitCommand(t, "add", "--all")
	}
	if scenario.commit {
		run.gitCommand(t, "commit", "--quiet", "--message", "test: golden fixture")
	}
	for path, content := range scenario.staged {
		writeGoldenFile(t, run.repo, path, content, 0o644)
		run.gitCommand(t, "add", "--force", path)
	}
	for _, args := range scenario.after {
		if status, _, stderr := run.execute(t, binaries.rhino, args, ""); status != 0 {
			t.Fatalf("%s: preparation %v exited %d: %s", scenario.name, args, status, stderr)
		}
	}
}

func (run *goldenRun) gitCommand(t *testing.T, args ...string) {
	t.Helper()
	command := exec.CommandContext(t.Context(), "git", args...)
	command.Dir = run.repo
	command.Env = run.env
	if out, err := command.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

// execute starts program in the repository and returns its exit status and
// both streams.
func (run *goldenRun) execute(t *testing.T, program string, args []string, stdin string) (int, string, string) {
	t.Helper()
	command := exec.CommandContext(t.Context(), program, args...)
	command.Dir = run.repo
	command.Env = run.env
	command.Stdin = strings.NewReader(stdin)
	var stdout, stderr bytes.Buffer
	command.Stdout = &stdout
	command.Stderr = &stderr
	err := command.Run()
	if err == nil {
		return 0, stdout.String(), stderr.String()
	}
	var exit *exec.ExitError
	if !errors.As(err, &exit) {
		t.Fatalf("start %v: %v", args, err)
	}
	return exit.ExitCode(), stdout.String(), stderr.String()
}

// normalise replaces what differs between machines and builds: the
// scenario's directories and the unstamped build identity.
func (run *goldenRun) normalise(t *testing.T, text string) string {
	t.Helper()
	resolved, err := filepath.EvalSymlinks(run.work)
	if err != nil {
		t.Fatalf("resolve %s: %v", run.work, err)
	}
	pairs := make([]string, 0, 12)
	for _, work := range []string{resolved, run.work} {
		pairs = append(pairs, filepath.Join(work, "repository"), "<repository>", work, "<work>")
	}
	pairs = append(pairs, "v0.0.0-dev", "<version>", strings.Repeat("0", 40), "<commit>")
	return strings.NewReplacer(pairs...).Replace(text)
}

// writeStream records one stream byte for byte: each line behind a bar, and a
// mark when the last line has no newline.
func writeStream(out *strings.Builder, name, text string) {
	out.WriteString(name + ":\n")
	if text == "" {
		return
	}
	body, complete := strings.CutSuffix(text, "\n")
	for line := range strings.SplitSeq(body, "\n") {
		out.WriteString("|" + line + "\n")
	}
	if !complete {
		out.WriteString("\\ no newline at end\n")
	}
}

// capture runs one scenario in one repository of its own and renders what it
// observed.
func capture(t *testing.T, binaries goldenBinaries, scenario *goldenScenario, label string, args []string) string {
	t.Helper()
	run := newGoldenRun(t, binaries, scenario)
	status, stdout, stderr := run.execute(t, binaries.rhino, args, scenario.stdin)
	words := make([]string, 0, len(args))
	for _, arg := range args {
		if arg == "" || strings.ContainsAny(arg, " \t\n\"'") {
			arg = strconv.Quote(arg)
		}
		words = append(words, arg)
	}
	var out strings.Builder
	fmt.Fprintf(&out, "=== %s\n$ %s\nexit: %d\n", label, strings.Join(append([]string{"rhino"}, words...), " "), status)
	writeStream(&out, "stdout", run.normalise(t, stdout))
	writeStream(&out, "stderr", run.normalise(t, stderr))
	return out.String()
}

// render is the golden file one group should hold.
func (group *goldenGroup) render(t *testing.T, binaries goldenBinaries) string {
	t.Helper()
	var blocks []string
	for i := range group.scenarios {
		scenario := &group.scenarios[i]
		if !group.twoFormats {
			blocks = append(blocks, capture(t, binaries, scenario, scenario.name, scenario.args))
			continue
		}
		jsonArgs := append(slices.Clone(scenario.args), "--output", "json")
		blocks = append(blocks,
			capture(t, binaries, scenario, scenario.name+" (text)", scenario.args),
			capture(t, binaries, scenario, scenario.name+" (json)", jsonArgs))
	}
	return strings.Join(blocks, "\n")
}

// firstDifference names the first line two golden texts disagree on.
func firstDifference(want, got string) string {
	wantLines, gotLines := strings.Split(want, "\n"), strings.Split(got, "\n")
	heading := ""
	for index := range max(len(wantLines), len(gotLines)) {
		wantLine, gotLine := "<end of file>", "<end of file>"
		if index < len(wantLines) {
			wantLine = wantLines[index]
		}
		if index < len(gotLines) {
			gotLine = gotLines[index]
		}
		if strings.HasPrefix(wantLine, "=== ") {
			heading = wantLine
		}
		if wantLine != gotLine {
			return fmt.Sprintf("line %d (%s)\n  golden: %q\n  binary: %q", index+1, heading, wantLine, gotLine)
		}
	}
	return ""
}

func TestGoldenOutputOfTheBuiltBinary(t *testing.T) {
	t.Parallel()

	binaries := buildGoldenBinaries(t)
	update := os.Getenv(updateVariable) == "1"
	for _, group := range goldenGroups() {
		t.Run(group.name, func(t *testing.T) {
			t.Parallel()

			path := filepath.Join(goldenDirectory, group.name+goldenSuffix)
			got := group.render(t, binaries)
			if update {
				writeGoldenFile(t, ".", path, got, 0o644)
				return
			}
			want, err := os.ReadFile(path)
			if err != nil {
				t.Fatalf("read golden file: %v (write it with %s=1)", err, updateVariable)
			}
			if string(want) != got {
				t.Errorf("%s differs at %s", path, firstDifference(string(want), got))
			}
		})
	}
}

// TestGoldenFilesAreExactlyTheGroups refuses a golden file no group writes, so
// a removed group cannot leave a file that looks like a held contract.
func TestGoldenFilesAreExactlyTheGroups(t *testing.T) {
	t.Parallel()

	groups := goldenGroups()
	want := make([]string, 0, len(groups))
	for _, group := range groups {
		want = append(want, group.name+goldenSuffix)
	}
	slices.Sort(want)
	entries, err := os.ReadDir(goldenDirectory)
	if err != nil {
		t.Fatalf("read %s: %v", goldenDirectory, err)
	}
	got := make([]string, 0, len(entries))
	for _, entry := range entries {
		got = append(got, entry.Name())
	}
	if !slices.Equal(got, want) {
		t.Errorf("golden files = %v, want %v", got, want)
	}
}

// offeredLeaves reads the command paths the root help lists.
func offeredLeaves(t *testing.T, help string) []string {
	t.Helper()
	_, commands, found := strings.Cut(help, "\nCommands:\n")
	commands, _, ended := strings.Cut(commands, "\n\n")
	if !found || !ended {
		t.Fatalf("--help holds no command block:\n%s", help)
	}
	var offered []string
	for line := range strings.SplitSeq(commands, "\n") {
		// Each line is "  rhino <path padded><summary>", the summary starting
		// with a capital.
		words := strings.Fields(line)[1:]
		end := slices.IndexFunc(words, func(word string) bool { return word != strings.ToLower(word) })
		offered = append(offered, strings.Join(words[:max(end, 0)], " "))
	}
	return offered
}

// TestGoldenCapturesEveryLeafTheBinaryOffers holds the captured leaf list to
// the commands the binary's own help names, so a new leaf fails until it has
// a capture.
func TestGoldenCapturesEveryLeafTheBinaryOffers(t *testing.T) {
	t.Parallel()

	binaries := buildGoldenBinaries(t)
	run := newGoldenRun(t, binaries, &goldenScenario{name: "help"})
	status, stdout, stderr := run.execute(t, binaries.rhino, []string{"--help"}, "")
	if status != 0 {
		t.Fatalf("--help exited %d: %s", status, stderr)
	}
	if offered := offeredLeaves(t, stdout); !slices.Equal(offered, goldenLeaves()) {
		t.Fatalf("the binary offers %q, the golden list holds %q", offered, goldenLeaves())
	}
	groups := goldenGroups()
	for _, leaf := range goldenLeaves() {
		name := strings.ReplaceAll(leaf, " ", "-")
		index := slices.IndexFunc(groups, func(group goldenGroup) bool { return group.name == name })
		if index < 0 || !groups[index].twoFormats || len(groups[index].scenarios) == 0 {
			t.Errorf("leaf %q is not captured in both formats", leaf)
			continue
		}
		for _, scenario := range groups[index].scenarios {
			if !strings.HasPrefix(strings.Join(scenario.args, " ")+" ", leaf+" ") {
				t.Errorf("group %q holds %v, which is not that leaf", name, scenario.args)
			}
		}
	}
}
