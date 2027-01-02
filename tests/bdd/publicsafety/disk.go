package publicsafety

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Disk is a scenario's world in a temporary directory: its files, its Git
// repositories, and its stub scanners. The integration and end-to-end levels
// add how the program runs.
type Disk struct {
	root     string
	stubs    int
	branches int
}

// NewDisk creates the temporary directory of one scenario.
func NewDisk() (*Disk, error) {
	root, err := os.MkdirTemp("", "public-safety-scenario-")
	if err != nil {
		return nil, fmt.Errorf("create the scenario directory: %w", err)
	}
	disk := &Disk{root: root, stubs: 0, branches: 0}
	for _, name := range []string{TemporaryDirectory, HomeDirectory} {
		if err := os.Mkdir(disk.Path(name), 0o700); err != nil {
			return nil, fmt.Errorf("create %s: %w", name, err)
		}
	}
	return disk, nil
}

// Root is the scenario's directory.
func (d *Disk) Root() string { return d.root }

// Path places name in the scenario's directory.
func (d *Disk) Path(name string) string { return filepath.Join(d.root, filepath.FromSlash(name)) }

// Arguments returns the program's arguments for a call.
func (d *Disk) Arguments(call Call) []string {
	if call.Gate {
		return []string{"gate", d.Path(call.Directory + "/scripts/public-safety")}
	}
	return append([]string{"leaf", d.Path(HomeDirectory)}, call.Arguments...)
}

// Environment returns the variables of a call over the process's own, without
// any that would point Git or the gate somewhere else.
func (d *Disk) Environment(call Call) map[string]string {
	values := map[string]string{}
	for _, entry := range os.Environ() {
		name, value, _ := strings.Cut(entry, "=")
		if !strings.HasPrefix(name, "GIT_") && !strings.HasPrefix(name, "PUBLIC_SAFETY_") &&
			!strings.HasPrefix(name, "RHINO_") {
			values[name] = value
		}
	}
	values["TMPDIR"] = d.Path(TemporaryDirectory)
	values["PUBLIC_SAFETY_CACHE"] = d.Path(CacheDirectory)
	for name, value := range call.Environment {
		if value == "" {
			delete(values, name)
			continue
		}
		values[name] = value
	}
	return values
}

// Write creates a file and its parents. It replaces a symbolic link rather than
// writing through it.
func (d *Disk) Write(name, content string) error {
	path := d.Path(name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("create the parent of %s: %w", name, err)
	}
	if info, err := os.Lstat(path); err == nil && info.Mode()&fs.ModeSymlink != 0 {
		if err := os.Remove(path); err != nil {
			return fmt.Errorf("replace the link %s: %w", name, err)
		}
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		return fmt.Errorf("write %s: %w", name, err)
	}
	return nil
}

// Delete removes a file.
func (d *Disk) Delete(name string) error {
	if err := os.Remove(d.Path(name)); err != nil {
		return fmt.Errorf("delete %s: %w", name, err)
	}
	return nil
}

// Lock takes every permission away, and reports false when this user reads the
// file anyway.
func (d *Disk) Lock(name string) (bool, error) {
	if err := os.Chmod(d.Path(name), 0); err != nil {
		return false, fmt.Errorf("lock %s: %w", name, err)
	}
	file, err := os.Open(d.Path(name))
	if errors.Is(err, fs.ErrPermission) {
		return true, nil
	}
	if err != nil {
		return false, fmt.Errorf("probe %s: %w", name, err)
	}
	return false, errors.Join(file.Close(), d.Unlock(name))
}

// Unlock gives the permissions back.
func (d *Disk) Unlock(name string) error {
	if err := os.Chmod(d.Path(name), 0o644); err != nil {
		return fmt.Errorf("unlock %s: %w", name, err)
	}
	return nil
}

// Tree returns every file below name with its content. A name that is a file is
// returned as ".", and a missing one as nothing.
func (d *Disk) Tree(name string) (map[string]string, error) {
	files := map[string]string{}
	root := d.Path(name)
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || !entry.Type().IsRegular() {
			return ignoreMissing(err)
		}
		content, err := os.ReadFile(path)
		if err != nil {
			return ignoreMissing(err)
		}
		relative, err := filepath.Rel(root, path)
		files[filepath.ToSlash(relative)] = string(content)
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("read the tree %s: %w", name, err)
	}
	return files, nil
}

// ignoreMissing drops the error of a file that vanished or cannot be opened
// while it was read.
func ignoreMissing(err error) error {
	if errors.Is(err, fs.ErrNotExist) || errors.Is(err, fs.ErrPermission) {
		return nil
	}
	return err
}

