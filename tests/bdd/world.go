package bdd

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"go.yaml.in/yaml/v3"
)

// invocationTimeout bounds one rhino process. A scenario that hangs fails
// here instead of stalling the whole suite.
const invocationTimeout = 2 * time.Minute

// worldKey carries the scenario state through the godog context.
type worldKey struct{}

func withWorld(ctx context.Context, w *world) context.Context {
	return context.WithValue(ctx, worldKey{}, w)
}

func worldFrom(ctx context.Context) (*world, error) {
	w, ok := ctx.Value(worldKey{}).(*world)
	if !ok || w == nil {
		return nil, errors.New("no scenario world in context")
	}
	return w, nil
}

// world is the state of one scenario. Each scenario owns one directory, which
// holds the repository, a sibling outside the repository for escape cases, a
// bin directory placed first on PATH for bare child names, and the logs that
// fake children write. Nothing outlives the scenario.
type world struct {
	dir     string
	repo    string
	outside string
	bin     string
	logs    string
	binary  string
	fakeBW  string

	config string
	stdin  *string
	// stdoutClosed, when set, makes the next run start with its standard output
	// pipe already closed, so the CLI meets a closed reader on its first write.
	stdoutClosed bool
	runs         []invocation
	git          gitState
	// identities holds the files a step noted, so a later step can tell whether a run replaced them.
	identities map[string]os.FileInfo
	snapshotOn bool
	// pathOnly, when set, replaces PATH for the next rhino process. A traced
	// validation run sets it to a directory holding only the git shim.
	pathOnly string
	// extraEnv adds variables to every rhino process of the scenario. An empty
	// value leaves the variable unset, so a scenario can remove one it set.
	extraEnv map[string]string
}

// invocation records one rhino process and the repository state either side.
type invocation struct {
	args     []string
	stdout   string
	stderr   string
	exitCode int
	before   snapshot
	after    snapshot
}

// newWorld creates an empty scenario directory under parent. binary is the
// rhino executable a run starts, and fakeBW the fake bw a vault scenario
// installs as its only vault command.
func newWorld(parent, binary, fakeBW string) (*world, error) {
	dir, err := os.MkdirTemp(parent, "scenario-")
	if err != nil {
		return nil, fmt.Errorf("create scenario directory: %w", err)
	}
	writer := &world{
		dir:     dir,
		repo:    filepath.Join(dir, "repo"),
		outside: filepath.Join(dir, "outside"),
		bin:     filepath.Join(dir, "bin"),
		logs:    filepath.Join(dir, "logs"),
		binary:  binary,
		fakeBW:  fakeBW,
	}
	for _, path := range []string{writer.repo, writer.outside, writer.bin, writer.logs} {
		if err := os.MkdirAll(path, 0o755); err != nil {
			return nil, errors.Join(fmt.Errorf("create %s: %w", path, err), os.RemoveAll(dir))
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "gitconfig"), nil, 0o644); err != nil {
		return nil, errors.Join(fmt.Errorf("write git configuration: %w", err), os.RemoveAll(dir))
	}
	return writer, nil
}

// close removes the scenario directory. Permissions a scenario removed from a
// file do not block removal, because deleting needs only the directory.
func (w *world) close() error {
	return os.RemoveAll(w.dir)
}

// repoPath resolves a repository-relative path and refuses one that leaves the
// repository, so a scenario cannot write outside its own directory.
func (w *world) repoPath(rel string) (string, error) {
	clean := filepath.Clean(filepath.FromSlash(rel))
	if filepath.IsAbs(clean) || clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("scenario path %q leaves the repository", rel)
	}
	return filepath.Join(w.repo, clean), nil
}

// writeRepoFile writes content at a repository-relative path, creating parent
// directories. A file whose content starts with a shebang is made executable,
// because the scenarios use such files as gate children.
func (w *world) writeRepoFile(rel, content string) error {
	path, err := w.repoPath(rel)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("create directory for %s: %w", rel, err)
	}
	mode := os.FileMode(0o644)
	if strings.HasPrefix(content, "#!") {
		mode = 0o755
	}
	if err := os.WriteFile(path, []byte(content), mode); err != nil {
		return fmt.Errorf("write %s: %w", rel, err)
	}
	return os.Chmod(path, mode)
}

// writeScript writes an executable fixture at an absolute path.
func writeScript(path, body string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("create directory for %s: %w", path, err)
	}
	if err := os.WriteFile(path, []byte(body), 0o755); err != nil {
		return fmt.Errorf("write script %s: %w", path, err)
	}
	return os.Chmod(path, 0o755)
}

// shellQuote quotes one word for a POSIX shell fixture. The fixtures are
// written as files and run with argv, so this quoting only has to be right for
// the paths and values the scenarios name.
func shellQuote(value string) string {
	return "'" + strings.ReplaceAll(value, "'", `'\''`) + "'"
}

