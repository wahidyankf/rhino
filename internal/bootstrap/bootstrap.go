// Package bootstrap composes concrete adapters for the command entry point.
package bootstrap

import (
	"context"
	"os"
	"runtime"

	"github.com/wahidyankf/rhino/internal/adapters/cli"
	runtimeadapter "github.com/wahidyankf/rhino/internal/adapters/runtime"
	"github.com/wahidyankf/rhino/internal/application"
	platformcli "github.com/wahidyankf/rhino/internal/platform/cli"
	repositoryfs "github.com/wahidyankf/rhino/internal/repository/adapters/outbound"
)

// Execute runs the composed production command boundary, carrying the
// process-boundary context to the gate-child launcher and the exit mapping.
func Execute(ctx context.Context, args []string) int {
	return platformcli.Application{
		Stdin:      os.Stdin,
		Stdout:     os.Stdout,
		Stderr:     os.Stderr,
		Repository: workingDirectory,
		Routes:     routes(ctx),
	}.RunArgs(ctx, args)
}

// routes wires every command to the adapters of the host.
func routes(ctx context.Context) platformcli.Routes {
	return cli.Routes(cli.Ports{
		Launcher:    runtimeadapter.OSLauncher{Ctx: ctx},
		Environment: runtimeadapter.DiskEnvironmentStore{},
		Toolchains:  runtimeadapter.DiskToolchainRunner{},
		Adapters:    runtimeadapter.DiskAdapterStore{},
		Models:      runtimeadapter.DiskModelResolver{},
		Mutations:   runtimeadapter.DiskMutationRunner{},
		Vault:       runtimeadapter.BitwardenVault{Ctx: ctx},
		VaultFiles:  runtimeadapter.DiskVaultFileStore{},
		Platform:    runtime.GOOS,
		Version:     application.Version,
		Commit:      application.Commit,
	})
}

// workingDirectory opens the repository at the process working directory.
//
//nolint:ireturn // It fills the Repository slot, whose type returns the Tree port.
func workingDirectory() (application.Tree, error) {
	return runtimeadapter.AtCurrentDirectory(repositoryfs.LocalFiles{})
}
