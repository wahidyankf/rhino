// This file owns execution dispatch.

package application

import (
	"fmt"

	"github.com/wahidyankf/rhino/internal/application/config"
	"github.com/wahidyankf/rhino/internal/domain"
)

// Version identity, stamped at release time via ldflags.
//
//nolint:gochecknoglobals // The release build stamps these with -ldflags -X, which needs package variables.
var (
	Version = "v0.0.0-dev"
	Commit  = "0000000000000000000000000000000000000000"
)

// ReadError is why one file could not be read, declared at this consumer.
// Kind is one of missing, unreadable, not-text, or escapes.
type ReadError struct {
	Kind   string
	Reason string
}

func (e *ReadError) Error() string { return e.Reason }

// Tree is the read-only repository this boundary needs. Disk and memory
// trees both satisfy it implicitly. Existence and link awareness live here,
// at the consuming layer, so a validator that resolves targets never reaches
// past this port into a filesystem adapter.
type Tree interface {
	Root() string
	Files() []string
	Read(path string) (string, *ReadError)
	RootedAt(path string) (Tree, error)
	// Children lists the direct children of a directory as repository-relative
	// paths: the files directly inside it and the subdirectories holding a
	// file at any depth. A subdirectory holding no file is not a child.
	Children(directory string) []string
	// IsDirectory reports whether path names a directory the tree holds, in
	// the file-list sense above: a directory holding no file answers false.
	IsDirectory(path string) bool
	// Exists reports whether path names a file or a directory the tree holds.
	Exists(path string) bool
	// PassesThroughLink reports whether reaching path crosses a filesystem
	// link at any component, the last included. A path behind a link is
	// outside what the repository holds, never missing from it.
	PassesThroughLink(path string) bool
	// Links lists every filesystem link the tree holds, with where its target
	// lies. A surface glob reads this list to decide what it reaches; nothing
	// else follows a link.
	Links() []TreeLink
}

// The three places a link's target can lie.
const (
	LinkWithin     = "within"
	LinkOutside    = "outside"
	LinkUnresolved = "unresolved"
)

// TreeLink is one filesystem link. Target is repository-relative and set only
// when Kind is LinkWithin: an outside target is never named, and an unresolved
// one leads nowhere.
type TreeLink struct {
	Path   string
	Target string
	Kind   string
}

// GateLaunch is what one gate child is asked to do: the declared vector,
// the repository root it runs in, the surface that selected it, the update
// records a push surface hands its children, and the projected
// environment. It mirrors the oracle's Launch: surface, stdin, and
// environment travel with the vector instead of being inherited by
// accident.
type GateLaunch struct {
	Argv        []string
	Directory   string
	Surface     string
	Stdin       *string
	Environment map[string]string
}

// Launcher starts one declared gate child. The process entry point supplies
// the operating-system launcher; tests supply a recorder.
type Launcher interface {
	Launch(launch GateLaunch) Launched
}

// Launched is what one child run produced.
type Launched struct {
	Code          int
	NotFound      bool
	NotExecutable bool
	Refused       string
}

// ExecuteWithVault runs one invocation with every process and write boundary
// the entry point supplies: the child launcher, the environment store, the
// toolchain runner, the adapter and model boundaries, the mutation runner only
// gate dispatch reaches, and the vault ports only env pull, push, and diff
// reach. Nil ports fail those commands closed before any write. platform is
// the host's Go GOOS value; the caller that knows the host supplies it, so
// this package reads no host fact.
func ExecuteWithVault(tree Tree, args []string, stdin *string, launcher Launcher, store EnvironmentStore, runner ToolchainRunner, adapters AdapterStore, models ModelResolver, mutations MutationRunner, vault VaultPorts, platform string) Outcome {
	if mutations == nil {
		mutations = closedMutations{}
	}
	parsed, refusal := Parse(args)
	if refusal != nil {
		return Refused(domain.Body(refusal.Format, refusal.Code, refusal.Message))
	}
	if parsed.Help != nil {
		return Clean(parsed.Help.Text)
	}
	invocation := parsed.Run

	current := tree
	if invocation.Root != nil {
		rerooted, err := tree.RootedAt(*invocation.Root)
		if err != nil {
			return RefuseWith(invocation.Format, domain.RepositoryUnusable, err.Error())
		}
		current = rerooted
	}

	if invocation.Category == commandVersion {
		return version(invocation.Format)
	}

	document, unusable := readConfiguration(current, invocation)
	if unusable != nil {
		return *unusable
	}
	if validate, found := policyRoutes()[invocation.Category]; found {
		return validate(document, current, invocation.Format)
	}
	command := &routedCommand{
		document: document, tree: current, invocation: invocation, stdin: stdin, launcher: launcher,
		store: store, runner: runner, adapters: adapters, models: models, mutations: mutations,
		vault: vault, platform: platform,
	}
	route, found := commandRoutes()[invocation.Category]
	if !found {
		// Parse takes every category from its leaf table, and each of those
		// is routed, so an unrouted category is a broken invariant.
		panic("unrouted command category `" + invocation.Category + "`")
	}
	return route(command)
}

