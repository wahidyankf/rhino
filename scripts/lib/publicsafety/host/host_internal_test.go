package host

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/wahidyankf/rhino/scripts/lib/publicsafety"
)

var errRefused = errors.New("refused")

// exit is a finished program's error.
type exit int

func (e exit) Error() string { return "exit" }

// ExitCode returns the status the program ended with.
func (e exit) ExitCode() int { return int(e) }

// info is a file's description.
type info struct{ mode fs.FileMode }

func (i info) Name() string       { return "name" }
func (i info) Size() int64        { return 0 }
func (i info) Mode() fs.FileMode  { return i.mode }
func (i info) ModTime() time.Time { return time.Time{} }
func (i info) IsDir() bool        { return false }
func (i info) Sys() any           { return nil }

// machine is a fake operating system that records what it was asked.
type machine struct {
	asked  []string
	ran    []*command
	failed string
	output string
	status error
}

func (m *machine) answer(call string) error {
	m.asked = append(m.asked, call)
	if m.failed != "" && strings.HasPrefix(call, m.failed) {
		return errRefused
	}
	return nil
}

func (m *machine) system() system {
	one := func(call string) func(string) error {
		return func(name string) error { return m.answer(call + " " + name) }
	}
	made := func(call string) func(string, fs.FileMode) error {
		return func(name string, mode fs.FileMode) error { return m.answer(call + " " + name + " " + mode.String()) }
	}
	return system{
		access: func(name string, mode uint32) error {
			return m.answer("access " + name + " " + strconv.Itoa(int(mode)))
		},
		stat: func(name string) (fs.FileInfo, error) { return info{mode: 0o640}, m.answer("stat " + name) },
		readFile: func(name string) ([]byte, error) {
			return []byte("content"), m.answer("read " + name)
		},
		writeFile: func(name string, _ []byte, mode fs.FileMode) error {
			return m.answer("write " + name + " " + mode.String())
		},
		mkdirAll: made("mkdir"),
		mkdirTemp: func(parent, pattern string) (string, error) {
			return parent + "/" + pattern, m.answer("temporary " + parent)
		},
		chmod: made("chmod"),
		rename: func(from, to string) error {
			return m.answer("rename " + from + " " + to)
		},
		rmdir:     one("rmdir"),
		removeAll: one("remove"),
		lookPath:  func(name string) (string, error) { return name, m.answer("look " + name) },
		newCommand: func(_ context.Context, name string, arguments ...string) *command {
			return &command{Path: name, Args: append([]string{name}, arguments...)}
		},
		run: func(child *command) error {
			m.ran = append(m.ran, child)
			if child.Stdout != nil {
				if _, err := io.WriteString(child.Stdout, m.output); err != nil {
					return err
				}
			}
			return m.status
		},
	}
}

// ranAs is the command line of the last program that ran.
func (m *machine) ranAs() string { return strings.Join(m.ran[len(m.ran)-1].Args, " ") }

func fileSystem(m *machine) Files {
	return Files{directory: &workingDirectory{path: ""}, system: m.system()}
}

// comparisonOf names what a commit is compared with.
func comparisonOf(commit, parent string, merge bool) publicsafety.Comparison {
	return publicsafety.Comparison{Commit: commit, Parent: parent, Merge: merge}
}

func TestNewWiresEveryPort(t *testing.T) {
	t.Parallel()

	var stream strings.Builder
	made := New(&stream, &stream)
	if made.Files == nil || made.Listing == nil || made.History == nil || made.Matcher == nil ||
		made.Scanner == nil || made.Tools == nil || made.Getenv == nil || made.System == "" || made.Machine == "" {
		t.Fatalf("a port is missing: %+v", made)
	}
}

// Relative names resolve against the entered directory, without being cleaned.
func TestNamesResolveAgainstTheEnteredDirectory(t *testing.T) {
	t.Parallel()

	fake := &machine{asked: nil, ran: nil, failed: "", output: "", status: nil}
	files := fileSystem(fake)
	files.Exists("a")
	files.Enter("/root")
	files.Enter("sub")
	files.Exists("./b")
	files.Exists("/c")
	files.Exists("")
	want := []string{"stat a", "stat /root/sub/./b", "stat /c", "stat "}
	if !slices.Equal(fake.asked, want) {
		t.Errorf("asked %q, want %q", fake.asked, want)
	}
}

// everyFileCall makes each call once and reports which of them succeeded.
func everyFileCall(files Files) map[string]bool {
	_, readErr := files.Read("f")
	_, temporaryErr := files.MakeTemporary("p", "x.*")
	return map[string]bool{
		"readable":    files.Readable("f"),
		"executable":  files.Executable("f"),
		"exists":      files.Exists("f"),
		"read":        readErr == nil,
		"write":       files.Write("f", nil) == nil,
		"mkdir":       files.MakeDirectories("d") == nil,
		"temporary":   temporaryErr == nil,
		"executables": files.MakeExecutable("f") == nil,
		"rename":      files.Rename("a", "b") == nil,
		"rmdir":       files.ClearEmpty("d"),
		"remove":      files.RemoveAll("d") == nil,
	}
}

