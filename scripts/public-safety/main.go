// Package main is the public-safety gate's program. The shell wrappers beside
// it build and run it, because "go run" does not keep an exit status:
//
//	public-safety leaf <home> [arguments...]   screen the named inputs
//	public-safety gate <home>                  screen a lifecycle surface
//
// <home> is the directory that holds the wrappers and the shape set. The logic
// is in scripts/lib/publicsafety.
package main

import (
	"context"
	"io"
	"os"
	"os/signal"
	"syscall"

	"github.com/wahidyankf/rhino/scripts/lib/publicsafety"
	"github.com/wahidyankf/rhino/scripts/lib/publicsafety/host"
)

func main() {
	os.Exit(execute(os.Args[1:], os.Stdout, os.Stderr))
}

// execute runs the gate. A signal cancels the run, which then ends as a scan
// error after its working directories are removed.
func execute(arguments []string, stdout, stderr io.Writer) int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	defer stop()
	return publicsafety.Main(ctx, arguments, host.New(stdout, stderr))
}
