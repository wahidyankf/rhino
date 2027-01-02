package main

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"reflect"
	"slices"
	"strings"
	"syscall"
	"testing"
)

// errInjected is the failure every injected fault returns.
var errInjected = errors.New("injected failure")

// The checkout every fake machine holds, and the release asked of it.
const (
	headCommit   = "0123456789abcdef0123456789abcdef01234567"
	otherCommit  = "89abcdef0123456789abcdef0123456789abcdef"
	checkoutRoot = "/repo"
	workPath     = "/tmp/rhino-release.1"
)

// exited is a finished program's error, as os/exec reports one.
type exited struct {
	code   int
	waited syscall.WaitStatus
}

func (e exited) Error() string { return "exited" }

// ExitCode returns the status the program ended with, or -1 when a signal ended it.
func (e exited) ExitCode() int { return e.code }

// Sys returns how the program was waited for.
func (e exited) Sys() any { return e.waited }

func status(code int) error { return exited{code: code, waited: 0} }

func killed(waited syscall.WaitStatus) error { return exited{code: -1, waited: waited} }

// entry is one name in the output directory.
type entry string

func (e entry) Name() string               { return string(e) }
func (e entry) IsDir() bool                { return false }
func (e entry) Type() fs.FileMode          { return 0 }
func (e entry) Info() (fs.FileInfo, error) { return nil, errInjected }

// started is one program the build started.
type started struct {
	line        string
	dir         string
	environment []string
}

// machine is a fake host holding a clean checkout of headCommit. Each table of programs is keyed by the start of a
// command line, and the longest key that matches wins.
type machine struct {
	environment []string
	outputs     map[string]string
	unstartable map[string]error
	failures    map[string]error
	arriving    map[string]os.Signal // a signal delivered while the program runs
	files       map[string]string
	entries     []string
	broken      string               // the file call that fails
	during      map[string]os.Signal // a signal delivered by a file call

	ran       []started
	written   map[string]string
	modes     map[string]fs.FileMode
	made      []string
	removed   []string
	signals   chan<- os.Signal
	watched   []os.Signal
	stopped   bool
	forwarded []os.Signal
	received  chan struct{}
	deaf      error // what forwarding a signal returns
}

// newMachine is a healthy checkout that a release builds from.
func newMachine() *machine {
	return &machine{
		environment: []string{"HOME=/home/builder", "PATH=/bin"},
		outputs: map[string]string{
			"git rev-parse --show-toplevel":     checkoutRoot + "\n",
			"git -C /repo rev-parse HEAD":       headCommit + "\n",
			"git -C /repo show -s --format=%ct": "1700000000\n",
		},
		unstartable: map[string]error{},
		failures:    map[string]error{},
		arriving:    map[string]os.Signal{},
		files: map[string]string{
			"/repo/go.mod": "module example.test/m\n\ngo 1.27.5\n",
			"/caller/dist/rhino-aarch64-apple-darwin.tar.gz":      "a",
			"/caller/dist/rhino-aarch64-unknown-linux-gnu.tar.gz": "b",
			"/caller/dist/rhino-x86_64-apple-darwin.tar.gz":       "c",
			"/caller/dist/rhino-x86_64-unknown-linux-gnu.tar.gz":  "d",
		},
		entries: []string{
			"checksums.txt", "notes.tar.gz", "rhino-aarch64-apple-darwin.tar.gz",
			"rhino-aarch64-unknown-linux-gnu.tar.gz", "rhino-x86_64-apple-darwin.tar.gz",
			"rhino-x86_64-unknown-linux-gnu.tar.gz", "rhino.tar.gz",
		},
		broken: "", during: map[string]os.Signal{}, ran: nil, written: map[string]string{},
		modes: map[string]fs.FileMode{}, made: nil, removed: nil, signals: nil, watched: nil, stopped: false,
		forwarded: nil, received: make(chan struct{}), deaf: nil,
	}
}

