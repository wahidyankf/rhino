// Integration level: this file reaches the real host, so the default build omits it (see .golangci.yml).

//go:build integration

package runtime_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/wahidyankf/rhino/internal/application"

	"github.com/wahidyankf/rhino/internal/adapters/runtime"
)

func writeGateChild(t *testing.T, mode os.FileMode) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "gate-child")
	if err := os.WriteFile(path, []byte("#!/bin/sh\nexit 0\n"), mode); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestLaunchMapsNonExecutableChild(t *testing.T) {
	t.Parallel()

	child := writeGateChild(t, 0o644)
	launched := runtime.OSLauncher{}.Launch(application.GateLaunch{Argv: []string{child}, Directory: t.TempDir(), Surface: "", Stdin: nil, Environment: nil})
	if !launched.NotExecutable {
		t.Fatalf("non-executable child not mapped to 126: %+v", launched)
	}
	if launched.NotFound || launched.Refused != "" {
		t.Fatalf("wrong vocabulary for non-executable child: %+v", launched)
	}
}

func TestLaunchMapsMissingChild(t *testing.T) {
	t.Parallel()

	missing := filepath.Join(t.TempDir(), "does-not-exist")
	launched := runtime.OSLauncher{}.Launch(application.GateLaunch{Argv: []string{missing}, Directory: t.TempDir(), Surface: "", Stdin: nil, Environment: nil})
	if !launched.NotFound {
		t.Fatalf("missing child not mapped to 127: %+v", launched)
	}
}

//nolint:paralleltest // The test writes and then runs a fixture executable; a parallel fork could hold it open (ETXTBSY).
func TestLaunchKillsChildOnCancellation(t *testing.T) {
	child := func() string {
		t.Helper()
		path := filepath.Join(t.TempDir(), "gate-child")
		if err := os.WriteFile(path, []byte("#!/bin/sh\nsleep 30\n"), 0o755); err != nil {
			t.Fatal(err)
		}
		return path
	}()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan application.Launched, 1)
	go func() {
		//nolint:contextcheck // Launch takes its context from the adapter's Ctx field.
		done <- runtime.OSLauncher{Ctx: ctx}.Launch(application.GateLaunch{Argv: []string{child}, Directory: t.TempDir(), Surface: "", Stdin: nil, Environment: nil})
	}()
	time.Sleep(200 * time.Millisecond)
	cancel()
	select {
	case launched := <-done:
		if launched.Refused == "" || launched.NotFound || launched.NotExecutable {
			t.Fatalf("cancellation not reported as refusal: %+v", launched)
		}
	case <-time.After(25 * time.Second):
		t.Fatal("cancelled child did not return")
	}
}
