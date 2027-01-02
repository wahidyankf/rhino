package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"syscall"
)

// linkerFlags is the -ldflags value of a release build, for its version and then its commit. The version-stamp test in
// cmd/rhino reads this constant and builds with it, because the linker ignores a -X symbol that does not exist.
const linkerFlags = "-s -w -X github.com/wahidyankf/rhino/internal/application.Version=%s -X github.com/wahidyankf/rhino/internal/application.Commit=%s"

// refusalError is why no release is built, in the words the tool reports.
type refusalError string

// Error returns the refusal.
func (r refusalError) Error() string { return string(r) }

const (
	errUsage      refusalError = "usage: build-release <version> <commit> <output-dir>"
	errVersion    refusalError = "version must be a v-prefixed semantic version"
	errCommit     refusalError = "commit must be a 40-character lowercase Git object ID"
	errUnreal     refusalError = "commit must identify a real Git commit"
	errNotHead    refusalError = "commit must equal checkout HEAD"
	errUnverified refusalError = "release checkout cleanliness could not be verified"
	errDirty      refusalError = "release checkout must be clean, including untracked files"
	errToolchain  refusalError = "go.mod must name an exact Go release to build with"
)

var (
	errInterrupted = errors.New("interrupted by a signal")

	semanticVersion    = regexp.MustCompile(`^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$`)
	objectID           = regexp.MustCompile(`^[0-9a-f]{40}$`)
	toolchainDirective = regexp.MustCompile(`^toolchain[[:space:]]+(go[^[:space:]]*)[[:space:]]*$`)
	goDirective        = regexp.MustCompile(`^go[[:space:]]+([^[:space:]]*)[[:space:]]*$`)
	exactRelease       = regexp.MustCompile(`^go[0-9]+\.[0-9]+\.[0-9]+$`)
)

// The modes that mkdir and a shell redirect give, before the umask.
const (
	directoryMode = 0o777
	fileMode      = 0o666
)

// target is one platform of the release, named by the Rust triple that consumers pin.
type target struct{ goos, goarch, triple string }

// matrix is every supported platform, in the order they are built.
func matrix() []target {
	return []target{
		{goos: "darwin", goarch: "amd64", triple: "x86_64-apple-darwin"},
		{goos: "darwin", goarch: "arm64", triple: "aarch64-apple-darwin"},
		{goos: "linux", goarch: "amd64", triple: "x86_64-unknown-linux-gnu"},
		{goos: "linux", goarch: "arm64", triple: "aarch64-unknown-linux-gnu"},
	}
}

// gitVariables would point Git at another repository than the checkout the tool runs in.
func gitVariables() []string {
	return []string{
		"GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE", "GIT_OBJECT_DIRECTORY", "GIT_ALTERNATE_OBJECT_DIRECTORIES",
		"GIT_COMMON_DIR", "GIT_NAMESPACE", "GIT_PREFIX",
	}
}

// goVariables would change the bytes the Go command builds, or which Go command builds them.
func goVariables() []string {
	return []string{"GOFLAGS", "GOEXPERIMENT", "GOAMD64", "GOARM64", "GOFIPS140", "GOTOOLCHAIN", "GOENV"}
}

// builder runs one release build.
type builder struct {
	host     system
	signals  <-chan os.Signal
	received syscall.Signal
	stdout   io.Writer
	stderr   io.Writer
}

// invocation is one run of a program. A nil stream is discarded.
type invocation struct {
	directory   string
	environment []string
	output      io.Writer
	errors      io.Writer
	program     string
	arguments   []string
}

// release refuses, or builds every archive of one commit and their checksums into the output directory.
func (b *builder) release(arguments []string) error {
	const wanted = 3
	if len(arguments) != wanted {
		return errUsage
	}
	version, commit, output := arguments[0], arguments[1], arguments[2]
	if !semanticVersion.MatchString(version) {
		return errVersion
	}
	if !objectID.MatchString(commit) {
		return errCommit
	}
	environment := without(b.host.environ(), gitVariables())
	root, err := b.checkout(environment, commit)
	if err != nil {
		return err
	}
	if err = b.host.mkdirAll(output, directoryMode); err != nil {
		return fmt.Errorf("%w", err)
	}
	if output, err = b.host.abs(output); err != nil {
		return fmt.Errorf("%w", err)
	}
	work, err := b.host.mkdirTemp("", "rhino-release.")
	if err != nil {
		return fmt.Errorf("%w", err)
	}
	flags := fmt.Sprintf(linkerFlags, version, commit)
	built := b.assemble(root, work, output, commit, flags, environment)
	return errors.Join(built, b.host.removeAll(work))
}

// checkout returns the root of the checkout, when it is clean and its HEAD is the commit.
func (b *builder) checkout(environment []string, commit string) (string, error) {
	quiet := invocation{
		directory: "", environment: environment, output: nil, errors: nil, program: "git", arguments: nil,
	}
	root, err := b.answer(quiet, "rev-parse", "--show-toplevel")
	if err != nil {
		return "", errUnreal
	}
	if _, err = b.answer(quiet, "-C", root, "cat-file", "-e", commit+"^{commit}"); err != nil {
		return "", errUnreal
	}
	git := quiet
	git.errors = b.stderr
	head, err := b.answer(git, "-C", root, "rev-parse", "HEAD")
	if err != nil {
		return "", err
	}
	if head != commit {
		return "", errNotHead
	}
	changes, err := b.answer(git, "-C", root, "status", "--porcelain", "--untracked-files=all")
	if err != nil {
		return "", errUnverified
	}
	if changes != "" {
		return "", errDirty
	}
	return root, nil
}