// longest returns the value of the longest key that starts line.
func longest[T any](table map[string]T, line string) (T, bool) {
	var (
		found T
		best  = -1
	)
	for key, value := range table {
		if strings.HasPrefix(line, key) && len(key) > best {
			found, best = value, len(key)
		}
	}
	return found, best >= 0
}

func (m *machine) fileCall(call string) error {
	if by, ok := m.during[call]; ok {
		m.signals <- by
	}
	if m.broken == call {
		return errInjected
	}
	return nil
}

func (m *machine) system() system {
	calls := system{
		environ: nil, newCommand: nil, start: nil, wait: nil, signal: nil, notify: nil, stop: nil, readFile: nil,
		writeFile: nil, readDir: nil, mkdirAll: nil, mkdirTemp: nil, removeAll: nil, abs: nil,
	}
	m.processSeams(&calls)
	m.fileSeams(&calls)
	return calls
}

// processSeams are the calls that run programs and hear signals.
func (m *machine) processSeams(calls *system) {
	calls.environ = func() []string { return slices.Clone(m.environment) }
	calls.newCommand = func(_ context.Context, name string, arguments ...string) *command {
		return &command{Args: append([]string{name}, arguments...)}
	}
	calls.start = func(child *command) error {
		line := strings.Join(child.Args, " ")
		m.ran = append(m.ran, started{line: line, dir: child.Dir, environment: child.Env})
		if err, ok := longest(m.unstartable, line); ok {
			return err
		}
		return nil
	}
	calls.wait = func(child *command) error {
		line := strings.Join(child.Args, " ")
		if output, ok := longest(m.outputs, line); ok && child.Stdout != nil {
			if _, err := child.Stdout.Write([]byte(output)); err != nil {
				return err
			}
		}
		if by, ok := longest(m.arriving, line); ok {
			m.signals <- by
			<-m.received
		}
		err, _ := longest(m.failures, line)
		return err
	}
	calls.signal = func(_ *os.Process, by os.Signal) error {
		m.forwarded = append(m.forwarded, by)
		close(m.received)
		return m.deaf
	}
	calls.notify = func(to chan<- os.Signal, signals ...os.Signal) { m.signals, m.watched = to, signals }
	calls.stop = func(chan<- os.Signal) { m.stopped = true }
}

// fileSeams are the calls on files and directories.
func (m *machine) fileSeams(calls *system) {
	calls.readFile = func(name string) ([]byte, error) {
		content, ok := m.files[name]
		if err := m.fileCall("read " + name); err != nil || !ok {
			return nil, errInjected
		}
		return []byte(content), nil
	}
	calls.writeFile = func(name string, data []byte, mode fs.FileMode) error {
		m.written[name], m.modes[name] = string(data), mode
		return m.fileCall("write")
	}
	calls.readDir = func(string) ([]os.DirEntry, error) {
		entries := make([]os.DirEntry, 0, len(m.entries))
		for _, name := range m.entries {
			entries = append(entries, entry(name))
		}
		return entries, m.fileCall("list")
	}
	calls.mkdirAll = func(name string, mode fs.FileMode) error {
		m.made, m.modes[name] = append(m.made, name), mode
		return m.fileCall("mkdir")
	}
	calls.mkdirTemp = func(string, string) (string, error) { return workPath, m.fileCall("temporary") }
	calls.removeAll = func(name string) error {
		m.removed = append(m.removed, name)
		return m.fileCall("remove")
	}
	calls.abs = func(name string) (string, error) { return "/caller/" + name, m.fileCall("absolute") }
}

func (m *machine) lines() []string {
	lines := make([]string, 0, len(m.ran))
	for _, each := range m.ran {
		lines = append(lines, each.line)
	}
	return lines
}

// built reports whether any program of the build proper started.
func (m *machine) built() bool {
	return slices.ContainsFunc(m.lines(), func(line string) bool { return strings.HasPrefix(line, "go ") })
}

