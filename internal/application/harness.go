// Harness adapters: canonical discovery plus deterministic adapter projection.
//
// Canonical bodies are never copied into an adapter. Every generated body is
// a small, provenance-bearing route to one file in the root instruction or
// `.agents` tree. Profiles are configuration data, so this file has no
// consumer-specific branch.

package application

import (
	"sort"
	"strings"

	"github.com/wahidyankf/rhino/internal/application/config"
	"github.com/wahidyankf/rhino/internal/domain"
)

// Entry points. Validation reads the model each binding recorded and never
// starts the declared command; generation resolves through the one boundary
// that may start it.

func harnessValidate(document *config.Document, tree Tree, format Format) Outcome {
	decoded, refusal := decodeHarness(document)
	if refusal != nil {
		return harnessDecodeRefused("harness-adapters-validate", format, refusal)
	}
	inputs, reason, failed := harnessGather(decoded, tree)
	if failed {
		return harnessRefused(format, reason)
	}
	plan, reason, failed := harnessPlan(decoded, inputs, tree, closedModelResolver{}, true)
	if failed {
		return harnessRefused(format, reason)
	}
	excluded, excludesErr := document.ScanExcludeDirectories()
	if excludesErr != nil {
		return reportRefused("harness-adapters-validate", format, excludesErr.Error())
	}
	if decoded.localFiles != nil {
		plan = harnessCommittedPlan(decoded, plan)
	}
	differences := harnessDifferences(tree, plan)
	contextFile, contextExample, contextErr := harnessContextFiles(document, decoded)
	if contextErr != nil {
		return RefuseWith(format, domain.ConfigUnusable, contextErr.Error())
	}
	markers, refusalOutcome, failed := harnessStaleMarkers(decoded, tree, plan, excluded, format)
	if failed {
		return refusalOutcome
	}
	differences = append(differences, markers...)
	local, notes, err := harnessLocalFindings(decoded, tree, inputs.sources, contextFile, contextExample)
	if err != nil {
		return RefuseWith(format, domain.RepositoryUnusable, "[harness-adapters] "+err.Error())
	}
	differences = append(differences, local...)
	sort.Strings(differences)
	outcome := harnessClean(format, "canonical adapter validation is clean")
	if len(differences) != 0 {
		outcome = harnessFindings(format, differences)
	}
	return harnessAnnotated(outcome, nil, notes)
}

// harnessLocalFindings reports the machine-local example and tracked-file
// findings and the gap notes, when the harness declares machine-local files.
func harnessLocalFindings(decoded *harnessConfig, tree Tree, sources []harnessSource, contextFile, contextExample string) ([]string, []string, error) {
	if decoded.localFiles == nil {
		return nil, nil, nil
	}
	examples, err := harnessExampleFindings(decoded, tree, sources, contextExample)
	if err != nil {
		return nil, nil, err
	}
	tracked, err := harnessTrackedFindings(decoded, tree, contextFile)
	if err != nil {
		return nil, nil, err
	}
	return append(examples, tracked...), harnessGapNotes(decoded.profiles, sources), nil
}

// harnessAnnotated puts a run's warnings and notes ahead of its own standard error.
func harnessAnnotated(outcome Outcome, warnings, notes []string) Outcome {
	var out strings.Builder
	for _, warning := range warnings {
		out.WriteString("[harness-adapters] warning: " + warning + "\n")
	}
	for _, note := range notes {
		out.WriteString("[harness-adapters] note: " + note + "\n")
	}
	outcome.Stderr = out.String() + outcome.Stderr
	return outcome
}

// harnessGenerate writes the planned adapters. With localOnly set it writes only the machine-local families, which
// a repository has when it declares harness.machine-local.
func harnessGenerate(document *config.Document, tree Tree, adapters AdapterStore, models ModelResolver, localOnly bool, format Format) Outcome {
	decoded, refusal := decodeHarness(document)
	if refusal != nil {
		return harnessDecodeRefused("harness-adapters-generate", format, refusal)
	}
	if localOnly && decoded.localFiles == nil {
		return RefuseWith(format, domain.ConfigUndeclared,
			"[harness-adapters] --local needs the harness `machine-local` group, and "+config.Path+" does not declare it")
	}
	if adapters == nil {
		adapters = closedAdapterStore{}
	}
	if models == nil {
		models = closedModelResolver{}
	}
	run := &harnessGeneration{decoded: decoded, tree: tree, plan: nil, format: format, localOnly: localOnly, notes: nil}
	if refused := run.prepare(models); refused != nil {
		return *refused
	}
	markers, refused := run.staleMarkers(document)
	if refused != nil {
		return *refused
	}
	if refused := run.write(adapters); refused != nil {
		return *refused
	}
	// Generation owns only its families and exact files, so it cannot clear
	// a marker elsewhere. It writes what it owns, then refuses with the harness
	// code while a marker remains: exit 2, not the validator's exit 1, because
	// the run changed files and left the repository in a state it refuses.
	outcome := harnessClean(format, "canonical adapter generation is current")
	if len(markers) != 0 {
		outcome = harnessRefused(format, "generation wrote its adapters, but these generated markers remain: "+strings.Join(markers, "; "))
	}
	return harnessAnnotated(outcome, run.plan.warnings, run.notes)
}

