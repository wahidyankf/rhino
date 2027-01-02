// Package bootstrap composes concrete adapters for the command entry point.
package bootstrap

import (
	"context"
	"os"

	"github.com/wahidyankf/rhino/internal/adapters/cli"
	"github.com/wahidyankf/rhino/internal/adapters/runtime"
	"github.com/wahidyankf/rhino/internal/application"
	repositoryfs "github.com/wahidyankf/rhino/internal/repository/adapters/outbound"
)

// Execute runs the composed production command boundary, carrying the
// process-boundary context to the gate-child launcher and the exit mapping.
func Execute(ctx context.Context, args []string) int {
	return cli.Application{
		Stdin:       os.Stdin,
		Stdout:      os.Stdout,
		Stderr:      os.Stderr,
		Launcher:    runtime.OSLauncher{Ctx: ctx},
		Environment: runtime.DiskEnvironmentStore{},
		Toolchains:  runtime.DiskToolchainRunner{},
		Adapters:    runtime.DiskAdapterStore{},
		Models:      runtime.DiskModelResolver{},
		Mutations:   runtime.DiskMutationRunner{},
		Vault:       runtime.BitwardenVault{Ctx: ctx},
		VaultFiles:  runtime.DiskVaultFileStore{},
		Repository:  workingDirectory,
	}.RunArgs(ctx, args)
}

// workingDirectory opens the repository at the process working directory.
//
//nolint:ireturn // It fills the Repository slot, whose type returns the Tree port.
func workingDirectory() (application.Tree, error) {
	return runtime.AtCurrentDirectory(repositoryfs.LocalFiles{})
}