// release runs the tool for the healthy checkout's release and returns its status and output.
func release(m *machine, arguments ...string) (int, string, string) {
	if arguments == nil {
		arguments = []string{"v1.2.3", headCommit, "dist"}
	}
	var stdout, stderr strings.Builder
	code := execute(arguments, m.system(), &stdout, &stderr)
	return code, stdout.String(), stderr.String()
}

// refusedCase is one invocation the tool refuses before it builds anything.
type refusedCase struct {
	name      string
	arguments []string
	prepare   func(*machine)
	code      int
	stderr    string
}

func argumentRefusalCases() []refusedCase {
	const usage = "usage: build-release <version> <commit> <output-dir>\n"
	const version = "version must be a v-prefixed semantic version\n"
	const commit = "commit must be a 40-character lowercase Git object ID\n"
	refused := func(name, message string, arguments ...string) refusedCase {
		return refusedCase{name: name, arguments: arguments, prepare: nil, code: 1, stderr: message}
	}
	return []refusedCase{
		refused("no argument", usage, []string{}...),
		refused("two arguments", usage, "v1.2.3", headCommit),
		refused("four arguments", usage, "v1.2.3", headCommit, "dist", "more"),
		refused("no v", version, "1.2.3", headCommit, "dist"),
		refused("two parts", version, "v1.2", headCommit, "dist"),
		refused("a prerelease", version, "v1.2.3-rc.1", headCommit, "dist"),
		refused("a leading zero", version, "v01.2.3", headCommit, "dist"),
		refused("a second line", version, "v1.2.3\nv9.9.9", headCommit, "dist"),
		refused("a short commit", commit, "v1.2.3", headCommit[1:], "dist"),
		refused("a long commit", commit, "v1.2.3", headCommit+"0", "dist"),
		refused("an uppercase commit", commit, "v1.2.3", strings.ToUpper(headCommit), "dist"),
		refused("a commit that is not hexadecimal", commit, "v1.2.3", "g"+headCommit[1:], "dist"),
	}
}

func checkoutRefusalCases() []refusedCase {
	const unreal = "commit must identify a real Git commit\n"
	const unverified = "release checkout cleanliness could not be verified\n"
	refused := func(name string, code int, message string, prepare func(*machine)) refusedCase {
		return refusedCase{name: name, arguments: nil, prepare: prepare, code: code, stderr: message}
	}
	return []refusedCase{
		refused("outside a checkout", 1, unreal, func(m *machine) {
			m.failures["git rev-parse --show-toplevel"] = status(128)
		}),
		refused("no Git program", 1, unreal, func(m *machine) { m.unstartable["git"] = fs.ErrNotExist }),
		refused("an unknown commit", 1, unreal, func(m *machine) { m.failures["git -C /repo cat-file"] = status(128) }),
		refused("an unreadable head", 128, "", func(m *machine) { m.failures["git -C /repo rev-parse HEAD"] = status(128) }),
		refused("a commit that is not HEAD", 1, "commit must equal checkout HEAD\n", func(m *machine) {
			m.outputs["git -C /repo rev-parse HEAD"] = otherCommit + "\n"
		}),
		refused("an unreadable status", 1, unverified, func(m *machine) {
			m.failures["git -C /repo status"] = status(128)
		}),
		refused("a dirty checkout", 1, "release checkout must be clean, including untracked files\n", func(m *machine) {
			m.outputs["git -C /repo status"] = "?? stray\n"
		}),
	}
}

