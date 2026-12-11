package application

import "runtime"

// The convenience entry points below are for tests only: each fills the
// boundaries it does not name with nil, and runs on the platform of the host
// that runs the suite. Production runs through ExecuteWithVault, which the CLI
// adapter calls with every boundary and the host platform.

// Execute runs one invocation against a tree.
func Execute(tree Tree, args []string, stdin *string) Outcome {
	return ExecuteWithLauncher(tree, args, stdin, nil)
}

// ExecuteWithLauncher runs one invocation with an explicit child launcher.
func ExecuteWithLauncher(tree Tree, args []string, stdin *string, launcher Launcher) Outcome {
	return ExecuteWithStores(tree, args, stdin, launcher, nil)
}

// ExecuteWithStores runs one invocation with an explicit child launcher and
// environment write boundary. Validators and dry-run planners never reach the
// store; only init, backup, and restore hold it.
func ExecuteWithStores(tree Tree, args []string, stdin *string, launcher Launcher, store EnvironmentStore) Outcome {
	return ExecuteWithToolchains(tree, args, stdin, launcher, store, nil)
}

// ExecuteWithToolchains runs one invocation with an explicit child launcher,
// environment write boundary, and toolchain process boundary. Validators and
// dry-run planners never reach the runner; only toolchain validate and
// applied provision hold it.
func ExecuteWithToolchains(tree Tree, args []string, stdin *string, launcher Launcher, store EnvironmentStore, runner ToolchainRunner) Outcome {
	return ExecuteWithHarness(tree, args, stdin, launcher, store, runner, nil, nil)
}

// ExecuteWithHarness runs one invocation with an explicit child launcher,
// environment write boundary, toolchain process boundary, canonical-adapter
// write boundary, and model-resolution process boundary. Validators and
// dry-run planners never reach the adapter or model boundaries; only
// adapter generation holds them.
func ExecuteWithHarness(tree Tree, args []string, stdin *string, launcher Launcher, store EnvironmentStore, runner ToolchainRunner, adapters AdapterStore, models ModelResolver) Outcome {
	return ExecuteWithMutations(tree, args, stdin, launcher, store, runner, adapters, models, nil)
}

// ExecuteWithMutations runs one invocation with every process and write
// boundary the entry point supplies, including the mutation runner only gate
// dispatch reaches. A nil mutation runner fails every mutation closed.
func ExecuteWithMutations(tree Tree, args []string, stdin *string, launcher Launcher, store EnvironmentStore, runner ToolchainRunner, adapters AdapterStore, models ModelResolver, mutations MutationRunner) Outcome {
	return ExecuteWithVault(tree, args, stdin, launcher, store, runner, adapters, models, mutations, VaultPorts{}, runtime.GOOS)
}
