package main

import (
	"context"
	"os"
	"slices"
	"syscall"
	"testing"

	platformcli "github.com/wahidyankf/rhino/internal/platform/cli"
)

// The tests call the helper in internal/bdd/world, which wires the routes
// itself, so this test holds the production wiring to the command table: a leaf
// the command offers and does not route would panic when run.
func TestEveryLeafCommandHasAProductionRoute(t *testing.T) {
	t.Parallel()

	leaves := platformcli.Leaves()
	if len(leaves) == 0 {
		t.Fatal("control: the command table holds no leaf")
	}
	wired := routes(context.Background())
	categories := make([]string, 0, len(leaves))
	for _, leaf := range leaves {
		categories = append(categories, leaf.Category)
		if wired[leaf.Category] == nil {
			t.Errorf("rhino %v has no production route for category %q", leaf.Path, leaf.Category)
		}
	}
	for category := range wired {
		if !slices.Contains(categories, category) {
			t.Errorf("the production routes hold %q, which no leaf command selects", category)
		}
	}
}

func TestExecuteVersionExitsClean(t *testing.T) {
	t.Parallel()

	if code := runProduction(context.Background(), []string{"version"}); code != 0 {
		t.Fatalf("version exited %d", code)
	}
}

func TestExecuteUnknownCommandIsRefused(t *testing.T) {
	t.Parallel()

	if code := runProduction(context.Background(), []string{"nope", "validate"}); code != 2 {
		t.Fatalf("unknown command exited %d", code)
	}
}

// handSignals is a signal source that delivers one signal as soon as it is asked
// to notify.
type handSignals struct{ signal syscall.Signal }

func (h handSignals) Notify(channel chan<- os.Signal, _ ...os.Signal) { channel <- h.signal }

func (handSignals) Stop(chan<- os.Signal) {}

// A run ended by a signal reports 128 plus the signal number, the status the
// exit-status convention names for a death by signal.
func TestExecuteSignalledRunReturns128PlusTheSignal(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		signal syscall.Signal
		want   int
	}{
		{name: "interrupt", signal: syscall.SIGINT, want: 130},
		{name: "termination", signal: syscall.SIGTERM, want: 143},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			ctx, stop := platformcli.SignalContextFrom(context.Background(), handSignals{signal: test.signal})
			defer stop()
			<-ctx.Done()
			if code := runProduction(ctx, []string{"version"}); code != test.want {
				t.Fatalf("run cancelled by %v exited %d, want %d", test.signal, code, test.want)
			}
		})
	}
}

func TestExecuteCancelledContextReturns130(t *testing.T) {
	t.Parallel()

	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	if code := runProduction(cancelled, []string{"version"}); code != 130 {
		t.Fatalf("cancelled run exited %d, want 130", code)
	}
}