func TestARefusedInvocationNamesWhyAndBuildsNothing(t *testing.T) {
	t.Parallel()

	for _, each := range slices.Concat(argumentRefusalCases(), checkoutRefusalCases()) {
		t.Run(each.name, func(t *testing.T) {
			t.Parallel()

			fake := newMachine()
			if each.prepare != nil {
				each.prepare(fake)
			}
			code, stdout, stderr := release(fake, each.arguments...)
			if code != each.code || stderr != each.stderr || stdout != "" {
				t.Errorf("status %d, stderr %q, stdout %q; want %d, %q", code, stderr, stdout, each.code, each.stderr)
			}
			if fake.built() || len(fake.made) != 0 || len(fake.written) != 0 {
				t.Errorf("a refused release built %q, made %q, wrote %q", fake.lines(), fake.made, fake.written)
			}
		})
	}
}

func TestTheGoReleaseComesFromGoMod(t *testing.T) {
	t.Parallel()

	const imprecise = "go.mod must name an exact Go release to build with\n"
	for _, each := range []struct{ name, goMod, want, stderr string }{
		{"the go line", "go 1.2.3\n", "go1.2.3", ""},
		{"the toolchain line first", "go 1.2.3\ntoolchain \tgo4.5.6  \n", "go4.5.6", ""},
		{"an imprecise go line", "go 1.2\n", "", imprecise},
		{"an imprecise toolchain line", "go 1.2.3\ntoolchain go1.3rc1\n", "", imprecise},
		{"two toolchain lines", "toolchain go1.2.3\ntoolchain go1.2.4\n", "", imprecise},
		{"no line", "module example.test/m\n", "", imprecise},
		{"a directive split over lines", "toolchain\ngo1.2.3\n", "", imprecise},
	} {
		t.Run(each.name, func(t *testing.T) {
			t.Parallel()

			fake := newMachine()
			fake.files["/repo/go.mod"] = each.goMod
			code, _, stderr := release(fake)
			if stderr != each.stderr {
				t.Fatalf("status %d, stderr %q, want %q", code, stderr, each.stderr)
			}
			if each.want == "" {
				if code != 1 || fake.built() || !slices.Equal(fake.removed, []string{workPath}) {
					t.Errorf("status %d, built %q, removed %q", code, fake.lines(), fake.removed)
				}
				return
			}
			first := slices.IndexFunc(fake.ran, func(run started) bool { return strings.HasPrefix(run.line, "go ") })
			if !slices.Contains(fake.ran[first].environment, "GOTOOLCHAIN="+each.want) {
				t.Errorf("built with %q, want GOTOOLCHAIN=%s", fake.ran[first].environment, each.want)
			}
		})
	}
}

// releaseLines is every program a release starts, in order.
func releaseLines() []string {
	const flags = "-s -w -X github.com/wahidyankf/rhino/internal/application.Version=v1.2.3 " +
		"-X github.com/wahidyankf/rhino/internal/application.Commit=" + headCommit
	const targets = 4
	lines := make([]string, 0, 6+2*targets)
	lines = append(lines,
		"git rev-parse --show-toplevel",
		"git -C /repo cat-file -e "+headCommit+"^{commit}",
		"git -C /repo rev-parse HEAD",
		"git -C /repo status --porcelain --untracked-files=all",
		"git -C /repo show -s --format=%ct "+headCommit,
		"go build -o "+workPath+"/release-archive ./scripts/release-archive",
	)
	for _, triple := range []string{
		"x86_64-apple-darwin", "aarch64-apple-darwin", "x86_64-unknown-linux-gnu", "aarch64-unknown-linux-gnu",
	} {
		lines = append(lines,
			"go build -p=1 -trimpath -buildvcs=true -ldflags "+flags+" -o "+workPath+"/rhino ./cmd/rhino",
			workPath+"/release-archive -binary "+workPath+"/rhino -mtime 1700000000 -output /caller/dist/rhino-"+
				triple+".tar.gz")
	}
	return lines
}

