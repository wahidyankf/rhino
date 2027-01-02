package outbound

import (
	"errors"
	"io"
	"io/fs"
	"maps"
	"os"
	"strings"
	"syscall"
	"testing"
	"time"

	repositoryapp "github.com/wahidyankf/rhino/internal/repository/application"
)

// hostTree reads the local files of one checkout through the adapter, the way a tree that holds it does.
type hostTree struct{ dir string }

func (h hostTree) ReadLocalFile(name string) ([]byte, error) {
	return LocalFiles{}.ReadRootFile(h.dir, name)
}

func (h hostTree) ReadPrimaryLocalFile(name string) ([]byte, error) {
	return LocalFiles{}.ReadPrimaryRootFile(h.dir, name)
}

func (h hostTree) MachineHostname() (string, error) { return LocalFiles{}.MachineHostname() }

// fakeInfo is the metadata a fake handle reports.
type fakeInfo struct {
	mode  fs.FileMode
	size  int64
	owner uint32
}

func (f fakeInfo) Name() string       { return "fake" }
func (f fakeInfo) Size() int64        { return f.size }
func (f fakeInfo) Mode() fs.FileMode  { return f.mode }
func (f fakeInfo) ModTime() time.Time { return time.Time{} }
func (f fakeInfo) IsDir() bool        { return f.mode.IsDir() }
func (f fakeInfo) Sys() any           { return &syscall.Stat_t{Uid: f.owner} }

// fakeHandle is an opened file that answers from fixed values.
type fakeHandle struct {
	info    fs.FileInfo
	statErr error
	body    io.Reader
}

func (h fakeHandle) Stat() (fs.FileInfo, error) { return h.info, h.statErr }
func (h fakeHandle) Read(p []byte) (int, error) { return h.body.Read(p) }
func (h fakeHandle) Close() error               { return nil }

// fakeOpener answers an open with a fixed handle or error.
type fakeOpener struct {
	handle localHandle
	err    error
}

//nolint:ireturn // The opener seam returns the handle interface so a test double can stand in.
func (o fakeOpener) OpenLocal(string) (localHandle, error) {
	if o.err != nil {
		return nil, o.err
	}
	return o.handle, nil
}

// failingReader fails every read.
type failingReader struct{}

func (failingReader) Read([]byte) (int, error) { return 0, errors.New("read failed") }

func regular(body string) fakeHandle {
	return fakeHandle{info: fakeInfo{mode: 0o644, size: int64(len(body))}, body: strings.NewReader(body)}
}

func withOpener(t *testing.T, opener localOpener) {
	t.Helper()
	saved := hostLocalFiles
	hostLocalFiles = opener
	t.Cleanup(func() { hostLocalFiles = saved })
}

//nolint:paralleltest // The test replaces package-level state that a parallel test would observe.
func TestReadLocalFileClassifiesEveryOpenAndStatAnswer(t *testing.T) {
	tree := hostTree{dir: "/repo"}
	cases := []struct {
		name    string
		opener  localOpener
		want    error
		content string
	}{
		{"missing file is absent", fakeOpener{err: fs.ErrNotExist}, repositoryapp.ErrLocalFileMissing, ""},
		{"link at the path is unsafe", fakeOpener{err: syscall.ELOOP}, repositoryapp.ErrLocalFileUnsafe, ""},
		{"other open failure is unreadable", fakeOpener{err: syscall.EACCES}, repositoryapp.ErrLocalFileUnreadable, ""},
		{"stat failure is unreadable", fakeOpener{handle: fakeHandle{statErr: errors.New("stat")}}, repositoryapp.ErrLocalFileUnreadable, ""},
		{"directory is unsafe", fakeOpener{handle: fakeHandle{info: fakeInfo{mode: fs.ModeDir | 0o755}}}, repositoryapp.ErrLocalFileUnsafe, ""},
		{"special file is unsafe", fakeOpener{handle: fakeHandle{info: fakeInfo{mode: fs.ModeNamedPipe | 0o600}}}, repositoryapp.ErrLocalFileUnsafe, ""},
		{"stated size over the limit is too large", fakeOpener{handle: fakeHandle{info: fakeInfo{mode: 0o644, size: repositoryapp.LocalFileLimit + 1}}}, repositoryapp.ErrLocalFileTooLarge, ""},
		{"read failure is unreadable", fakeOpener{handle: fakeHandle{info: fakeInfo{mode: 0o644}, body: failingReader{}}}, repositoryapp.ErrLocalFileUnreadable, ""},
		{"bytes past the limit are too large", fakeOpener{handle: fakeHandle{info: fakeInfo{mode: 0o644}, body: strings.NewReader(strings.Repeat("a", repositoryapp.LocalFileLimit+1))}}, repositoryapp.ErrLocalFileTooLarge, ""},
		{"regular file reads its bytes", fakeOpener{handle: regular("contexts: []\n")}, nil, "contexts: []\n"},
	}
	//nolint:paralleltest // Each case replaces package-level state that a parallel test would observe.
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			withOpener(t, testCase.opener)
			data, err := tree.ReadLocalFile("agent-context.local.yml")
			if (testCase.want == nil && err != nil) || (testCase.want != nil && !errors.Is(err, testCase.want)) {
				t.Fatalf("ReadLocalFile error = %v, want %v", err, testCase.want)
			}
			if string(data) != testCase.content {
				t.Fatalf("ReadLocalFile data = %q, want %q", data, testCase.content)
			}
		})
	}
}

