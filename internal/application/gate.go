// The gate use cases: listing the declared gates, checking their declaration,
// and running the gates one surface selects.

package application

import (
	"slices"
	"sort"
	"strings"

	"github.com/wahidyankf/rhino/internal/application/config"
	repository "github.com/wahidyankf/rhino/internal/repository/domain"
)

// gateRefusal is why a gate command reached no verdict. A run that had already
// started a child carries the progress it made until then.
type gateRefusal struct {
	code     repository.ErrorCode
	message  string
	progress []gateEvent
}

// gateRefused is a refusal that carries no progress.
func gateRefused(code repository.ErrorCode, message string) *gateRefusal {
	return &gateRefusal{code: code, message: message}
}

// gatesUndeclared refuses a command for a configuration that declares no gates.
func gatesUndeclared(category string) *gateRefusal {
	return gateRefused(repository.ConfigUndeclared,
		"["+category+"] gates section is not declared, and RHINO holds no default for it")
}

// gateSurface is one lifecycle surface and the gates declared on it.
type gateSurface struct {
	name  string
	gates []string
}

// listGates lists every lifecycle surface with its gates, in the closed order.
func listGates(document *config.Document) ([]gateSurface, *gateRefusal) {
	if !document.HasGates() {
		return nil, gatesUndeclared("gate-list")
	}
	var surfaces []gateSurface
	for _, surface := range Surfaces() {
		surfaces = append(surfaces, gateSurface{name: surface, gates: document.GateIDsOn(surface)})
	}
	return surfaces, nil
}

// checkGates refuses a configuration that declares no gates. Reading the
// configuration already checked every declaration it does hold.
func checkGates(document *config.Document) *gateRefusal {
	if !document.HasGates() {
		return gatesUndeclared("gate-validate")
	}
	return nil
}

// gateRequest is what one gate run was asked to do.
type gateRequest struct {
	surface          *string
	entries          []string
	base             *string
	head             *string
	messageFile      *string
	pushUpdatesStdin bool
}

// gateEventKind is what happened to one gate during a run.
type gateEventKind int

const (
	gatePassed gateEventKind = iota
	gateFailed
	gateCouldNotRun
	gateChanged
	gatePreserved
)

// gateEvent is one step of a gate run. A changed or preserved path event names
// its path.
type gateEvent struct {
	kind gateEventKind
	gate string
	path string
}

// gateRunResult is a run that reached a verdict. failed names the gate that
// reported a finding, and is empty for a clean run; changed then holds that
// gate's changes, and otherwise every change the run made.
type gateRunResult struct {
	surface   string
	events    []gateEvent
	completed []string
	changed   []string
	failed    string
}

// runGates runs the gates the surface selects, in declaration order, and stops
// at the first one that fails or cannot run.
func runGates(document *config.Document, request *gateRequest, tree Tree, stdin *string, launcher Launcher, mutations MutationRunner) (gateRunResult, *gateRefusal) {
	if !document.HasGates() {
		return gateRunResult{}, gatesUndeclared(commandGate)
	}
	surface := ""
	if request.surface != nil {
		surface = *request.surface
	}
	if !slices.Contains(Surfaces(), surface) {
		code := repository.ArgsIncomplete
		if request.surface != nil {
			code = repository.ArgsUnrecognized
		}
		return gateRunResult{}, gateRefused(code,
			"`--surface` must name one of "+strings.Join(Surfaces(), ", "))
	}
	selected, unnamed := narrowGates(document.GatesOn(surface), surface, request.entries)
	if unnamed != "" {
		return gateRunResult{}, gateRefused(repository.ConfigUndeclared, unnamed)
	}
	session := &gateSession{
		request: request, tree: tree, stdin: stdin, launcher: launcher, mutations: mutations,
		result: gateRunResult{surface: surface},
	}
	for _, gate := range selected {
		if refused := session.run(gate); refused != nil {
			return gateRunResult{}, refused
		}
		if session.result.failed != "" {
			break
		}
	}
	return session.result, nil
}

// gateSession runs a surface's selected gates in order, and gathers what they
// did.
type gateSession struct {
	request   *gateRequest
	tree      Tree
	stdin     *string
	launcher  Launcher
	mutations MutationRunner
	result    gateRunResult
}

// record notes one step of the run.
func (session *gateSession) record(kind gateEventKind, gateID, path string) {
	session.result.events = append(session.result.events, gateEvent{kind: kind, gate: gateID, path: path})
}

// pass records that a gate passed.
func (session *gateSession) pass(gateID string) {
	session.record(gatePassed, gateID, "")
	session.result.completed = append(session.result.completed, gateID)
}

// failed ends the run on a gate that reported a finding.
func (session *gateSession) failed(gateID string, changes []string) {
	session.record(gateFailed, gateID, "")
	session.result.failed = gateID
	session.result.changed = changes
}