func TestAReleaseBuildsTheArchiverAndThenEachTargetInOrder(t *testing.T) {
	t.Parallel()

	fake := newMachine()
	code, stdout, stderr := release(fake)
	if code != 0 || stdout != "" || stderr != "" {
		t.Fatalf("status %d, stdout %q, stderr %q; want silence and 0", code, stdout, stderr)
	}
	if want := releaseLines(); !slices.Equal(fake.lines(), want) {
		t.Errorf("ran:\n%s\nwant:\n%s", strings.Join(fake.lines(), "\n"), strings.Join(want, "\n"))
	}
	for _, run := range fake.ran {
		if strings.HasPrefix(run.line, "go ") && run.dir != checkoutRoot {
			t.Errorf("%q ran in %q", run.line, run.dir)
		}
	}
}

func TestAReleaseMakesItsDirectoriesAndHearsSignals(t *testing.T) {
	t.Parallel()

	fake := newMachine()
	if code, _, stderr := release(fake); code != 0 {
		t.Fatalf("status %d, stderr %q", code, stderr)
	}
	if !slices.Equal(fake.made, []string{"dist"}) || !slices.Equal(fake.removed, []string{workPath}) {
		t.Errorf("made %q, removed %q", fake.made, fake.removed)
	}
	if fake.modes["dist"] != 0o777 || fake.modes["/caller/dist/checksums.txt"] != 0o666 {
		t.Errorf("modes %v, want those of mkdir and a redirect", fake.modes)
	}
	if !slices.Equal(fake.watched, []os.Signal{syscall.SIGHUP, syscall.SIGINT, syscall.SIGTERM}) || !fake.stopped {
		t.Errorf("watched %v, stopped %v", fake.watched, fake.stopped)
	}
}

// ambient is an environment that tries to steer the build.
func ambient() []string {
	return []string{
		"HOME=/home/builder", "GIT_DIR=a", "GIT_WORK_TREE=b", "GIT_INDEX_FILE=c", "GIT_OBJECT_DIRECTORY=d",
		"GIT_ALTERNATE_OBJECT_DIRECTORIES=e", "GIT_COMMON_DIR=f", "GIT_NAMESPACE=g", "GIT_PREFIX=h",
		"GOFLAGS=-tags=x", "GOEXPERIMENT=x", "GOAMD64=v3", "GOARM64=v9.0", "GOFIPS140=latest",
		"GOTOOLCHAIN=auto", "GOENV=/elsewhere", "GIT_TERMINAL_PROMPT=0",
	}
}

func TestTheEnvironmentCannotSteerTheBuild(t *testing.T) {
	t.Parallel()

	fake := newMachine()
	fake.environment = ambient()
	if code, _, stderr := release(fake); code != 0 {
		t.Fatalf("status %d, stderr %q", code, stderr)
	}
	kept := []string{"HOME=/home/builder", "GIT_TERMINAL_PROMPT=0"}
	withoutGit := slices.DeleteFunc(ambient(), func(entry string) bool {
		return strings.HasPrefix(entry, "GIT_") && entry != "GIT_TERMINAL_PROMPT=0"
	})
	pinned := append(slices.Clone(kept), "GOTOOLCHAIN=go1.27.5", "GOENV=off")
	targets := [][]string{
		{"GOOS=darwin", "GOARCH=amd64"},
		{"GOOS=darwin", "GOARCH=arm64"},
		{"GOOS=linux", "GOARCH=amd64"},
		{"GOOS=linux", "GOARCH=arm64"},
	}
	built := 0
	for _, run := range fake.ran {
		want := pinned
		switch {
		case strings.HasPrefix(run.line, "git "):
			want = withoutGit
		case strings.HasPrefix(run.line, "go build -p=1"):
			want = append(append(slices.Clone(pinned), "CGO_ENABLED=0"), targets[built]...)
			built++
		}
		if !slices.Equal(run.environment, want) {
			t.Errorf("%q ran with %q, want %q", run.line, run.environment, want)
		}
	}
	if built != len(targets) {
		t.Errorf("built %d targets", built)
	}
}