//nolint:paralleltest // The test replaces package-level state that a parallel test would observe.
func TestMachineHostnameReportsTheHostnameOrItsError(t *testing.T) {
	tree := hostTree{dir: "/repo"}
	saved := hostMachineName
	t.Cleanup(func() { hostMachineName = saved })
	hostMachineName = func() (string, error) { return "example-desktop", nil }
	if got, err := tree.MachineHostname(); err != nil || got != "example-desktop" {
		t.Fatalf("MachineHostname = %q, %v; want example-desktop", got, err)
	}
	hostMachineName = func() (string, error) { return "", errors.New("no hostname") }
	if _, err := tree.MachineHostname(); err == nil {
		t.Fatal("MachineHostname hid its error")
	}
}

// mapOpener answers each path from a fixed table, and reports every other path as absent.
type mapOpener map[string]fakeHandle

//nolint:ireturn // The opener seam returns the handle interface so a test double can stand in.
func (m mapOpener) OpenLocal(name string) (localHandle, error) {
	handle, ok := m[name]
	if !ok {
		return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrNotExist}
	}
	return handle, nil
}

// linkedTree returns a tree whose worktree .git file names a primary checkout, with the given primary files.
func linkedTree(primary map[string]fakeHandle) mapOpener {
	files := mapOpener{
		"/work/.git":                           regular("gitdir: /primary/.git/worktrees/wt\n"),
		"/primary/.git/worktrees/wt/commondir": regular("../..\n"),
		"/primary/.git/worktrees/wt/gitdir":    regular("/work/.git\n"),
	}
	maps.Copy(files, primary)
	return files
}

func owned() uint32 { return uint32(os.Geteuid()) } //nolint:gosec // A user ID is a 32-bit value on every supported platform.

//nolint:paralleltest // The test replaces package-level state that a parallel test would observe.
func TestReadPrimaryLocalFileFollowsOnlyALinkedWorktreeWithAConfig(t *testing.T) {
	tree := hostTree{dir: "/work"}
	cases := readPrimaryLocalFileFollowsOnlyALinkedWorktreeWithAConfigCases()
	//nolint:paralleltest // Each case replaces package-level state that a parallel test would observe.
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			withOpener(t, testCase.files)
			data, err := tree.ReadPrimaryLocalFile("agent-context.local.yml")
			if (testCase.want == nil && err != nil) || (testCase.want != nil && !errors.Is(err, testCase.want)) {
				t.Fatalf("ReadPrimaryLocalFile error = %v, want %v", err, testCase.want)
			}
			if string(data) != testCase.content {
				t.Fatalf("ReadPrimaryLocalFile data = %q, want %q", data, testCase.content)
			}
		})
	}
}

// readPrimaryLocalFileFollowsOnlyALinkedWorktreeWithAConfigCase is one case TestReadPrimaryLocalFileFollowsOnlyALinkedWorktreeWithAConfig runs.
type readPrimaryLocalFileFollowsOnlyALinkedWorktreeWithAConfigCase struct {
	name    string
	files   mapOpener
	want    error
	content string
}

