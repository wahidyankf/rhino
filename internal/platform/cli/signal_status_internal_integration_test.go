// Integration level: this file reaches the real host, so the default build omits it (see .golangci.yml).

//go:build integration

package cli

import (
	"context"
	"errors"
	"syscall"
	"testing"
	"time"
)

// TestSignalContextCarriesTheSignal proves a delivered termination signal
// cancels the context with that signal as its cause, so the CLI boundary can
// report the status for the signal that actually ended the run.
//
//nolint:paralleltest // The test installs or sends process-wide signals that a parallel test would receive.
func TestSignalContextCarriesTheSignal(t *testing.T) {
	ctx, stop := SignalContext(context.Background())
	defer stop()
	if err := syscall.Kill(syscall.Getpid(), syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	select {
	case <-ctx.Done():
	case <-time.After(5 * time.Second):
		t.Fatal("termination signal did not cancel the context")
	}
	if cause := context.Cause(ctx); !errors.Is(cause, signalCauseError(syscall.SIGTERM)) {
		t.Fatalf("cause = %v, want SIGTERM", cause)
	}
}
