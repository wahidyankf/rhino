package runtime

import (
	"errors"
	"io"
	"io/fs"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/wahidyankf/rhino/internal/application"
)

// fakeInfo is the metadata a fake handle reports.
type fakeInfo struct {
	mode fs.FileMode
	size int64
}

func (f fakeInfo) Name() string       { return "fake" }
func (f fakeInfo) Size() int64        { return f.size }
func (f fakeInfo) Mode() fs.FileMode  { return f.mode }
func (f fakeInfo) ModTime() time.Time { return time.Time{} }
func (f fakeInfo) IsDir() bool        { return f.mode.IsDir() }
func (f fakeInfo) Sys() any           { return nil }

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

func TestReadLocalFileClassifiesEveryOpenAndStatAnswer(t *testing.T) {
	tree := &DiskTree{Dir: "/repo"}
	cases := []struct {
		name    string
		opener  localOpener
		want    error
		content string
	}{
		{"missing file is absent", fakeOpener{err: fs.ErrNotExist}, application.ErrLocalFileMissing, ""},
		{"link at the path is unsafe", fakeOpener{err: syscall.ELOOP}, application.ErrLocalFileUnsafe, ""},
		{"other open failure is unreadable", fakeOpener{err: syscall.EACCES}, application.ErrLocalFileUnreadable, ""},
		{"stat failure is unreadable", fakeOpener{handle: fakeHandle{statErr: errors.New("stat")}}, application.ErrLocalFileUnreadable, ""},
		{"directory is unsafe", fakeOpener{handle: fakeHandle{info: fakeInfo{mode: fs.ModeDir | 0o755}}}, application.ErrLocalFileUnsafe, ""},
		{"special file is unsafe", fakeOpener{handle: fakeHandle{info: fakeInfo{mode: fs.ModeNamedPipe | 0o600}}}, application.ErrLocalFileUnsafe, ""},
		{"stated size over the limit is too large", fakeOpener{handle: fakeHandle{info: fakeInfo{mode: 0o644, size: application.LocalFileLimit + 1}}}, application.ErrLocalFileTooLarge, ""},
		{"read failure is unreadable", fakeOpener{handle: fakeHandle{info: fakeInfo{mode: 0o644}, body: failingReader{}}}, application.ErrLocalFileUnreadable, ""},
		{"bytes past the limit are too large", fakeOpener{handle: fakeHandle{info: fakeInfo{mode: 0o644}, body: strings.NewReader(strings.Repeat("a", application.LocalFileLimit+1))}}, application.ErrLocalFileTooLarge, ""},
		{"regular file reads its bytes", fakeOpener{handle: regular("contexts: []\n")}, nil, "contexts: []\n"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			withOpener(t, tc.opener)
			data, err := tree.ReadLocalFile("agent-context.local.yml")
			if (tc.want == nil && err != nil) || (tc.want != nil && !errors.Is(err, tc.want)) {
				t.Fatalf("ReadLocalFile error = %v, want %v", err, tc.want)
			}
			if string(data) != tc.content {
				t.Fatalf("ReadLocalFile data = %q, want %q", data, tc.content)
			}
		})
	}
}

func TestMachineHostnameReportsTheHostnameOrItsError(t *testing.T) {
	tree := &DiskTree{Dir: "/repo"}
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