// Each digest is that of the one-letter content of the fake archive.
func TestTheChecksumsCoverEveryArchiveInTheOutputDirectory(t *testing.T) {
	t.Parallel()

	fake := newMachine()
	if code, _, stderr := release(fake); code != 0 {
		t.Fatalf("status %d, stderr %q", code, stderr)
	}
	const want = "ca978112ca1bbdcafac231b39a23dc4da786eff8147c4e72b9807785afee48bb  rhino-aarch64-apple-darwin.tar.gz\n" +
		"3e23e8160039594a33894f6564e1b1348bbd7a0088d42c4acb73eeaed59c009d  rhino-aarch64-unknown-linux-gnu.tar.gz\n" +
		"2e7d2c03a9507ae265ecf5b5356885a53393a2029d241394997265a1a25aefc6  rhino-x86_64-apple-darwin.tar.gz\n" +
		"18ac3e7343f016890c510e93f935261169d9e3f565436429830faf0934f4f8e4  rhino-x86_64-unknown-linux-gnu.tar.gz\n"
	if got := fake.written["/caller/dist/checksums.txt"]; got != want {
		t.Errorf("checksums:\n%s\nwant:\n%s", got, want)
	}
}

// brokenCase is one step that fails after the checkout was accepted.
type brokenCase struct {
	name    string
	prepare func(*machine)
	code    int
	stderr  string
	removes bool
}

func brokenStepCases() []brokenCase {
	const injected = "build-release: injected failure\n"
	file := func(call string, removes bool) brokenCase {
		return brokenCase{
			name: call, prepare: func(m *machine) { m.broken = call }, code: 1, stderr: injected, removes: removes,
		}
	}
	// A program that started has said why it failed, so the tool adds nothing.
	program := func(name, line string, err error, code int) brokenCase {
		return brokenCase{
			name: name, prepare: func(m *machine) { m.failures[line] = err }, code: code, stderr: "", removes: true,
		}
	}
	unstartable := func(name string, err error, code int) brokenCase {
		return brokenCase{
			name: name, prepare: func(m *machine) { m.unstartable["go "] = err }, code: code,
			stderr: "build-release: go: " + err.Error() + "\n", removes: true,
		}
	}
	return []brokenCase{
		file("mkdir", false), file("absolute", false), file("temporary", false),
		file("read /repo/go.mod", true), file("list", true),
		file("read /caller/dist/rhino-x86_64-apple-darwin.tar.gz", true), file("write", true), file("remove", true),
		program("an unreadable commit time", "git -C /repo show", status(128), 128),
		program("a failed archiver build", "go build -o", status(1), 1),
		program("a failed target build", "go build -p=1", status(2), 2),
		program("a failed archive", workPath+"/release-archive", status(1), 1),
		program("a program a signal ended", "go build -p=1", killed(syscall.WaitStatus(syscall.SIGKILL)), 137),
		program("a program that was never waited for", "go build -p=1", errInjected, 1),
		unstartable("no Go program", fs.ErrNotExist, 127),
		unstartable("a Go program that cannot run", fs.ErrPermission, 126),
	}
}

func TestAFailedStepEndsTheBuildAndRemovesTheWorkDirectory(t *testing.T) {
	t.Parallel()

	for _, each := range brokenStepCases() {
		t.Run(each.name, func(t *testing.T) {
			t.Parallel()

			fake := newMachine()
			each.prepare(fake)
			code, _, stderr := release(fake)
			if code != each.code || stderr != each.stderr {
				t.Errorf("status %d, stderr %q; want %d, %q", code, stderr, each.code, each.stderr)
			}
			if removed := slices.Equal(fake.removed, []string{workPath}); removed != each.removes {
				t.Errorf("removed %q", fake.removed)
			}
		})
	}
}