// readPrimaryLocalFileFollowsOnlyALinkedWorktreeWithAConfigCases returns the cases TestReadPrimaryLocalFileFollowsOnlyALinkedWorktreeWithAConfig runs.
func readPrimaryLocalFileFollowsOnlyALinkedWorktreeWithAConfigCases() []readPrimaryLocalFileFollowsOnlyALinkedWorktreeWithAConfigCase {
	return []readPrimaryLocalFileFollowsOnlyALinkedWorktreeWithAConfigCase{
		{
			name: "primary read succeeds for an owned, private file",
			files: linkedTree(map[string]fakeHandle{
				"/primary/repo-config.yml":         regular("schema: x\n"),
				"/primary/agent-context.local.yml": {info: fakeInfo{mode: 0o600, owner: owned()}, body: strings.NewReader("contexts: []\n")},
			}),
			content: "contexts: []\n",
		},
		{
			name:  "a worktree that is not linked reads nothing",
			files: mapOpener{"/work/.git": {info: fakeInfo{mode: fs.ModeDir | 0o755}}},
			want:  repositoryapp.ErrLocalFileMissing,
		},
		{
			name:  "a worktree with no .git file reads nothing",
			files: mapOpener{},
			want:  repositoryapp.ErrLocalFileMissing,
		},
		{
			name:  "a .git file that names no gitdir reads nothing",
			files: mapOpener{"/work/.git": regular("not a gitdir line\n")},
			want:  repositoryapp.ErrLocalFileMissing,
		},
		{
			name:  "a primary without commondir reads nothing",
			files: mapOpener{"/work/.git": regular("gitdir: /primary/.git/worktrees/wt\n")},
			want:  repositoryapp.ErrLocalFileMissing,
		},
		{
			name: "a primary without repo-config reads nothing",
			files: linkedTree(map[string]fakeHandle{
				"/primary/agent-context.local.yml": {info: fakeInfo{mode: 0o600, owner: owned()}, body: strings.NewReader("contexts: []\n")},
			}),
			want: repositoryapp.ErrLocalFileMissing,
		},
		{
			name: "a primary file another user owns is refused",
			files: linkedTree(map[string]fakeHandle{
				"/primary/repo-config.yml":         regular("schema: x\n"),
				"/primary/agent-context.local.yml": {info: fakeInfo{mode: 0o600, owner: owned() + 1}, body: strings.NewReader("contexts: []\n")},
			}),
			want: repositoryapp.ErrLocalFileNotOwned,
		},
		{
			name: "a group-writable primary file is refused",
			files: linkedTree(map[string]fakeHandle{
				"/primary/repo-config.yml":         regular("schema: x\n"),
				"/primary/agent-context.local.yml": {info: fakeInfo{mode: 0o664, owner: owned()}, body: strings.NewReader("contexts: []\n")},
			}),
			want: repositoryapp.ErrLocalFileWritable,
		},
		{
			name: "an other-writable primary file is refused",
			files: linkedTree(map[string]fakeHandle{
				"/primary/repo-config.yml":         regular("schema: x\n"),
				"/primary/agent-context.local.yml": {info: fakeInfo{mode: 0o602, owner: owned()}, body: strings.NewReader("contexts: []\n")},
			}),
			want: repositoryapp.ErrLocalFileWritable,
		},
		{
			name: "a primary file that is missing is absent",
			files: linkedTree(map[string]fakeHandle{
				"/primary/repo-config.yml": regular("schema: x\n"),
			}),
			want: repositoryapp.ErrLocalFileMissing,
		},
	}
}

//nolint:paralleltest // The test replaces package-level state that a parallel test would observe.
func TestReadPrimaryLocalFileChecksRepoConfigForPresenceNotSize(t *testing.T) {
	large := strings.Repeat("#", int(repositoryapp.LocalFileLimit)+1)
	withOpener(t, linkedTree(map[string]fakeHandle{
		"/primary/repo-config.yml":         regular(large),
		"/primary/agent-context.local.yml": {info: fakeInfo{mode: 0o600, owner: owned()}, body: strings.NewReader("contexts: []\n")},
	}))
	got, err := (hostTree{dir: "/work"}).ReadPrimaryLocalFile("agent-context.local.yml")
	if err != nil || string(got) != "contexts: []\n" {
		t.Fatalf("primary read beside a large repo-config = %q, %v; want the file", got, err)
	}
}

//nolint:paralleltest // The test replaces package-level state that a parallel test would observe.
func TestReadPrimaryLocalFileRefusesAWorktreeThatIsNotLinkedBack(t *testing.T) {
	files := linkedTree(map[string]fakeHandle{
		"/primary/repo-config.yml":         regular("schema: x\n"),
		"/primary/agent-context.local.yml": {info: fakeInfo{mode: 0o600, owner: owned()}, body: strings.NewReader("contexts: []\n")},
	})
	files["/primary/.git/worktrees/wt/gitdir"] = regular("/elsewhere/.git\n")
	withOpener(t, files)
	if _, err := (hostTree{dir: "/work"}).ReadPrimaryLocalFile("agent-context.local.yml"); !errors.Is(err, repositoryapp.ErrLocalFileMissing) {
		t.Fatalf("back-link to another worktree: err = %v, want absent", err)
	}
}