// Entries returns the names directly in the directory name, sorted.
func (d *Disk) Entries(name string) ([]string, error) {
	entries, err := os.ReadDir(d.Path(name))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("list %s: %w", name, err)
	}
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	slices.Sort(names)
	return names, nil
}

// git runs one fixture command in repository, free of this machine's Git
// configuration.
func (d *Disk) git(repository, verb string, arguments ...string) (string, error) {
	full := append([]string{
		"-C", d.Path(repository),
		"-c", "user.name=fixture", "-c", "user.email=fixture@example.invalid",
		"-c", "commit.gpgsign=false", "-c", "core.hooksPath=/dev/null", verb,
	}, arguments...)
	command := exec.CommandContext(context.Background(), "git", full...)
	command.Env = List(d.Environment(Call{Gate: false, Directory: "", Arguments: nil, Environment: map[string]string{
		"GIT_CONFIG_GLOBAL": os.DevNull, "GIT_CONFIG_NOSYSTEM": "1",
	}}))
	output, err := command.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("git %s: %w\n%s", verb, err, output)
	}
	return strings.TrimSpace(string(output)), nil
}

// List renders variables as a process environment.
func List(values map[string]string) []string {
	entries := make([]string, 0, len(values))
	for name, value := range values {
		entries = append(entries, name+"="+value)
	}
	slices.Sort(entries)
	return entries
}

// Init creates a repository that quotes unusual names, and that shows the paths
// of a diff from the current directory.
func (d *Disk) Init(repository string) error {
	if err := os.MkdirAll(d.Path(repository), 0o755); err != nil {
		return fmt.Errorf("create %s: %w", repository, err)
	}
	if _, err := d.git(repository, "init", "--quiet"); err != nil {
		return err
	}
	if _, err := d.git(repository, "config", "core.quotePath", "true"); err != nil {
		return err
	}
	_, err := d.git(repository, "config", "diff.relative", "true")
	return err
}

// Stage writes files and adds them.
func (d *Disk) Stage(repository string, files map[string]string) error {
	for name, content := range files {
		if err := d.Write(repository+"/"+name, content); err != nil {
			return err
		}
	}
	_, err := d.git(repository, "add", "--all")
	return err
}

// Link puts a symbolic link at name and adds it.
func (d *Disk) Link(repository, name, target string) error {
	if err := os.Symlink(target, d.Path(repository+"/"+name)); err != nil {
		return fmt.Errorf("link %s: %w", name, err)
	}
	_, err := d.git(repository, "add", "--all")
	return err
}

// Commit writes files, adds everything, and commits with message.
func (d *Disk) Commit(repository, message string, files map[string]string) (string, error) {
	if err := d.Stage(repository, files); err != nil {
		return "", err
	}
	if _, err := d.git(repository, "commit", "--quiet", "--message", message); err != nil {
		return "", err
	}
	return d.git(repository, "rev-parse", "HEAD")
}

// Merge commits files on a branch from the commit from, and merges it back. The
// merge commit holds resolution beyond the automatic merge.
func (d *Disk) Merge(repository, from string, files, resolution map[string]string) (string, error) {
	d.branches++
	branch := "side-" + strconv.Itoa(d.branches)
	if _, err := d.git(repository, "checkout", "--quiet", "-b", branch, from); err != nil {
		return "", err
	}
	if _, err := d.Commit(repository, branch, files); err != nil {
		return "", err
	}
	if _, err := d.git(repository, "checkout", "--quiet", "-"); err != nil {
		return "", err
	}
	// A conflicting merge stops; the resolution finishes it.
	_, mergeErr := d.git(repository, "merge", "--quiet", "--no-ff", "--no-commit", branch)
	if mergeErr != nil && resolution == nil {
		return "", mergeErr
	}
	return d.Commit(repository, "merge "+branch, resolution)
}

// Forget removes the object that holds the staged content of name.
func (d *Disk) Forget(repository, name string) error {
	id, err := d.git(repository, "rev-parse", ":0:"+name)
	if err != nil {
		return err
	}
	if err := os.Remove(d.Path(repository + "/.git/objects/" + id[:2] + "/" + id[2:])); err != nil {
		return fmt.Errorf("forget %s: %w", name, err)
	}
	return nil
}

// BreakListing makes Git unable to list the repository.
func (d *Disk) BreakListing(repository string) error {
	return d.Write(repository+"/.git/index", "not a Git index\n")
}