func TestEveryFileCallReportsItsFailure(t *testing.T) {
	t.Parallel()

	working := &machine{asked: nil, ran: nil, failed: "", output: "", status: nil}
	for call, succeeded := range everyFileCall(fileSystem(working)) {
		if !succeeded {
			t.Errorf("%s failed on a working machine", call)
		}
	}
	for _, want := range []string{
		"access f 4", "access f 1", "write f -rw-------", "mkdir d -rwxr-xr-x", "chmod f -rwxr-x--x",
	} {
		if !slices.Contains(working.asked, want) {
			t.Errorf("never asked %q: %q", want, working.asked)
		}
	}
	for call, failed := range map[string]string{
		"readable": "access", "executable": "access", "exists": "stat", "read": "read", "write": "write",
		"mkdir": "mkdir", "temporary": "temporary", "executables": "chmod", "rename": "rename", "rmdir": "rmdir",
		"remove": "remove",
	} {
		broken := &machine{asked: nil, ran: nil, failed: failed, output: "", status: nil}
		if everyFileCall(fileSystem(broken))[call] {
			t.Errorf("%s succeeded although %s fails", call, failed)
		}
	}
	unseen := &machine{asked: nil, ran: nil, failed: "stat", output: "", status: nil}
	if fileSystem(unseen).MakeExecutable("f") == nil {
		t.Error("a file that cannot be described was made executable")
	}
}

func runner(m *machine) processes {
	return processes{directory: &workingDirectory{path: "/work"}, system: m.system()}
}

func TestAProgramsStatusIsItsExitCode(t *testing.T) {
	t.Parallel()

	for _, each := range []struct {
		err  error
		want int
	}{{nil, 0}, {exit(3), 3}, {exit(-1), notStarted}, {errRefused, notStarted}} {
		fake := &machine{asked: nil, ran: nil, failed: "", output: "", status: each.err}
		got := runner(fake).run(context.Background(), invocation{
			program: "tool", arguments: []string{"-x"}, input: "in", output: nil, errors: nil,
		})
		if got != each.want {
			t.Errorf("%v: status %d, want %d", each.err, got, each.want)
		}
		if child := fake.ran[0]; child.Dir != "/work" || child.WaitDelay != pipeGrace {
			t.Errorf("ran in %q with grace %v", child.Dir, child.WaitDelay)
		}
	}
	if got := (failure{program: "tool", status: 2}).Error(); got != "tool exited 2" {
		t.Errorf("failure says %q", got)
	}
}

// repository is a Git adapter over a fake machine.
func repository(m *machine) Git { return Git{diagnostics: io.Discard, processes: runner(m)} }

func TestEachGitQuestionRunsItsCommand(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	merged := comparisonOf("c", "", true)
	compared := comparisonOf("c", "p", false)
	fake := &machine{asked: nil, ran: nil, failed: "", output: "answer\n\n", status: nil}
	git := repository(fake)
	ask := map[string]func() error{
		"git -C d rev-parse --show-toplevel": func() error { _, err := git.Toplevel(ctx, "d"); return err },
		"git ls-files -z":                    func() error { _, err := git.Tracked(ctx); return err },
		"git cat-file blob :0:n": func() error {
			_, err := git.StagedContent(ctx, "n")
			return err
		},
		"git diff --cached --name-only -z --no-relative --diff-filter=ACMRT": func() error {
			_, err := git.Staged(ctx)
			return err
		},
		"git symbolic-ref --quiet --short HEAD": func() error { _, err := git.CurrentRef(ctx); return err },
		"git rev-list --reverse a..b":           func() error { _, err := git.Commits(ctx, "a", "b"); return err },
		"git log --format=%B a..b":              func() error { _, err := git.Messages(ctx, "a", "b"); return err },
		"git hash-object -t tree /dev/null":     func() error { _, err := git.EmptyTree(ctx); return err },
		"git diff p c -M --name-status -z --diff-filter=ACMRT": func() error {
			_, err := git.Changes(ctx, compared)
			return err
		},
		"git show --format= --remerge-diff c -M -U0 --no-color --no-ext-diff --no-textconv -- :(literal)f :(literal)t": func() error {
			_, err := git.Additions(ctx, merged, "f", "t")
			return err
		},
		"git cat-file blob c:n": func() error { _, err := git.Blob(ctx, "c", "n"); return err },
	}
	for want, call := range ask {
		if err := call(); err != nil || fake.ranAs() != want {
			t.Errorf("%v: ran %q, want %q", err, fake.ranAs(), want)
		}
	}
	name, err := git.CurrentRef(ctx)
	if name != "answer" || err != nil {
		t.Errorf("ref %q %v", name, err)
	}
	if object, found := git.Resolve(ctx, "c^1"); object != "answer" || !found {
		t.Errorf("resolve %q %v", object, found)
	}
}

