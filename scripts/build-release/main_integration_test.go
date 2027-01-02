// Integration level: this file builds and runs the tool on the real host, so the default build omits it.

//go:build integration

package main

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"
)

// buildTool builds the release tool into a temporary directory and returns its path.
func buildTool(t *testing.T) string {
	t.Helper()
	tool := filepath.Join(t.TempDir(), "build-release")
	if out, err := exec.CommandContext(t.Context(), "go", "build", "-o", tool, ".").CombinedOutput(); err != nil {
		t.Fatalf("build the tool: %v\n%s", err, out)
	}
	return tool
}

// cleanEnvironment is the test's environment with no variable that would point Git at another repository.
func cleanEnvironment(extra ...string) []string {
	return append(without(os.Environ(), gitVariables()), extra...)
}

// git runs one Git command in the fixture and returns its output.
func git(t *testing.T, directory string, arguments ...string) string {
	t.Helper()
	settings := []string{
		"-C", directory, "-c", "user.name=Fixture", "-c", "user.email=fixture@example.test",
		"-c", "commit.gpgsign=false", "-c", "core.hooksPath=/dev/null",
	}
	command := exec.CommandContext(t.Context(), "git", slices.Concat(settings, arguments)...)
	command.Env = cleanEnvironment()
	out, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", arguments, err, out)
	}
	return strings.TrimSpace(string(out))
}

