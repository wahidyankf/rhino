// This file owns execution dispatch.

package application

import (
	"fmt"
	"slices"
	"sort"
	"strings"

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

// repoConfigValidate checks the configuration file itself.
func repoConfigValidate(document *config.Document, _ Tree, format Format) Outcome {
	if err := checkQualityGatesDeclaration(document); err != nil {
		return reportRefused(validatorRepoConfig, format, err.Error())
	}
	if _, _, _, err := document.LocalContextFiles(); err != nil {
		return reportRefused(validatorRepoConfig, format, err.Error())
	}
	if _, _, _, err := document.HarnessLocalFiles(); err != nil {
		return reportRefused(validatorRepoConfig, format, err.Error())
	}
	report := NewReport(validatorRepoConfig, "configuration file")
	report.Inspected = 1
	return report.Render(format)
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

func gateList(document *config.Document, format Format) Outcome {
	if !document.HasGates() {
		return undeclaredPolicy("gate-list", "configuration file", "gates section", format)
	}
	if format == JSON {
		var surfaces []string
		for _, surface := range Surfaces() {
			ids := document.GateIDsOn(surface)
			quoted := make([]string, 0, len(ids))
			for _, id := range ids {
				quoted = append(quoted, domain.Quote(id))
			}
			surfaces = append(surfaces, fmt.Sprintf("{\"surface\":%s,\"gates\":[%s]}",
				domain.Quote(surface), strings.Join(quoted, ",")))
		}
		return Clean(fmt.Sprintf("{\"schemaVersion\":1,\"command\":[\"gate\",\"list\"],\"result\":\"clean\",\"surfaces\":[%s]}\n",
			strings.Join(surfaces, ",")))
	}
	var out strings.Builder
	for _, surface := range Surfaces() {
		ids := document.GateIDsOn(surface)
		listed := "no gates"
		if len(ids) > 0 {
			listed = strings.Join(ids, ", ")
		}
		out.WriteString("[gate] " + surface + ": " + listed + "\n")
	}
	return Clean(out.String())
}

func gateValidate(document *config.Document, format Format) Outcome {
	if !document.HasGates() {
		return undeclaredPolicy("gate-validate", "configuration file", "gates section", format)
	}
	if format == JSON {
		return Clean("{\"schemaVersion\":1,\"command\":[\"gate\",\"validate\"],\"result\":\"clean\"}\n")
	}
	return Clean("[gate] lifecycle configuration is valid\n")
}

func gateRun(document *config.Document, invocation *Invocation, tree Tree, stdin *string, launcher Launcher, mutations MutationRunner) Outcome {
	if !document.HasGates() {
		report := NewReport(commandGate, "configuration file")
		report.Refusal = new("gates section is not declared, and RHINO holds no default for it")
		report.RefusalCode = domain.ConfigUndeclared
		return report.Render(invocation.Format)
	}
	surface := ""
	if invocation.Surface != nil {
		surface = *invocation.Surface
	}
	if !slices.Contains(Surfaces(), surface) {
		code := domain.ArgsIncomplete
		if invocation.Surface != nil {
			code = domain.ArgsUnrecognized
		}
		return RefuseWith(invocation.Format, code,
			"`--surface` must name one of "+strings.Join(Surfaces(), ", "))
	}
	selected, unnamed := narrowGates(document.GatesOn(surface), surface, invocation.Entries)
	if unnamed != "" {
		return gateRefused(invocation.Format, domain.ConfigUndeclared, unnamed)
	}
	session := &gateSession{
		invocation: invocation, tree: tree, stdin: stdin, launcher: launcher, mutations: mutations,
		surface: surface, report: strings.Builder{}, completed: nil, changed: nil,
	}
	for _, gate := range selected {
		if stop := session.run(gate); stop != nil {
			return *stop
		}
	}
	if invocation.Format == JSON {
		return Outcome{ExitCode: 0, Stdout: gateRunDocument("clean", 0, surface, session.completed, session.changed)}
	}
	return Clean(session.report.String())
}

// gateSession runs a surface's selected gates in order, and gathers their
// progress lines and what they completed and changed.
type gateSession struct {
	invocation *Invocation
	tree       Tree
	stdin      *string
	launcher   Launcher
	mutations  MutationRunner
	surface    string
	report     strings.Builder
	completed  []string
	changed    []string
}

// pass records that a gate passed.
func (session *gateSession) pass(gateID string) {
	session.report.WriteString("[gate] " + gateID + " passed\n")
	session.completed = append(session.completed, gateID)
}

// failed ends the run on a gate that reported a finding.
func (session *gateSession) failed(gateID string, changes []string) *Outcome {
	session.report.WriteString("[gate] " + gateID + " failed\n")
	return new(gateOutcome(session.invocation.Format, 1, session.surface, session.completed, changes, session.report.String(),
		"[gate] "+gateID+" reported a finding at "+session.surface+"\n"))
}

// couldNotRun ends the run on a gate whose child could not run.
func (session *gateSession) couldNotRun(gateID string, status int, code domain.ErrorCode, message string) *Outcome {
	session.report.WriteString("[gate] " + gateID + " could not run\n")
	return new(gateRefusal(session.invocation.Format, status, code, &session.report, "gate `"+gateID+"`: "+message))
}

// run runs one gate, and returns the outcome that ends the run, or nil to go
// on. Inputs resolve before the command is read: a deleted push range skips
// the gate, and anything unresolvable refuses before any child starts, the
// way the oracle orders it.
func (session *gateSession) run(gate config.Gate) *Outcome {
	format := session.invocation.Format
	binds := map[string]config.GateBinding(nil)
	if membership, ok := gate.RunOn[session.surface]; ok {
		binds = membership.Bind
	}
	resolved, refusal, skipped := resolveGateInputs(gate, binds, session.invocation, session.tree, session.stdin)
	if skipped {
		return nil
	}
	if refusal != nil {
		return new(gateRefused(format, refusal.code, "gate `"+gate.ID+"`: "+refusal.reason))
	}
	if gate.Executable == "" {
		return new(gateRefused(format, domain.GateUndeclared, "gate `"+gate.ID+"` declares no executable command"))
	}
	argv, environment, reason := projectGateCommand(gate.Executable, gate.Args, gate.Environment, resolved)
	if reason != "" {
		return new(gateRefused(format, domain.ConfigUnusable, "gate `"+gate.ID+"`: "+reason))
	}
	if gate.Kind == "mutation" {
		// A mutation never reaches the ordinary launcher: the mutation
		// boundary owns its snapshot and every write it makes.
		return session.mutate(gate, argv, environment, selectedGatePaths(binds, resolved))
	}
	return session.launch(gate.ID, argv, environment)
}

// mutate runs a mutation gate through the mutation boundary.
func (session *gateSession) mutate(gate config.Gate, argv []string, environment map[string]string, selectedPaths []string) *Outcome {
	if hasRegularFilesInput(gate) && len(selectedPaths) == 0 {
		session.pass(gate.ID)
		return nil
	}
	mutation := MutationLaunch{
		Argv:          argv,
		Directory:     session.tree.Root(),
		Environment:   environment,
		SelectedPaths: selectedPaths,
		Surface:       session.surface,
		Revision:      "",
	}
	if session.invocation.Head != nil {
		mutation.Revision = *session.invocation.Head
	}
	mutated, mutateErr := session.applyMutation(mutation)
	if mutateErr != nil {
		return session.couldNotRun(gate.ID, ExitRefused, domain.GateChildRefused, mutateErr.Error())
	}
	for _, path := range mutated.Changes {
		session.report.WriteString("[gate] " + gate.ID + " changed " + path + "\n")
	}
	for _, path := range mutated.Divergences {
		session.report.WriteString("[gate] " + gate.ID + " preserved unstaged " + path + "\n")
	}
	if mutated.Code != 0 {
		return session.failed(gate.ID, mutated.Changes)
	}
	session.changed = append(session.changed, mutated.Changes...)
	session.pass(gate.ID)
	return nil
}

// applyMutation runs a mutation the way its surface allows: applied to the
// index before a commit, verified clean on a pull request.
func (session *gateSession) applyMutation(mutation MutationLaunch) (MutationOutcome, error) {
	switch session.surface {
	case config.SurfacePreCommit:
		return session.mutations.ApplyIndex(mutation)
	case config.SurfacePullRequest:
		return session.mutations.VerifyClean(mutation)
	}
	return MutationOutcome{}, errAGroupedMutationMayRun
}

// launch runs an ordinary gate's child.
func (session *gateSession) launch(gateID string, argv []string, environment map[string]string) *Outcome {
	if session.launcher == nil {
		return new(gateRefusal(session.invocation.Format, ExitRefused, domain.GateChildRefused, &session.report,
			"gate `"+gateID+"`: process dispatch is not wired in this invocation"))
	}
	launched := session.launcher.Launch(GateLaunch{
		Argv:        argv,
		Directory:   session.tree.Root(),
		Surface:     session.surface,
		Stdin:       session.stdin,
		Environment: environment,
	})
	switch {
	case launched.NotFound:
		return session.couldNotRun(gateID, ExitNotFound, domain.GateChildNotFound, "executable was not found")
	case launched.NotExecutable:
		return session.couldNotRun(gateID, ExitNotExecutable, domain.GateChildNotExecutable, "executable could not be executed")
	case launched.Refused != "":
		return session.couldNotRun(gateID, ExitRefused, domain.GateChildRefused, launched.Refused)
	case launched.Code != 0:
		return session.failed(gateID, nil)
	}
	session.pass(gateID)
	return nil
}

// narrowGates keeps the gates that `--entry` names, in declaration order. With no
// name it keeps every gate on the surface. A name the surface does not declare
// is refused and never skipped, so a run cannot pass over a gate it was asked to
// run; the second result is that refusal, or empty.
func narrowGates(gates []config.Gate, surface string, entries []string) ([]config.Gate, string) {
	if len(entries) == 0 {
		return gates, ""
	}
	named := map[string]bool{}
	for _, entry := range entries {
		named[entry] = false
	}
	var kept []config.Gate
	for _, gate := range gates {
		if _, ok := named[gate.ID]; ok {
			named[gate.ID] = true
			kept = append(kept, gate)
		}
	}
	for _, entry := range entries {
		if !named[entry] {
			return nil, "`--entry " + entry + "` names no gate declared on surface `" + surface + "`"
		}
	}
	return kept, ""
}

// gateRunDocument renders the `gate run` document the JSON reference
// describes: the result, the summary counts (gates passed, paths changed, and
// findings), the changed paths, and the gate IDs that passed. The surface and
// completed keys predate the documented shape and stay for compatibility, so
// the document is a superset of the earlier one rather than a replacement.
func gateRunDocument(result string, code int, surface string, completed, changes []string) string {
	findings := 0
	if code == 1 {
		findings = 1
	}
	return fmt.Sprintf(
		"{\"changes\":%s,\"command\":[\"gate\",\"run\"],\"completed\":%s,\"findings\":[],\"metadata\":{\"gates\":%s},\"result\":%s,\"schemaVersion\":1,\"summary\":{\"changed\":%d,\"findings\":%d,\"scanned\":%d},\"surface\":%s}\n",
		quotedArray(changes), quotedArray(completed), quotedArray(completed), domain.Quote(result),
		len(changes), findings, len(completed), domain.Quote(surface))
}

// selectedGatePaths is the sorted, de-duplicated union of the file paths a
// mutation's Git-index and explicit-range bindings selected. Nothing else
// widens the write set a mutator may touch.
func selectedGatePaths(binds map[string]config.GateBinding, resolved map[string]gateResolvedInput) []string {
	union := map[string]bool{}
	for name, binding := range binds {
		if binding.Source != config.SourceGitIndex && binding.Source != config.SourceExplicitRange {
			continue
		}
		input, ok := resolved[name]
		if !ok || input.kind != config.InputFiles {
			continue
		}
		for _, path := range input.files {
			union[path] = true
		}
	}
	paths := make([]string, 0, len(union))
	for path := range union {
		paths = append(paths, path)
	}
	sort.Strings(paths)
	return paths
}

// hasRegularFilesInput reports whether a gate declares a regular-files input,
// the one shape whose empty selection passes without starting its mutator.
func hasRegularFilesInput(gate config.Gate) bool {
	for _, input := range gate.Inputs {
		if input.Kind == config.InputRegularFiles {
			return true
		}
	}
	return false
}

// quotedArray renders a JSON array of strings, empty as `[]`.
func quotedArray(values []string) string {
	quoted := make([]string, 0, len(values))
	for _, value := range values {
		quoted = append(quoted, domain.Quote(value))
	}
	return "[" + strings.Join(quoted, ",") + "]"
}

func gateOutcome(format Format, code int, surface string, completed, changes []string, report, stderr string) Outcome {
	if format == JSON {
		return Outcome{
			ExitCode: code, Stdout: gateRunDocument("findings", code, surface, completed, changes),
			Stderr: strings.TrimRight(stderr, "\n") + "\n",
		}
	}
	return Outcome{ExitCode: code, Stdout: report, Stderr: stderr}
}

// gateRefused renders a refusal that never reached a verdict: stdout stays
// empty, so a caller parsing the result never mistakes progress for a
// verdict. Used for resolve, command, and projection refusals, which drop
// the accumulated progress the way the oracle does.
func gateRefused(format Format, code domain.ErrorCode, message string) Outcome {
	return Outcome{ExitCode: ExitRefused, Stderr: domain.Body(format, code, message)}
}

// gateRefusal renders a run that reached a child but never reached a
// verdict. In text mode the completed progress travels on stderr ahead of
// the diagnostic, so stdout still carries no verdict; in JSON mode a caller
// parsing stderr wants one document, not prose before it.
func gateRefusal(format Format, status int, code domain.ErrorCode, progress *strings.Builder, message string) Outcome {
	if format == JSON {
		return Outcome{ExitCode: status, Stderr: domain.Body(format, code, message)}
	}
	return Outcome{ExitCode: status, Stderr: progress.String() + domain.Body(format, code, message)}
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
