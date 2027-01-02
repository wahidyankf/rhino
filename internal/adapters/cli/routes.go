package cli

import (
	"github.com/wahidyankf/rhino/internal/application"
	"github.com/wahidyankf/rhino/internal/application/config"
	platformcli "github.com/wahidyankf/rhino/internal/platform/cli"
	repositoryapp "github.com/wahidyankf/rhino/internal/repository/application"
	repository "github.com/wahidyankf/rhino/internal/repository/domain"
)

// Ports are the boundaries the routes of the commands run with. A nil port fails
// the commands that reach it closed, never the reads.
type Ports struct {
	// Launcher starts declared gate children; nil refuses dispatch honestly.
	Launcher application.Launcher
	// Environment holds the write boundary only init, backup, and restore reach.
	Environment application.EnvironmentStore
	// Toolchains holds the process boundary only toolchain validate and applied
	// provision reach.
	Toolchains application.ToolchainRunner
	// Adapters holds the write boundary only adapter generation reaches.
	Adapters application.AdapterStore
	// Models holds the process boundary only adapter generation reaches; nil
	// resolves through fallbacks with warnings.
	Models application.ModelResolver
	// Mutations holds the process and write boundary only gate dispatch of a
	// `type: mutation` gate reaches.
	Mutations application.MutationRunner
	// Vault holds the provider boundary only env pull, push, and diff reach.
	Vault application.SecretVault
	// VaultFiles holds the local write boundary only env pull reaches.
	VaultFiles application.VaultFileStore
	// Platform is the host's Go GOOS value, which selects provision vectors.
	Platform string
	// Version and Commit are the release identity of the build.
	Version, Commit string
}

// command is one invocation of a command that reads the configuration.
type command struct {
	platformcli.Request

	document *config.Document
}

// Routes is the route of every command, over the given ports.
func Routes(ports Ports) platformcli.Routes {
	routes := platformcli.Routes{repository.CommandVersion: platformcli.VersionRoute(ports.Version, ports.Commit)}
	for category, run := range policyRoutes() {
		routes[category] = configured(func(c command) platformcli.Outcome {
			return run(c.document, c.Tree, c.Invocation.Format)
		})
	}
	for category, run := range commandRoutes(ports) {
		routes[category] = configured(run)
	}
	return routes
}

// configured reads the repository's configuration before a command runs, and
// refuses the run when it is unusable.
func configured(run func(command) platformcli.Outcome) platformcli.Route {
	return func(request platformcli.Request) platformcli.Outcome {
		document, unusable := application.ReadConfiguration(request.Tree)
		if unusable != "" {
			return platformcli.Render(repository.Refuse(request.Invocation.Category, unusable), request.Invocation.Format)
		}
		return run(command{Request: request, document: document})
	}
}

// policyRoutes maps each command that reads only the configuration and the
// tree to the function that runs it.
func policyRoutes() map[string]func(*config.Document, repositoryapp.Tree, platformcli.Format) platformcli.Outcome {
	return map[string]func(*config.Document, repositoryapp.Tree, platformcli.Format) platformcli.Outcome{
		repository.ValidatorRepoConfig:       repoConfigValidate,
		"gate-wiring":                        gateWiringValidate,
		repository.ValidatorEmoji:            emojiValidate,
		repository.ValidatorLicense:          licenseValidate,
		repository.ValidatorNaming:           namingValidate,
		repository.ValidatorFrontmatter:      frontmatterValidate,
		repository.ValidatorHeadingHierarchy: headingValidate,
		repository.ValidatorInternalLink:     internalLinkValidate,
		repository.ValidatorMetadata:         metadataValidate,
		repository.ValidatorReadmeIndex:      readmeValidate,
		repository.ValidatorVendor:           vendorValidate,
		repository.ValidatorLayers:           layersValidate,
		repository.ValidatorTraceability:     traceabilityValidate,
		repository.ValidatorQualityGates:     qualityGatesValidate,
		repository.ValidatorWordBudget:       wordBudgetValidate,
		"environment-validate":               environmentValidate,
		"harness-adapters-validate":          harnessValidate,
	}
}

// commandRoutes maps every other command to the function that runs it.
func commandRoutes(ports Ports) map[string]func(command) platformcli.Outcome {
	transfer := func(c command) platformcli.Outcome {
		vault := application.VaultPorts{Vault: ports.Vault, Files: ports.VaultFiles}
		return environmentTransfer(c.document, c.Tree, vault, c.Invocation)
	}
	return map[string]func(command) platformcli.Outcome{
		"gate-list":     func(c command) platformcli.Outcome { return gateList(c.document, c.Invocation.Format) },
		"gate-validate": func(c command) platformcli.Outcome { return gateValidate(c.document, c.Invocation.Format) },
		"behaviour-coverage": func(c command) platformcli.Outcome {
			return behaviourCoverageValidate(c.document, c.Tree, c.Invocation.Rules, c.Invocation.Format)
		},
		repository.CommandGate: func(c command) platformcli.Outcome {
			return gateRun(c.document, c.Invocation, c.Tree, c.Stdin, ports.Launcher, ports.Mutations)
		},
		repository.ValidatorMermaid: func(c command) platformcli.Outcome {
			return mermaidValidate(c.document, c.Tree, c.Invocation.Files, c.Stdin, c.Invocation.Format)
		},
		repository.ValidatorDirectoryMap: func(c command) platformcli.Outcome {
			return directoryMapValidate(c.document, c.Tree, c.Invocation.Format, c.Invocation.Directory)
		},
		"environment-backup": func(c command) platformcli.Outcome {
			return environmentBackup(c.document, c.Tree, ports.Environment, c.Invocation.BackupDirectory, c.Invocation.Format)
		},
		"environment-init": func(c command) platformcli.Outcome {
			return environmentInit(c.document, c.Tree, ports.Environment, c.Invocation.Apply, c.Invocation.Format)
		},
		"environment-restore": func(c command) platformcli.Outcome {
			return environmentRestore(c.document, c.Tree, ports.Environment, c.Invocation.BackupDirectory, c.Invocation.Force, c.Invocation.Format)
		},
		"environment-pull": transfer,
		"environment-push": transfer,
		"environment-diff": transfer,
		"toolchain-validate": func(c command) platformcli.Outcome {
			return toolchainValidate(c.document, ports.Toolchains, c.Invocation.Format)
		},
		"toolchain-provision": func(c command) platformcli.Outcome {
			return provisionToolchains(c.document, ports.Toolchains, ports.Platform, c.Invocation.Apply, c.Invocation.Format)
		},
		"harness-adapters-generate": func(c command) platformcli.Outcome {
			return harnessGenerate(c.document, c.Tree, ports.Adapters, ports.Models, c.Invocation.LocalOnly, c.Invocation.Format)
		},
		repository.CommandContextList: func(c command) platformcli.Outcome {
			return contextList(c.document, c.Tree, c.Invocation.Example, c.Invocation.Format)
		},
	}
}