// harnessGeneration carries one generation run through its steps.
type harnessGeneration struct {
	decoded   *harnessConfig
	tree      Tree
	plan      *harnessPlanResult
	format    Format
	localOnly bool
	notes     []string
}

// prepare gathers the sources, applies the machine-local overlay when the
// harness declares one, and plans the adapters.
func (run *harnessGeneration) prepare(models ModelResolver) *Outcome {
	inputs, reason, failed := harnessGather(run.decoded, run.tree)
	if failed {
		refused := harnessRefused(run.format, reason)
		return &refused
	}
	if run.decoded.localFiles != nil {
		overlay, refused := loadHarnessOverlay(run.decoded, run.tree, inputs.sources, run.format)
		if refused != nil {
			return refused
		}
		for i := range run.decoded.profiles {
			run.decoded.profiles[i].overlay = overlay
		}
		run.notes = harnessGapNotes(run.decoded.profiles, inputs.sources)
		if overlay != nil {
			run.notes = append(run.notes, harnessUnusedBindingNotes(run.decoded, inputs.sources, overlay)...)
		}
	}
	plan, reason, failed := harnessPlan(run.decoded, inputs, run.tree, models, false)
	if failed {
		refused := harnessRefused(run.format, reason)
		return &refused
	}
	run.plan = plan
	return nil
}

// staleMarkers finds the generated markers outside generation's reach. It
// reads before anything is written, so a marker surface that cannot be read
// refuses the run before generation acts.
func (run *harnessGeneration) staleMarkers(document *config.Document) ([]string, *Outcome) {
	excluded, excludesErr := document.ScanExcludeDirectories()
	if excludesErr != nil {
		refused := reportRefused("harness-adapters-generate", run.format, excludesErr.Error())
		return nil, &refused
	}
	if _, _, contextErr := harnessContextFiles(document, run.decoded); contextErr != nil {
		refused := RefuseWith(run.format, domain.ConfigUnusable, contextErr.Error())
		return nil, &refused
	}
	markers, refusalOutcome, failed := harnessStaleMarkers(run.decoded, run.tree, run.plan, excluded, run.format)
	if failed {
		return nil, &refusalOutcome
	}
	return markers, nil
}

// write replaces the adapters when the plan changes any.
func (run *harnessGeneration) write(adapters AdapterStore) *Outcome {
	transaction := run.plan.transaction
	var changed bool
	if run.decoded.localFiles != nil {
		var refused *Outcome
		if transaction, changed, refused = run.scopedTransaction(); refused != nil {
			return refused
		}
	} else {
		changed = len(harnessDifferences(run.tree, run.plan)) != 0
	}
	if !changed {
		return nil
	}
	if err := adapters.Replace(run.tree.Root(), transaction); err != nil {
		refused := harnessRefused(run.format, err.Error())
		return &refused
	}
	return nil
}

// scopedTransaction narrows the plan to the files a machine-local run may
// touch, and refuses a write over tracked or unrecorded files.
func (run *harnessGeneration) scopedTransaction() (AdapterTransaction, bool, *Outcome) {
	recorded := harnessRecordedAdapters(run.decoded, run.tree)
	transaction := harnessScopedTransaction(run.decoded, run.tree, run.plan, recorded, run.localOnly)
	changed := len(transaction.Roots)+len(transaction.ExactPaths)+len(transaction.Removals) != 0
	run.notes = append(run.notes, harnessLeftNotes(run.decoded, run.tree, run.plan, transaction.Removals)...)
	if run.localOnly && changed {
		if refused := harnessTrackedRefusal(run.tree, transaction, run.format); refused != nil {
			annotated := harnessAnnotated(*refused, run.plan.warnings, run.notes)
			return transaction, changed, &annotated
		}
	}
	if refused := harnessUnrecordedRefusal(run.decoded, run.tree, transaction, recorded, run.format); refused != nil {
		annotated := harnessAnnotated(*refused, run.plan.warnings, run.notes)
		return transaction, changed, &annotated
	}
	return transaction, changed, nil
}
