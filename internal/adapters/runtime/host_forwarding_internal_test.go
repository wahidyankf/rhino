package runtime

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"reflect"
	"testing"
)

// errForward is the answer every recorder gives. A wrapper that dropped its
// result would return nil and fail the check.
var errForward = errors.New("forwarded")

// swapCall replaces one operating-system call with a recorder and returns the
// function that restores the call.
func swapCall[T any](target *T, recorder T) func() {
	previous := *target
	*target = recorder
	return func() { *target = previous }
}

// TestOSSeamsForwardEachCallUnchanged replaces every operating-system call the
// seams forward to with a recorder, then calls each wrapper with a probe. Each
// recorder checks what it received, so a wrapper that dropped, reordered, or
// altered an argument or result fails here. No call reaches the host.
//
//nolint:paralleltest // The test swaps package-level seams a parallel test would observe.
func TestOSSeamsForwardEachCallUnchanged(t *testing.T) {
	forwardFileReads(t)
	forwardFileWrites(t)
	forwardCommands(t)
	forwardEnvironment(t)
}

// forwardProbe is the argument and answer every recorder deals in.
const forwardProbe = "probe"

// expectForward fails when a wrapper's results, and what its recorder saw,
// differ from what the recorder was given and answered.
func expectForward(t *testing.T, call string, got, want []any) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("%s forwarded %d values, want %d", call, len(got), len(want))
	}
	for index := range want {
		if !forwardedSame(got[index], want[index]) {
			t.Fatalf("%s forwarded %v, want %v", call, got, want)
		}
	}
}

// forwardedSame compares an error and a command by identity, so only the
// recorder's own error and the caller's own command pass; an equal copy does
// not. Any other value is compared by equality.
func forwardedSame(got, want any) bool {
	switch wanted := want.(type) {
	case error:
		gotErr, isErr := got.(error)
		return isErr && errors.Is(gotErr, wanted) && errors.Unwrap(gotErr) == nil
	case *hostCommand:
		gotCommand, isCommand := got.(*hostCommand)
		return isCommand && gotCommand == wanted
	}
	return reflect.DeepEqual(got, want)
}

// forwardFileReads checks the file-system seams that only read.
func forwardFileReads(t *testing.T) {
	t.Helper()
	const probe = forwardProbe
	var seen string
	system := osFileSystem{}

	defer swapCall(&sysGetwd, func() (string, error) { return probe, errForward })()
	dir, err := system.Getwd()
	expectForward(t, "Getwd", []any{dir, err}, []any{probe, errForward})

	defer swapCall(&sysLstat, func(name string) (fs.FileInfo, error) { seen = name; return nil, errForward })()
	_, err = system.Lstat(probe)
	expectForward(t, "Lstat", []any{err, seen}, []any{errForward, probe})

	defer swapCall(&sysStat, func(name string) (fs.FileInfo, error) { seen = name; return nil, errForward })()
	_, err = system.Stat(probe)
	expectForward(t, "Stat", []any{err, seen}, []any{errForward, probe})

	defer swapCall(&sysReadlink, func(name string) (string, error) { seen = name; return probe, errForward })()
	link, err := system.Readlink(probe)
	expectForward(t, "Readlink", []any{link, err, seen}, []any{probe, errForward, probe})

	defer swapCall(&sysEvalSymlinks, func(name string) (string, error) { seen = name; return probe, errForward })()
	evaluated, err := system.EvalSymlinks(probe)
	expectForward(t, "EvalSymlinks", []any{evaluated, err, seen}, []any{probe, errForward, probe})

	defer swapCall(&sysReadFile, func(name string) ([]byte, error) { seen = name; return []byte(probe), errForward })()
	data, err := system.ReadFile(probe)
	expectForward(t, "ReadFile", []any{string(data), err, seen}, []any{probe, errForward, probe})

	defer swapCall(&sysReadDir, func(name string) ([]fs.DirEntry, error) { seen = name; return nil, errForward })()
	_, err = system.ReadDir(probe)
	expectForward(t, "ReadDir", []any{err, seen}, []any{errForward, probe})

	defer swapCall(&sysWalkDir, func(root string, visit fs.WalkDirFunc) error { seen = root; return visit(root, nil, errForward) })()
	visited := false
	err = system.WalkDir(probe, func(string, fs.DirEntry, error) error { visited = true; return errForward })
	expectForward(t, "WalkDir", []any{err, seen, visited}, []any{errForward, probe, true})

	defer swapCall(&sysOpen, func(name string) (*os.File, error) { seen = name; return nil, errForward })()
	_, err = system.Open(probe)
	expectForward(t, "Open", []any{err, seen}, []any{errForward, probe})
}