// readConfiguration reads and parses the repository's configuration file;
// RHINO holds no defaults, so a missing one refuses.
func readConfiguration(tree Tree, invocation *Invocation) (*config.Document, *Outcome) {
	text, readErr := tree.Read(config.Path)
	if readErr != nil {
		var reason string
		switch readErr.Kind {
		case ReadMissing:
			reason = config.Path + ": no configuration file at line 1: RHINO holds no defaults, so every value it enforces has to be declared here"
		case ReadNotText:
			reason = config.Path + ": holds no text"
		default:
			reason = config.Path + ": cannot be read at line 1: " + readErr.Reason
		}
		return nil, new(reportRefused(invocation.Category, invocation.Format, reason))
	}
	document, err := config.Parse(text)
	if err != nil {
		return nil, new(reportRefused(invocation.Category, invocation.Format, err.Error()))
	}
	return document, nil
}

// policyRoutes maps each command that reads only the configuration and the
// tree to the function that runs it.
func policyRoutes() map[string]func(*config.Document, Tree, Format) Outcome {
	return map[string]func(*config.Document, Tree, Format) Outcome{
		validatorRepoConfig:         repoConfigValidate,
		"gate-wiring":               gateWiringValidate,
		validatorEmoji:              emojiValidate,
		validatorLicense:            licenseValidate,
		validatorNaming:             namingValidate,
		validatorFrontmatter:        frontmatterValidate,
		validatorHeadingHierarchy:   headingValidate,
		validatorInternalLink:       internalLinkValidate,
		validatorMetadata:           metadataValidate,
		validatorReadmeIndex:        readmeValidate,
		validatorVendor:             vendorValidate,
		validatorLayers:             layersValidate,
		validatorTraceability:       traceabilityValidate,
		validatorQualityGates:       qualityGatesValidate,
		validatorWordBudget:         wordBudgetValidate,
		"environment-validate":      environmentValidate,
		"harness-adapters-validate": harnessValidate,
	}
}

// routedCommand carries everything a command beyond the plain policy
// validators may use.
type routedCommand struct {
	document   *config.Document
	tree       Tree
	invocation *Invocation
	stdin      *string
	launcher   Launcher
	store      EnvironmentStore
	runner     ToolchainRunner
	adapters   AdapterStore
	models     ModelResolver
	mutations  MutationRunner
	vault      VaultPorts
	platform   string
}

// commandRoutes maps every other command to the function that runs it.
func commandRoutes() map[string]func(*routedCommand) Outcome {
	transfer := func(c *routedCommand) Outcome { return environmentTransfer(c.document, c.tree, c.vault, c.invocation) }
	return map[string]func(*routedCommand) Outcome{
		"gate-list":     func(c *routedCommand) Outcome { return gateList(c.document, c.invocation.Format) },
		"gate-validate": func(c *routedCommand) Outcome { return gateValidate(c.document, c.invocation.Format) },
		"behaviour-coverage": func(c *routedCommand) Outcome {
			return behaviourCoverageValidate(c.document, c.tree, c.invocation.Rules, c.invocation.Format)
		},
		commandGate: func(c *routedCommand) Outcome {
			return gateRun(c.document, c.invocation, c.tree, c.stdin, c.launcher, c.mutations)
		},
		validatorMermaid: func(c *routedCommand) Outcome {
			return mermaidValidate(c.document, c.tree, c.invocation.Files, c.stdin, c.invocation.Format)
		},
		validatorDirectoryMap: func(c *routedCommand) Outcome {
			return directoryMapValidate(c.document, c.tree, c.invocation.Format, c.invocation.Directory)
		},
		"environment-backup": func(c *routedCommand) Outcome {
			return environmentBackup(c.document, c.tree, c.store, c.invocation.BackupDirectory, c.invocation.Format)
		},
		"environment-init": func(c *routedCommand) Outcome {
			return environmentInit(c.document, c.tree, c.store, c.invocation.Apply, c.invocation.Format)
		},
		"environment-restore": func(c *routedCommand) Outcome {
			return environmentRestore(c.document, c.tree, c.store, c.invocation.BackupDirectory, c.invocation.Force, c.invocation.Format)
		},
		"environment-pull": transfer,
		"environment-push": transfer,
		"environment-diff": transfer,
		"toolchain-validate": func(c *routedCommand) Outcome {
			return toolchainValidate(c.document, c.runner, c.invocation.Format)
		},
		"toolchain-provision": func(c *routedCommand) Outcome {
			return provisionToolchains(c.document, c.runner, c.platform, c.invocation.Apply, c.invocation.Format)
		},
		"harness-adapters-generate": func(c *routedCommand) Outcome {
			return harnessGenerate(c.document, c.tree, c.adapters, c.models, c.invocation.LocalOnly, c.invocation.Format)
		},
		commandContextList: func(c *routedCommand) Outcome {
			return contextList(c.document, c.tree, c.invocation.Example, c.invocation.Format)
		},
	}
}

// Surfaces returns the closed lifecycle surface set.
func Surfaces() []string {
	return []string{config.SurfacePreCommit, config.SurfaceCommitMsg, config.SurfacePrePush, config.SurfacePullRequest, config.SurfaceMain, config.SurfaceScheduled, config.SurfaceManual}
}

func version(format Format) Outcome {
	if format == JSON {
		return Clean(fmt.Sprintf("{\"schemaVersion\":1,\"version\":%s,\"commit\":%s}\n",
			domain.Quote(Version), domain.Quote(Commit)))
	}
	return Clean(Version + "\n")
}

func reportRefused(category string, format Format, reason string) Outcome {
	report := Refuse(category, reason)
	return report.Render(format)
}