// couldNotRun ends the run on a gate whose child could not run.
func (session *gateSession) couldNotRun(gateID string, code repository.ErrorCode, message string) *gateRefusal {
	session.record(gateCouldNotRun, gateID, "")
	return session.interrupted(code, "gate `"+gateID+"`: "+message)
}

// interrupted refuses the run and keeps the progress it made.
func (session *gateSession) interrupted(code repository.ErrorCode, message string) *gateRefusal {
	return &gateRefusal{code: code, message: message, progress: session.result.events}
}

// run runs one gate, and returns the refusal that ends the run, or nil to go
// on. Inputs resolve before the command is read: a deleted push range skips
// the gate, and anything unresolvable refuses before any child starts, the
// way the oracle orders it. Those refusals drop the progress made.
func (session *gateSession) run(gate config.Gate) *gateRefusal {
	binds := map[string]config.GateBinding(nil)
	if membership, ok := gate.RunOn[session.result.surface]; ok {
		binds = membership.Bind
	}
	resolved, refusal, skipped := resolveGateInputs(gate, binds, session.request, session.tree, session.stdin)
	if skipped {
		return nil
	}
	if refusal != nil {
		return gateRefused(refusal.code, "gate `"+gate.ID+"`: "+refusal.reason)
	}
	if gate.Executable == "" {
		return gateRefused(repository.GateUndeclared, "gate `"+gate.ID+"` declares no executable command")
	}
	argv, environment, reason := projectGateCommand(gate.Executable, gate.Args, gate.Environment, resolved)
	if reason != "" {
		return gateRefused(repository.ConfigUnusable, "gate `"+gate.ID+"`: "+reason)
	}
	if gate.Kind == "mutation" {
		// A mutation never reaches the ordinary launcher: the mutation
		// boundary owns its snapshot and every write it makes.
		return session.mutate(gate, argv, environment, selectedGatePaths(binds, resolved))
	}
	return session.launch(gate.ID, argv, environment)
}

// mutate runs a mutation gate through the mutation boundary.
func (session *gateSession) mutate(gate config.Gate, argv []string, environment map[string]string, selectedPaths []string) *gateRefusal {
	if hasRegularFilesInput(gate) && len(selectedPaths) == 0 {
		session.pass(gate.ID)
		return nil
	}
	mutation := MutationLaunch{
		Argv:          argv,
		Directory:     session.tree.Root(),
		Environment:   environment,
		SelectedPaths: selectedPaths,
		Surface:       session.result.surface,
		Revision:      "",
	}
	if session.request.head != nil {
		mutation.Revision = *session.request.head
	}
	mutated, mutateErr := session.applyMutation(mutation)
	if mutateErr != nil {
		return session.couldNotRun(gate.ID, repository.GateChildRefused, mutateErr.Error())
	}
	for _, path := range mutated.Changes {
		session.record(gateChanged, gate.ID, path)
	}
	for _, path := range mutated.Divergences {
		session.record(gatePreserved, gate.ID, path)
	}
	if mutated.Code != 0 {
		session.failed(gate.ID, mutated.Changes)
		return nil
	}
	session.result.changed = append(session.result.changed, mutated.Changes...)
	session.pass(gate.ID)
	return nil
}

// applyMutation runs a mutation the way its surface allows: applied to the
// index before a commit, verified clean on a pull request.
func (session *gateSession) applyMutation(mutation MutationLaunch) (MutationOutcome, error) {
	switch session.result.surface {
	case config.SurfacePreCommit:
		return session.mutations.ApplyIndex(mutation)
	case config.SurfacePullRequest:
		return session.mutations.VerifyClean(mutation)
	}
	return MutationOutcome{}, errAGroupedMutationMayRun
}

// launch runs an ordinary gate's child.
func (session *gateSession) launch(gateID string, argv []string, environment map[string]string) *gateRefusal {
	if session.launcher == nil {
		return session.interrupted(repository.GateChildRefused,
			"gate `"+gateID+"`: process dispatch is not wired in this invocation")
	}
	launched := session.launcher.Launch(GateLaunch{
		Argv:        argv,
		Directory:   session.tree.Root(),
		Surface:     session.result.surface,
		Stdin:       session.stdin,
		Environment: environment,
	})
	switch {
	case launched.NotFound:
		return session.couldNotRun(gateID, repository.GateChildNotFound, "executable was not found")
	case launched.NotExecutable:
		return session.couldNotRun(gateID, repository.GateChildNotExecutable, "executable could not be executed")
	case launched.Refused != "":
		return session.couldNotRun(gateID, repository.GateChildRefused, launched.Refused)
	case launched.Code != 0:
		session.failed(gateID, nil)
		return nil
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