// stubBody is the part of the scanner's contract the program depends on:
// newline-delimited JSON records, 183 for findings, and 0 for none.
const stubBody = `
dir=""
for arg in "$@"; do
	[[ -d $arg ]] && dir=$arg
done
finding='ghp_[A-Za-z0-9_]{36,255}'
found=""
records=""
while IFS= read -r file; do
	line=$(grep -anE -- "$finding" "$file" | head -1 | cut -d: -f1)
	[[ -z $line ]] && continue
	value=$(grep -aoE -- "$finding" "$file" | head -1)
	found=yes
	records+=$(printf '{"DetectorName":"%s","Raw":"%s","RawV2":"REDACTED-BY-NOBODY","SourceMetadata":{"Data":{"Filesystem":{"file":"%s","line":%s}}}}' \
		"$(name "$value")" "$value" "$(where "$value" "$file")" "$line")$'\n'
done < <(find "$dir" -type f | sort)
printf '%s\n' "${found:-no}" >>"$log"
printf '%s' "$records"
[[ -n $found ]] && exit 183
exit 0
`

// stubFault is how each faulty behaviour answers instead of scanning.
func stubFault(mode string) string {
	faults := map[string]string{
		ScannerError:       "echo 'stub: the scan did not complete' >&2; exit 7",
		ScannerGarbage:     "printf '{\"Unexpected\":\"shape\"}\\n'; exit 183",
		ScannerSilent:      "exit 0",
		ScannerEmptyReport: "exit 183",
		ScannerMalformed:   "printf '{broken\\n'; exit 183",
		ScannerWait:        "printf '%s\\n' \"$$\" >\"$log.wait\"; exec sleep 30",
	}
	fault, ok := faults[mode]
	if !ok {
		return ""
	}
	return "printf 'no\\n' >>\"$log\"; " + fault + "\n"
}

// stubFields are the detector and file a record names, by behaviour.
func stubFields(mode string) string {
	name, where := "printf 'Github'", "printf '%s' \"$2\""
	switch mode {
	case ScannerLeakValue:
		name = "printf '%s' \"$1\""
	case ScannerLeakPayload:
		name = "printf '%s' \"${1#*_}\""
	case ScannerLeakPath:
		where = "printf '%s' \"$1\""
	}
	return "name() { " + name + "; }\nwhere() { " + where + "; }\n"
}

// Scanner installs a stub scanner and returns the program to name.
func (d *Disk) Scanner(mode string) (string, error) {
	d.stubs++
	name := "stubs/" + mode + "-" + strconv.Itoa(d.stubs)
	script := "#!/usr/bin/env bash\nset -uo pipefail\nlog='" + d.Path("scanner.log") + "'\n" +
		stubFault(mode) + stubFields(mode) + stubBody
	if err := d.Write(name, script); err != nil {
		return "", err
	}
	if err := os.Chmod(d.Path(name), 0o755); err != nil {
		return "", fmt.Errorf("make the stub executable: %w", err)
	}
	return d.Path(name), nil
}

// InstallScanner copies an installed scanner to name, executable.
func (d *Disk) InstallScanner(program, name string) error {
	content, err := os.ReadFile(program)
	if err != nil {
		return fmt.Errorf("read the stub: %w", err)
	}
	if err := d.Write(name, string(content)); err != nil {
		return err
	}
	if err := os.Chmod(d.Path(name), 0o755); err != nil {
		return fmt.Errorf("make %s executable: %w", name, err)
	}
	return nil
}

// ScannerCalls reports, for each scanner run so far, whether it found a
// credential shape.
func (d *Disk) ScannerCalls() ([]bool, error) {
	files, err := d.Tree("scanner.log")
	if err != nil {
		return nil, err
	}
	var calls []bool
	for line := range strings.FieldsSeq(files["."]) {
		calls = append(calls, line == "yes")
	}
	return calls, nil
}

// waitDeadline bounds every wait on another run.
const waitDeadline = 20 * time.Second

// WaitFor waits for a file of the scenario, until ended closes.
func (d *Disk) WaitFor(name string, ended <-chan struct{}) error {
	deadline := time.After(waitDeadline)
	for {
		if content, err := os.ReadFile(d.Path(name)); err == nil && strings.HasSuffix(string(content), "\n") {
			return nil
		}
		select {
		case <-ended:
			return fmt.Errorf("the run ended before %s appeared", name)
		case <-deadline:
			return fmt.Errorf("%s did not appear in time", name)
		case <-time.After(20 * time.Millisecond):
		}
	}
}

// WaitingScanner is the file a waiting scanner writes its process ID to.
const WaitingScanner = "scanner.log.wait"

// Platform names this machine as the pinned matrix does.
func (d *Disk) Platform() string { return runtime.GOOS + "_" + runtime.GOARCH }

// Close removes the scenario's directory.
func (d *Disk) Close() error {
	err := filepath.WalkDir(d.root, func(path string, entry fs.DirEntry, err error) error {
		if err == nil && entry.IsDir() {
			return os.Chmod(path, 0o700)
		}
		return ignoreMissing(err)
	})
	return errors.Join(err, os.RemoveAll(d.root))
}