// assemble builds the archiver and then each target into work, archives each into output, and writes the checksums.
func (b *builder) assemble(root, work, output, commit, flags string, environment []string) error {
	goMod, err := b.host.readFile(filepath.Join(root, "go.mod"))
	if err != nil {
		return fmt.Errorf("%w", err)
	}
	release, err := goRelease(string(goMod))
	if err != nil {
		return err
	}
	pinned := append(without(environment, goVariables()), "GOTOOLCHAIN="+release, "GOENV=off")
	// Every member carries the release commit's time rather than the build's.
	git := invocation{
		directory: "", environment: environment, output: nil, errors: b.stderr, program: "git", arguments: nil,
	}
	modified, err := b.answer(git, "-C", root, "show", "-s", "--format=%ct", commit)
	if err != nil {
		return err
	}
	goBuild := invocation{
		directory: root, environment: pinned, output: b.stdout, errors: b.stderr, program: "go", arguments: nil,
	}
	archiver := filepath.Join(work, "release-archive")
	if err = b.run(goBuild, "build", "-o", archiver, "./scripts/release-archive"); err != nil {
		return err
	}
	// CGO disabled keeps the archives independent of the runner's system libraries.
	binary := filepath.Join(work, "rhino")
	archive := goBuild
	archive.program = archiver
	for _, each := range matrix() {
		cross := goBuild
		cross.environment = append(slices.Clone(pinned), "CGO_ENABLED=0", "GOOS="+each.goos, "GOARCH="+each.goarch)
		err = b.run(cross, "build", "-p=1", "-trimpath", "-buildvcs=true", "-ldflags", flags, "-o", binary, "./cmd/rhino")
		if err != nil {
			return err
		}
		destination := filepath.Join(output, "rhino-"+each.triple+".tar.gz")
		if err = b.run(archive, "-binary", binary, "-mtime", modified, "-output", destination); err != nil {
			return err
		}
	}
	return b.checksums(output)
}

// goRelease is the exact Go release that go.mod names: its toolchain line, or else its go line.
func goRelease(goMod string) (string, error) {
	lines := strings.Split(goMod, "\n")
	release := captured(lines, toolchainDirective)
	if release == "" {
		release = "go" + captured(lines, goDirective)
	}
	if !exactRelease.MatchString(release) {
		return "", errToolchain
	}
	return release, nil
}

// captured joins what the directive captures of every line it matches.
func captured(lines []string, directive *regexp.Regexp) string {
	var found []string
	for _, line := range lines {
		if match := directive.FindStringSubmatch(line); match != nil {
			found = append(found, match[1])
		}
	}
	return strings.Join(found, "\n")
}

// checksums writes one inventory of exactly the archives in the directory, as sha256sum writes it. The names come
// sorted, and the release workflow verifies both the names and the digests before it publishes.
func (b *builder) checksums(directory string) error {
	entries, err := b.host.readDir(directory)
	if err != nil {
		return fmt.Errorf("%w", err)
	}
	var inventory strings.Builder
	for _, entry := range entries {
		name := entry.Name()
		if !strings.HasPrefix(name, "rhino-") || !strings.HasSuffix(name, ".tar.gz") {
			continue
		}
		content, readErr := b.host.readFile(filepath.Join(directory, name))
		if readErr != nil {
			return fmt.Errorf("%w", readErr)
		}
		fmt.Fprintf(&inventory, "%x  %s\n", sha256.Sum256(content), name)
	}
	if b.interrupted() {
		return errInterrupted
	}
	if err = b.host.writeFile(filepath.Join(directory, "checksums.txt"), []byte(inventory.String()), fileMode); err != nil {
		return fmt.Errorf("%w", err)
	}
	return nil
}

// without returns the environment with no entry for any of the names.
func without(environment, names []string) []string {
	return slices.DeleteFunc(slices.Clone(environment), func(entry string) bool {
		name, _, _ := strings.Cut(entry, "=")
		return slices.Contains(names, name)
	})
}

// answer runs a program and returns what it printed, without its last line breaks.
func (b *builder) answer(asked invocation, arguments ...string) (string, error) {
	var output bytes.Buffer
	asked.output = &output
	if err := b.run(asked, arguments...); err != nil {
		return "", err
	}
	return strings.TrimRight(output.String(), "\n"), nil
}

// interrupted reports whether a signal has arrived.
func (b *builder) interrupted() bool {
	select {
	case received := <-b.signals:
		b.keep(received)
	default:
	}
	return b.received != 0
}

// keep remembers the first signal.
func (b *builder) keep(received os.Signal) {
	if number, ok := received.(syscall.Signal); ok && b.received == 0 {
		b.received = number
	}
}

// run runs one program to its end. A signal that arrives meanwhile is passed to it, and no program starts after one.
func (b *builder) run(asked invocation, arguments ...string) error {
	if b.interrupted() {
		return errInterrupted
	}
	child := b.host.newCommand(context.Background(), asked.program, arguments...)
	child.Dir = asked.directory
	child.Env = asked.environment
	child.Stdout = asked.output
	child.Stderr = asked.errors
	if err := b.host.start(child); err != nil {
		return childError{status: startStatus(err), unstarted: fmt.Errorf("%s: %w", asked.program, err)}
	}
	ended := make(chan error, 1)
	go func() { ended <- b.host.wait(child) }()
	for {
		select {
		case received := <-b.signals:
			b.keep(received)
			b.forward(child, received)
		case err := <-ended:
			if err == nil {
				return nil
			}
			return childError{status: endStatus(err), unstarted: nil}
		}
	}
}

// forward passes a signal to a running program. One that has already ended needs none.
func (b *builder) forward(child *command, received os.Signal) {
	err := b.host.signal(child.Process, received)
	if err == nil || errors.Is(err, os.ErrProcessDone) {
		return
	}
	say(b.stderr, "build-release: could not signal the running program: "+err.Error())
}