// environment returns the variables every rhino process and fixture child sees.
// Inherited RHINO_, GIT_, and BW_ variables are dropped, so a developer's shell
// cannot change a scenario or reach its vault session. PATH gains the scenario
// bin directory first, and Git reads only the scenario's empty configuration.
func (w *world) environment() []string {
	var env []string
	for _, entry := range os.Environ() {
		name, _, _ := strings.Cut(entry, "=")
		if name == "PATH" || strings.HasPrefix(name, "RHINO_") || strings.HasPrefix(name, "GIT_") ||
			strings.HasPrefix(name, "BW_") {
			continue
		}
		env = append(env, entry)
	}
	if w.pathOnly != "" {
		env = append(env, "PATH="+w.pathOnly)
	} else {
		env = append(env, "PATH="+w.bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	}
	for name, value := range w.extraEnv {
		if value != "" {
			env = append(env, name+"="+value)
		}
	}
	return append(env, w.gitEnvironment()...)
}

// gitEnvironment isolates Git from the developer's global and system
// configuration and fixes the identity used for commits the suite creates.
func (w *world) gitEnvironment() []string {
	return []string{
		"GIT_CONFIG_GLOBAL=" + filepath.Join(w.dir, "gitconfig"),
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_AUTHOR_NAME=rhino-bdd",
		"GIT_AUTHOR_EMAIL=rhino-bdd@example.invalid",
		"GIT_COMMITTER_NAME=rhino-bdd",
		"GIT_COMMITTER_EMAIL=rhino-bdd@example.invalid",
	}
}

// invoke runs the rhino binary with the given pipe-separated arguments in the
// repository. Every invocation records stdout, stderr, the exit code, and the
// repository snapshot before and after, which the state assertions read.
// Placeholders {base} and {head} resolve to the scenario's Git range.
func (w *world) invoke(ctx context.Context, joined string) error {
	args, err := w.resolveArgs(ctx, joined)
	if err != nil {
		return err
	}
	before, err := takeSnapshot(w.repo)
	if err != nil {
		return fmt.Errorf("snapshot repository before run: %w", err)
	}

	runCtx, cancel := context.WithTimeout(ctx, invocationTimeout)
	defer cancel()
	stdout, stderr, runErr, err := w.run(runCtx, args)
	if err != nil {
		return err
	}
	exitCode, err := invocationExit(runErr, joined)
	if err != nil {
		return err
	}
	if runCtx.Err() != nil {
		return fmt.Errorf("rhino %q exceeded %s", joined, invocationTimeout)
	}

	after, err := takeSnapshot(w.repo)
	if err != nil {
		return fmt.Errorf("snapshot repository after run: %w", err)
	}
	w.runs = append(w.runs, invocation{
		args:     args,
		stdout:   stdout,
		stderr:   stderr,
		exitCode: exitCode,
		before:   before,
		after:    after,
	})
	return nil
}

// resolveArgs splits the joined arguments and resolves each named range.
func (w *world) resolveArgs(ctx context.Context, joined string) ([]string, error) {
	var args []string
	if joined != "" {
		args = strings.Split(joined, "|")
	}
	for i, arg := range args {
		resolved, err := w.resolveRange(ctx, arg)
		if err != nil {
			return nil, err
		}
		args[i] = resolved
	}
	return args, nil
}

// run runs the binary once with the scenario's standard input and output,
// then clears both for the next run. The last error is a failure to set up
// or tear down closed standard output; the third is the run's own result.
func (w *world) run(runCtx context.Context, args []string) (string, string, error, error) {
	command := exec.CommandContext(runCtx, w.binary, args...)
	command.Dir = w.repo
	command.Env = w.environment()
	if w.stdin != nil {
		command.Stdin = strings.NewReader(*w.stdin)
	}
	var stdout, stderr bytes.Buffer
	command.Stdout = &stdout
	command.Stderr = &stderr
	var closedWriter *os.File
	if w.stdoutClosed {
		writer, err := closedStdout()
		if err != nil {
			return "", "", nil, err
		}
		command.Stdout = writer
		closedWriter = writer
	}
	runErr := command.Run()
	if closedWriter != nil {
		if closeErr := closedWriter.Close(); closeErr != nil {
			return "", "", nil, fmt.Errorf("close the writer of closed standard output: %w", closeErr)
		}
	}
	w.stdin = nil
	w.stdoutClosed = false
	return stdout.String(), stderr.String(), runErr, nil
}

// closedStdout opens a pipe whose reader is already closed, so a write to
// its writer meets a closed standard output.
func closedStdout() (*os.File, error) {
	reader, writer, pipeErr := os.Pipe()
	if pipeErr != nil {
		return nil, fmt.Errorf("open the pipe for closed standard output: %w", pipeErr)
	}
	if closeErr := reader.Close(); closeErr != nil {
		return nil, fmt.Errorf("close the reader of closed standard output: %w", closeErr)
	}
	return writer, nil
}

// invocationExit reads the exit status a run ended with; a run that did not
// start fails the step.
func invocationExit(runErr error, joined string) (int, error) {
	var exit *exec.ExitError
	switch {
	case runErr == nil:
		return 0, nil
	case errors.As(runErr, &exit):
		return exitStatus(exit), nil
	}
	return 0, fmt.Errorf("start rhino %q: %w", joined, runErr)
}

// exitStatus reads a child's status as a shell does. A child that a signal ended
// reads as 128 plus the signal number, the form exit-codes.md gives for a
// signal end; a child that exited on its own reads as its exit code.
func exitStatus(exit *exec.ExitError) int {
	if status, ok := exit.Sys().(syscall.WaitStatus); ok && status.Signaled() {
		return 128 + int(status.Signal())
	}
	return exit.ExitCode()
}

// lastRun returns the most recent invocation, or an error when none ran.
func (w *world) lastRun() (invocation, error) {
	if len(w.runs) == 0 {
		return invocation{}, errors.New("no CLI invocation has run in this scenario")
	}
	return w.runs[len(w.runs)-1], nil
}

// snapshot maps every repository path to a description of its kind, mode,
// content digest, or link target. Two equal snapshots mean no byte changed.
type snapshot map[string]string

// takeSnapshot walks the tree without following links. A file the scenario made
// unreadable is recorded as unreadable, which is still a stable description.
func takeSnapshot(root string) (snapshot, error) {
	result := snapshot{}
	err := filepath.WalkDir(root, func(path string, _ fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		if rel == "." {
			return nil
		}
		info, err := os.Lstat(path)
		if err != nil {
			return err
		}
		described, err := describeEntry(path, info.Mode())
		if err != nil {
			return err
		}
		result[rel] = described
		return nil
	})
	return result, err
}

// describeEntry records what one entry is: a link's target, a directory's
// mode, a file's mode and digest. The snapshot records an unreadable file
// rather than failing.
func describeEntry(path string, mode fs.FileMode) (string, error) {
	switch {
	case mode&fs.ModeSymlink != 0:
		target, err := os.Readlink(path)
		if err != nil {
			return "", err
		}
		return "link " + target, nil
	case mode.IsDir():
		return "dir " + mode.Perm().String(), nil
	case mode.IsRegular():
		data, err := os.ReadFile(path)
		if err != nil {
			return "unreadable " + mode.Perm().String(), nil //nolint:nilerr // The snapshot records an unreadable file rather than failing.
		}
		return fmt.Sprintf("file %s %x", mode.Perm(), sha256.Sum256(data)), nil
	}
	return "other " + mode.String(), nil
}

// sameSnapshot reports whether two snapshots describe identical trees.
func sameSnapshot(before, after snapshot) bool {
	return maps.Equal(before, after)
}

// declaredGate is the subset of a gate entry the fixtures need.
type declaredGate struct {
	ID      string `yaml:"id"`
	Type    string `yaml:"type"`
	Command struct {
		Executable string `yaml:"executable"`
	} `yaml:"command"`
}

// declaredGates reads gates.entries from the scenario configuration.
func (w *world) declaredGates() ([]declaredGate, error) {
	var document struct {
		Gates struct {
			Entries []declaredGate `yaml:"entries"`
		} `yaml:"gates"`
	}
	if err := yaml.Unmarshal([]byte(w.config), &document); err != nil {
		return nil, fmt.Errorf("read scenario configuration: %w", err)
	}
	return document.Gates.Entries, nil
}

// gateByID returns the declared gate with the given identifier.
func (w *world) gateByID(ident string) (declaredGate, error) {
	gates, err := w.declaredGates()
	if err != nil {
		return declaredGate{}, err
	}
	for _, gate := range gates {
		if gate.ID == ident {
			return gate, nil
		}
	}
	return declaredGate{}, fmt.Errorf("the configuration declares no gate %q", ident)
}

// mutationGate returns the first declared mutation gate.
func (w *world) mutationGate() (declaredGate, error) {
	gates, err := w.declaredGates()
	if err != nil {
		return declaredGate{}, err
	}
	for _, gate := range gates {
		if gate.Type == "mutation" {
			return gate, nil
		}
	}
	return declaredGate{}, errors.New("the configuration declares no mutation gate")
}

// placeExecutable puts a fixture where the configured command finds it. A
// command with a slash is a repository-relative path. A bare name is found on
// PATH, so the fixture goes into the scenario bin directory.
func (w *world) placeExecutable(command, body string) error {
	if strings.Contains(command, "/") {
		path, err := w.repoPath(command)
		if err != nil {
			return err
		}
		return writeScript(path, body)
	}
	return writeScript(filepath.Join(w.bin, command), body)
}

// childLog returns the prefix of the files a fixture child writes for a gate.
func (w *world) childLog(id string) string {
	return filepath.Join(w.logs, "child-"+id)
}

// readChildLog reads one of the files a fixture child wrote.
func (w *world) readChildLog(id, suffix string) (string, error) {
	data, err := os.ReadFile(w.childLog(id) + suffix)
	if err != nil {
		return "", fmt.Errorf("gate %q wrote no %s record; it did not run: %w", id, suffix, err)
	}
	return string(data), nil
}

// readRepoFile reads a repository-relative file for an assertion.
func (w *world) readRepoFile(rel string) (string, error) {
	path, err := w.repoPath(rel)
	if err != nil {
		return "", err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("read %s: %w", rel, err)
	}
	return string(data), nil
}
