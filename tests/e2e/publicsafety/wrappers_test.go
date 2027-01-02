package publicsafety_test

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/wahidyankf/rhino/tests/bdd/publicsafety"
)

// wrapper runs one of the shell wrappers from directory, over the process's
// environment without the gate's own variables, plus extra.
func wrapper(t *testing.T, directory, script string, extra []string, arguments ...string) (int, string) {
	t.Helper()
	path, err := filepath.Abs(filepath.Join("..", "..", "..", "scripts", "public-safety", script))
	if err != nil {
		t.Fatal(err)
	}
	command := exec.CommandContext(t.Context(), "bash", append([]string{path}, arguments...)...)
	command.Dir = directory
	for _, entry := range os.Environ() {
		if !strings.HasPrefix(entry, "PUBLIC_SAFETY_") && !strings.HasPrefix(entry, "RHINO_") {
			command.Env = append(command.Env, entry)
		}
	}
	command.Env = append(command.Env, extra...)
	var output bytes.Buffer
	command.Stdout = &output
	command.Stderr = &output
	err = command.Run()
	var exit *exec.ExitError
	if err != nil && !errors.As(err, &exit) {
		t.Fatalf("start %s: %v", script, err)
	}
	return command.ProcessState.ExitCode(), output.String()
}

// The wrappers keep the three exit statuses, and resolve relative paths from
// the caller's working directory.
func TestWrappersKeepStatusAndWorkingDirectory(t *testing.T) {
	t.Parallel()

	driver, err := openBuilt()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if closed := driver.Close(); closed != nil {
			t.Error(closed)
		}
	})
	stub, err := driver.Scanner(publicsafety.ScannerNormal)
	if err != nil {
		t.Fatal(err)
	}
	for name, content := range map[string]string{
		"caller/shapes.txt": "internal-host regex synthetic-host-[0-9]{4}[.]invalid\n",
		"caller/clean.txt":  "nothing to see\n",
		"caller/notes.txt":  "deployed to synthetic-host-4242.invalid\n",
	} {
		if written := driver.Write(name, content); written != nil {
			t.Fatal(written)
		}
	}
	caller := driver.Path("caller")
	scanner := []string{"PUBLIC_SAFETY_SCANNER=" + stub}
	screen := func(file string) []string {
		return []string{"--surface", "release", "--shapes", "shapes.txt", "--file", file}
	}
	cases := []struct {
		script    string
		extra     []string
		arguments []string
		status    int
		says      string
	}{
		{"public-safety.sh", scanner, screen("clean.txt"), 0, "release: clean"},
		{"public-safety.sh", scanner, screen("notes.txt"), 1, "finding internal-host notes.txt:1"},
		{"public-safety.sh", scanner, screen("absent.txt"), 2, "input file is not readable"},
		{"public-safety.sh", nil, []string{"--print-pin"}, 0, "trufflehog 3.97.1"},
		{"public-safety.sh", nil, []string{"--print-platform"}, 0, "_"},
		{"check.sh", nil, nil, 2, "RHINO_GATE_SURFACE is unset"},
		{
			"check-commit-message.sh", append([]string{"RHINO_GATE_MESSAGE=an ordinary message"}, scanner...), nil,
			0, "commit: clean",
		},
	}
	for _, want := range cases {
		status, output := wrapper(t, caller, want.script, want.extra, want.arguments...)
		if status != want.status || !strings.Contains(output, want.says) {
			t.Errorf("%s %v: status %d, want %d saying %q\n%s",
				want.script, want.arguments, status, want.status, want.says, output)
		}
	}
}