// A signal ends the build as the shell ends it: silently, with 128 plus its number, and with no work directory left.
func TestASignalStopsTheRunningProgramAndRemovesTheWorkDirectory(t *testing.T) {
	t.Parallel()

	for _, each := range []struct {
		by   syscall.Signal
		code int
		line string
		ends error
	}{
		{syscall.SIGHUP, 129, "go build -o", killed(syscall.WaitStatus(syscall.SIGHUP))},
		{syscall.SIGINT, 130, "go build -p=1", status(1)},
		{syscall.SIGTERM, 143, "go build -p=1", nil},
	} {
		t.Run(each.by.String(), func(t *testing.T) {
			t.Parallel()

			fake := newMachine()
			fake.arriving[each.line] = each.by
			fake.failures[each.line] = each.ends
			code, _, stderr := release(fake)
			if code != each.code || stderr != "" {
				t.Errorf("status %d, stderr %q; want %d and silence", code, stderr, each.code)
			}
			if !slices.Equal(fake.forwarded, []os.Signal{each.by}) || !slices.Equal(fake.removed, []string{workPath}) {
				t.Errorf("forwarded %v, removed %q", fake.forwarded, fake.removed)
			}
			if last := fake.ran[len(fake.ran)-1].line; !strings.HasPrefix(last, each.line) {
				t.Errorf("%q started after the signal", last)
			}
			if _, wrote := fake.written["/caller/dist/checksums.txt"]; wrote {
				t.Error("a stopped build published checksums")
			}
		})
	}
}

func TestASignalBetweenStepsStartsNoFurtherProgram(t *testing.T) {
	t.Parallel()

	for call, last := range map[string]string{"read /repo/go.mod": "git -C /repo status", "list": workPath} {
		t.Run(call, func(t *testing.T) {
			t.Parallel()

			fake := newMachine()
			fake.during[call] = syscall.SIGTERM
			code, _, stderr := release(fake)
			if code != 143 || stderr != "" || len(fake.forwarded) != 0 {
				t.Errorf("status %d, stderr %q, forwarded %v", code, stderr, fake.forwarded)
			}
			if line := fake.ran[len(fake.ran)-1].line; !strings.HasPrefix(line, last) {
				t.Errorf("last ran %q, want %q", line, last)
			}
		})
	}
}

// A signal during the checkout refusals is not reported as a refusal.
func TestASignalDuringACheckoutQuestionIsNotARefusal(t *testing.T) {
	t.Parallel()

	fake := newMachine()
	fake.arriving["git -C /repo status"] = syscall.SIGINT
	fake.failures["git -C /repo status"] = killed(syscall.WaitStatus(syscall.SIGINT))
	if code, _, stderr := release(fake); code != 130 || stderr != "" {
		t.Errorf("status %d, stderr %q", code, stderr)
	}
}

func TestAProgramThatCannotBeSignalledIsNamed(t *testing.T) {
	t.Parallel()

	for _, each := range []struct {
		err    error
		stderr string
	}{
		{errInjected, "build-release: could not signal the running program: injected failure\n"},
		{os.ErrProcessDone, ""},
	} {
		fake := newMachine()
		fake.arriving["go build -o"], fake.deaf = syscall.SIGTERM, each.err
		if code, _, stderr := release(fake); code != 143 || stderr != each.stderr {
			t.Errorf("%v: status %d, stderr %q, want %q", each.err, code, stderr, each.stderr)
		}
	}
}

// refusing is a stream that takes nothing.
type refusing struct{}

func (refusing) Write([]byte) (int, error) { return 0, errInjected }

func TestAStreamThatRefusesTheReasonKeepsTheStatus(t *testing.T) {
	t.Parallel()

	fake := newMachine()
	if code := execute(nil, fake.system(), refusing{}, refusing{}); code != 1 {
		t.Errorf("status %d, want 1", code)
	}
}

func TestTheRealSystemFillsEverySeam(t *testing.T) {
	t.Parallel()

	calls := reflect.ValueOf(realSystem())
	for index := range calls.NumField() {
		if calls.Field(index).IsNil() {
			t.Errorf("the seam %s of the real system is empty", calls.Type().Field(index).Name)
		}
	}
}