// fixture is a committed checkout that holds what a release build reads: a go.mod naming this repository's Go
// release, a small rhino command that reports its stamp, and this repository's archiver.
func fixture(t *testing.T) (string, string) {
	t.Helper()
	goMod, err := os.ReadFile("../../go.mod")
	if err != nil {
		t.Fatal(err)
	}
	release := regexp.MustCompile(`(?m)^go .+$`).FindString(string(goMod))
	archiver, err := os.ReadFile("../release-archive/main.go")
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	for name, content := range map[string]string{
		"go.mod":                          "module github.com/wahidyankf/rhino\n\n" + release + "\n",
		"internal/application/version.go": "package application\n\nvar Version, Commit string\n",
		"cmd/rhino/main.go": "package main\n\nimport (\n\t\"fmt\"\n\n\t\"github.com/wahidyankf/rhino/internal/application\"\n)" +
			"\n\nfunc main() { fmt.Println(application.Version, application.Commit) }\n",
		"scripts/release-archive/main.go": string(archiver),
	} {
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	git(t, root, "init", "-q")
	git(t, root, "add", "-A")
	git(t, root, "commit", "-q", "-m", "fixture")
	return root, git(t, root, "rev-parse", "HEAD")
}

// run runs the built tool in the checkout and returns its status and both streams.
func run(t *testing.T, tool, root string, environment []string, arguments ...string) (int, string) {
	t.Helper()
	command := exec.CommandContext(t.Context(), tool, arguments...)
	command.Dir = root
	command.Env = environment
	out, err := command.CombinedOutput()
	var exit *exec.ExitError
	if err != nil && !errors.As(err, &exit) {
		t.Fatalf("run the tool: %v", err)
	}
	return command.ProcessState.ExitCode(), string(out)
}

func names(t *testing.T, directory string) []string {
	t.Helper()
	entries, err := os.ReadDir(directory)
	if err != nil {
		t.Fatal(err)
	}
	found := make([]string, 0, len(entries))
	for _, each := range entries {
		found = append(found, each.Name())
	}
	return found
}

// verify holds the inventory to the four archives beside it.
func verify(t *testing.T, directory string) string {
	t.Helper()
	inventory, err := os.ReadFile(filepath.Join(directory, "checksums.txt"))
	if err != nil {
		t.Fatal(err)
	}
	var want strings.Builder
	for _, name := range names(t, directory) {
		if name == "checksums.txt" {
			continue
		}
		content, err := os.ReadFile(filepath.Join(directory, name))
		if err != nil {
			t.Fatal(err)
		}
		fmt.Fprintf(&want, "%x  %s\n", sha256.Sum256(content), name)
	}
	if string(inventory) != want.String() {
		t.Errorf("checksums:\n%s\nwant:\n%s", inventory, want.String())
	}
	return string(inventory)
}

func TestTwoReleaseBuildsOfOneCommitAreTheSameBytes(t *testing.T) {
	t.Parallel()

	tool := buildTool(t)
	root, commit := fixture(t)
	scratch := t.TempDir()
	environment := cleanEnvironment("TMPDIR=" + scratch)
	const builds = 2
	inventories := make([]string, 0, builds)
	for range builds {
		output := filepath.Join(t.TempDir(), "dist")
		if code, out := run(t, tool, root, environment, "v1.2.3", commit, output); code != 0 || out != "" {
			t.Fatalf("status %d, output %q; want silence and 0", code, out)
		}
		want := []string{
			"checksums.txt", "rhino-aarch64-apple-darwin.tar.gz", "rhino-aarch64-unknown-linux-gnu.tar.gz",
			"rhino-x86_64-apple-darwin.tar.gz", "rhino-x86_64-unknown-linux-gnu.tar.gz",
		}
		if got := names(t, output); !slices.Equal(got, want) {
			t.Errorf("output holds %q", got)
		}
		inventories = append(inventories, verify(t, output))
	}
	if inventories[0] != inventories[1] {
		t.Errorf("two builds differ:\n%s\n%s", inventories[0], inventories[1])
	}
	if left := names(t, scratch); len(left) != 0 {
		t.Errorf("left %q in the temporary directory", left)
	}
}

func TestADirtyCheckoutBuildsNothing(t *testing.T) {
	t.Parallel()

	tool := buildTool(t)
	root, commit := fixture(t)
	if err := os.WriteFile(filepath.Join(root, "stray"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	output := filepath.Join(t.TempDir(), "dist")
	code, out := run(t, tool, root, cleanEnvironment(), "v1.2.3", commit, output)
	if code != 1 || out != "release checkout must be clean, including untracked files\n" {
		t.Errorf("status %d, output %q", code, out)
	}
	if _, err := os.Stat(output); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the output directory was made: %v", err)
	}
}

// A stand-in go that never finishes lets a signal arrive during the first build.
func TestASignalEndsTheBuildAndRemovesTheWorkDirectory(t *testing.T) {
	t.Parallel()

	tool := buildTool(t)
	root, commit := fixture(t)
	for _, signal := range []syscall.Signal{syscall.SIGHUP, syscall.SIGINT, syscall.SIGTERM} {
		t.Run(signal.String(), func(t *testing.T) {
			t.Parallel()

			scratch, stand := t.TempDir(), t.TempDir()
			started := filepath.Join(stand, "started")
			script := "#!/bin/sh\n: >'" + started + "'\nexec sleep 60\n"
			if err := os.WriteFile(filepath.Join(stand, "go"), []byte(script), 0o755); err != nil {
				t.Fatal(err)
			}
			command := exec.CommandContext(t.Context(), tool, "v1.2.3", commit, filepath.Join(t.TempDir(), "dist"))
			command.Dir = root
			command.Env = cleanEnvironment("TMPDIR="+scratch, "PATH="+stand+string(os.PathListSeparator)+os.Getenv("PATH"))
			if err := command.Start(); err != nil {
				t.Fatal(err)
			}
			deadline := time.Now().Add(30 * time.Second)
			for _, err := os.Stat(started); err != nil; _, err = os.Stat(started) {
				if time.Now().After(deadline) {
					t.Fatalf("the build never started: %v", err)
				}
				time.Sleep(10 * time.Millisecond)
			}
			if err := command.Process.Signal(signal); err != nil {
				t.Fatal(err)
			}
			if err := command.Wait(); err == nil {
				t.Fatal("a signalled build succeeded")
			}
			if code := command.ProcessState.ExitCode(); code != 128+int(signal) {
				t.Errorf("status %d, want %d", code, 128+int(signal))
			}
			if left := names(t, scratch); len(left) != 0 {
				t.Errorf("left %q in the temporary directory", left)
			}
		})
	}
}