// On no branch the short commit names the ref.
func TestADetachedHeadIsNamedByItsCommit(t *testing.T) {
	t.Parallel()

	fake := &machine{asked: nil, ran: nil, failed: "", output: "", status: exit(1)}
	if _, err := repository(fake).CurrentRef(context.Background()); err == nil {
		t.Fatal("no failure was reported")
	}
	if fake.ranAs() != "git rev-parse --short HEAD" {
		t.Errorf("ran %q", fake.ranAs())
	}
}

func TestGrepAnswersThreeWays(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	for _, each := range []struct {
		status  error
		usable  bool
		matched bool
		failed  bool
		lines   []string
	}{
		{nil, true, true, false, []string{"2", "14"}},
		{exit(1), true, false, false, nil},
		{exit(2), false, false, true, nil},
	} {
		fake := &machine{asked: nil, ran: nil, failed: "", output: "2:two\n14:x:y\n", status: each.status}
		grep := Grep{processes: runner(fake)}
		matched, matchErr := grep.Matches(ctx, "p", "text")
		lines, linesErr := grep.Lines(ctx, "p", "file")
		if grep.Usable(ctx, "p") != each.usable || matched != each.matched || (matchErr != nil) != each.failed ||
			(linesErr != nil) != each.failed || !slices.Equal(lines, each.lines) {
			t.Errorf("%v: %v %v %q %v", each.status, matched, matchErr, lines, linesErr)
		}
	}
}

// The scanner runs offline, and its records go to the caller alone.
// Grep reads bytes: a NUL byte or a broken UTF-8 sequence hides no line.
func TestGrepReadsEveryFileAsBytes(t *testing.T) {
	t.Parallel()

	fake := &machine{asked: nil, ran: nil, failed: "", output: "", status: nil}
	grep := Grep{processes: runner(fake)}
	for command, ask := range map[string]func() error{
		"grep -anE -- p file": func() error {
			_, err := grep.Lines(context.Background(), "p", "file")
			return err
		},
		"grep -aqE -- p": func() error {
			_, err := grep.Matches(context.Background(), "p", "text")
			return err
		},
	} {
		if err := ask(); err != nil {
			t.Fatal(err)
		}
		if fake.ranAs() != command || !slices.Contains(fake.ran[len(fake.ran)-1].Env, "LC_ALL=C") {
			t.Errorf("ran %q, want %q under LC_ALL=C", fake.ranAs(), command)
		}
	}
}

func TestTheScannerRunsOffline(t *testing.T) {
	t.Parallel()

	fake := &machine{asked: nil, ran: nil, failed: "", output: "records", status: exit(183)}
	records, status := Scanner{processes: runner(fake)}.Scan(context.Background(), "scan", "dir")
	want := "scan filesystem dir --json --no-verification --no-update --fail --fail-on-scan-errors"
	if string(records) != "records" || status != 183 || fake.ranAs() != want || fake.ran[0].Stderr != nil {
		t.Errorf("%q %d %q", records, status, fake.ranAs())
	}
}

func bootstrapper(m *machine) Tools {
	return Tools{stdout: io.Discard, stderr: io.Discard, processes: runner(m)}
}

func TestTheScannerIsBootstrappedWithCurlAndTar(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	fake := &machine{asked: nil, ran: nil, failed: "", output: "abc  name\n", status: nil}
	tools := bootstrapper(fake)
	if err := tools.Download(ctx, "u", "n"); err != nil || fake.ranAs() != "curl -sSfL --max-time 180 -o n u" {
		t.Errorf("%v %q", err, fake.ranAs())
	}
	if err := tools.Extract(ctx, "a", "d"); err != nil || fake.ranAs() != "tar -xzf a -C d trufflehog" {
		t.Errorf("%v %q", err, fake.ranAs())
	}
}

func TestADigestUsesShasumOrSha256sum(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	fake := &machine{asked: nil, ran: nil, failed: "", output: "abc  name\n", status: nil}
	digest, err := bootstrapper(fake).Digest(ctx, "n")
	if digest != "abc" || err != nil || fake.ranAs() != "shasum -a 256 n" {
		t.Errorf("%q %v %q", digest, err, fake.ranAs())
	}
	without := &machine{asked: nil, ran: nil, failed: "look", output: "def  n\n", status: nil}
	if digest, err := bootstrapper(without).Digest(ctx, "n"); digest != "def" || err != nil ||
		without.ranAs() != "sha256sum n" {
		t.Errorf("%q %v %q", digest, err, without.ranAs())
	}
	broken := &machine{asked: nil, ran: nil, failed: "", output: "", status: exit(22)}
	if _, err := bootstrapper(broken).Digest(ctx, "n"); err == nil {
		t.Error("a failed digest was not reported")
	}
	if err := bootstrapper(broken).Download(ctx, "u", "n"); err == nil {
		t.Error("a failed download was not reported")
	}
}
