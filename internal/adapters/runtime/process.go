// Child-process helpers that more than one adapter uses.

package runtime

import (
	"errors"
	"io/fs"
	"os"
	"os/exec"
)

// boundedCapture keeps at most one byte past its limit and counts the rest
// without retaining it. It never blocks the child, so Wait owns the copy and no
// reader can race the pipe being closed under it.
type boundedCapture struct {
	limit int
	kept  []byte
	total int64
}

func (c *boundedCapture) Write(path []byte) (int, error) {
	c.total += int64(len(path))
	if room := c.limit + 1 - len(c.kept); room > 0 {
		if len(path) < room {
			room = len(path)
		}
		c.kept = append(c.kept, path[:room]...)
	}
	return len(path), nil
}

// killFailure reports a failed kill of a child that outlived its timeout. A
// child that already exited has no process to signal, so that outcome is not a
// failure: the timeout is reported either way.
func killFailure(err error) error {
	if err == nil || errors.Is(err, os.ErrProcessDone) {
		return nil
	}
	return err
}

// The two statuses a child RHINO requires can end with when it never ran: 127
// when it was not found, 126 when it was found but cannot be executed.
const (
	statusChildNotFound      = 127
	statusChildNotExecutable = 126
)

// startStatus classifies an error from starting a child: 127 when the
// executable was not found, 126 when it was found but cannot be executed, and 0
// for any other failure, which a caller reports as a refusal. Gate children and
// every other required child share this one mapping. It reads the error through
// any wrapping, so a caller may add context with %w before it classifies.
func startStatus(err error) int {
	// LookPath reports a bare name through ErrNotFound, while an absolute path
	// surfaces the kernel's ENOENT directly; the oracle maps both by kind to 127.
	if errors.Is(err, exec.ErrNotFound) || errors.Is(err, os.ErrNotExist) {
		return statusChildNotFound
	}
	// The oracle maps PermissionDenied to 126. Go surfaces a non-executable
	// child as EACCES, which is neither an ExitError nor ErrNotFound, so without
	// this arm the 126 path is unreachable. Go reports a non-executable file it
	// finds by path as fs.ErrPermission, which the same arm reads.
	if errors.Is(err, fs.ErrPermission) {
		return statusChildNotExecutable
	}
	return 0
}
