package main

import (
	"strings"
	"testing"
)

// The entry file passes the arguments and both streams on, and returns the
// gate's status.
func TestTheEntryPassesArgumentsStreamsAndStatus(t *testing.T) {
	t.Parallel()

	var stdout, stderr strings.Builder
	if status := execute([]string{"leaf", "/unused", "--print-pin"}, &stdout, &stderr); status != 0 {
		t.Fatalf("status %d: %s", status, stderr.String())
	}
	if !strings.HasPrefix(stdout.String(), "trufflehog 3.97.1\n") {
		t.Errorf("stdout %q", stdout.String())
	}
	stdout.Reset()
	if status := execute(nil, &stdout, &stderr); status != 2 || stdout.Len() != 0 {
		t.Errorf("status %d, stdout %q", status, stdout.String())
	}
	if stderr.String() != "[public-safety] blocked scan-error unrecognized mode\n" {
		t.Errorf("stderr %q", stderr.String())
	}
}