// forwardFileWrites checks the file-system seams that change the disk.
func forwardFileWrites(t *testing.T) {
	t.Helper()
	const probe = forwardProbe
	var seen string
	system := osFileSystem{}

	defer swapCall(&sysMkdir, func(name string, _ fs.FileMode) error { seen = name; return errForward })()
	expectForward(t, "Mkdir", []any{system.Mkdir(probe, 0o755), seen}, []any{errForward, probe})

	defer swapCall(&sysMkdirAll, func(name string, _ fs.FileMode) error { seen = name; return errForward })()
	expectForward(t, "MkdirAll", []any{system.MkdirAll(probe, 0o755), seen}, []any{errForward, probe})

	defer swapCall(&sysMkdirTemp, func(dir, pattern string) (string, error) { seen = dir + pattern; return probe, errForward })()
	made, err := system.MkdirTemp("d", "p")
	expectForward(t, "MkdirTemp", []any{made, err, seen}, []any{probe, errForward, "dp"})

	defer swapCall(&sysCreateTemp, func(dir, pattern string) (*os.File, error) { seen = dir + pattern; return nil, errForward })()
	_, err = system.CreateTemp("d", "p")
	expectForward(t, "CreateTemp", []any{err, seen}, []any{errForward, "dp"})

	defer swapCall(&sysOpenFile, func(name string, _ int, _ fs.FileMode) (*os.File, error) {
		seen = name
		return nil, errForward
	})()
	_, err = system.OpenFile(probe, os.O_RDONLY, 0o600)
	expectForward(t, "OpenFile", []any{err, seen}, []any{errForward, probe})

	defer swapCall(&sysWriteFile, func(name string, data []byte, _ fs.FileMode) error { seen = name + string(data); return errForward })()
	expectForward(t, "WriteFile", []any{system.WriteFile("n", []byte("d"), 0o600), seen}, []any{errForward, "nd"})

	defer swapCall(&sysChmod, func(name string, _ fs.FileMode) error { seen = name; return errForward })()
	expectForward(t, "Chmod", []any{system.Chmod(probe, 0o600), seen}, []any{errForward, probe})

	defer swapCall(&sysRename, func(oldpath, newpath string) error { seen = oldpath + newpath; return errForward })()
	expectForward(t, "Rename", []any{system.Rename("a", "b"), seen}, []any{errForward, "ab"})

	defer swapCall(&sysRemove, func(name string) error { seen = name; return errForward })()
	expectForward(t, "Remove", []any{system.Remove(probe), seen}, []any{errForward, probe})

	defer swapCall(&sysRemoveAll, func(name string) error { seen = name; return errForward })()
	expectForward(t, "RemoveAll", []any{system.RemoveAll(probe), seen}, []any{errForward, probe})
}

// forwardCommands checks the child-process seams.
func forwardCommands(t *testing.T) {
	t.Helper()
	const probe = forwardProbe
	var seen string
	var ran *hostCommand

	answer := &hostCommand{Path: probe}
	defer swapCall(&sysCommand, func(name string, arguments ...string) *hostCommand {
		seen = name + arguments[0]
		return answer
	})()
	command := (osCommands{}).Command(probe, "x")
	expectForward(t, "Command", []any{command, seen}, []any{answer, probe + "x"})

	defer swapCall(&sysCommandContext, func(_ context.Context, name string, _ ...string) *hostCommand {
		seen = name
		return answer
	})()
	command = (osCommands{}).CommandContext(context.Background(), probe)
	expectForward(t, "CommandContext", []any{command, seen}, []any{answer, probe})

	defer swapCall(&sysOutput, func(c *hostCommand) ([]byte, error) { ran = c; return []byte(probe), errForward })()
	given := &hostCommand{Path: probe}
	output, err := (osCommands{}).Output(given)
	expectForward(t, "Output", []any{string(output), err, ran}, []any{probe, errForward, given})

	defer swapCall(&sysRun, func(c *hostCommand) error { ran = c; return errForward })()
	ran = nil
	err = (osCommands{}).Run(given)
	expectForward(t, "Run", []any{err, ran}, []any{errForward, given})

	defer swapCall(&sysStart, func(c *hostCommand) error { ran = c; return errForward })()
	ran = nil
	err = (osCommands{}).Start(given)
	expectForward(t, "Start", []any{err, ran}, []any{errForward, given})

	defer swapCall(&sysLookPath, func(file string) (string, error) { seen = file; return probe, errForward })()
	found, err := (osCommands{}).LookPath(probe)
	expectForward(t, "LookPath", []any{found, err, seen}, []any{probe, errForward, probe})
}

// forwardEnvironment checks the process-environment seams.
func forwardEnvironment(t *testing.T) {
	t.Helper()
	const probe = forwardProbe
	var seen string

	defer swapCall(&sysGetenv, func(key string) string { seen = key; return probe })()
	expectForward(t, "Getenv", []any{(osEnvironment{}).Getenv(probe), seen}, []any{probe, probe})

	defer swapCall(&sysLookupEnv, func(key string) (string, bool) { seen = key; return probe, true })()
	value, ok := (osEnvironment{}).LookupEnv(probe)
	expectForward(t, "LookupEnv", []any{value, ok, seen}, []any{probe, true, probe})

	defer swapCall(&sysEnviron, func() []string { return []string{probe} })()
	expectForward(t, "Environ", []any{(osEnvironment{}).Environ()}, []any{[]string{probe}})

	defer swapCall(&sysGetpid, func() int { return 7 })()
	expectForward(t, "Getpid", []any{(osEnvironment{}).Getpid()}, []any{7})
}
