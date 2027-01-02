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
	repository "github.com/wahidyankf/rhino/internal/repository/domain"
)

// harnessRefusal is why a harness command did not complete. A generation run
// that already gathered warnings or notes carries them with its refusal.
type harnessRefusal struct {
	code        repository.ErrorCode
	message     string
	annotations harnessAnnotations
}

// harnessAnnotations are the warnings and notes one run gathered.
type harnessAnnotations struct {
	warnings []string
	notes    []string
}

// harnessValidation is what one adapter validation found.
type harnessValidation struct {
	differences []string
	notes       []string
}

// harnessFault builds a refusal under a closed code.
func harnessFault(code repository.ErrorCode, message string) *harnessRefusal {
	return &harnessRefusal{code: code, message: message}
}

// harnessRefused is a run the harness rules refuse.
func harnessRefused(reason string) *harnessRefusal {
	return harnessFault(repository.HarnessRefused, "[harness-adapters] "+reason)
}

// harnessUnusable is a run an unusable configuration refuses, named as a
// refused report names it.
func harnessUnusable(category, reason string) *harnessRefusal {
	return harnessFault(repository.ConfigUnusable, "["+category+"] "+reason)
}

// harnessDecodeRefused is a configuration refusal. An omitted group already
// carries its own prefix, and a structural refusal follows the sibling
// convention of naming only the offending key. A semantic tier refusal names
// the asking leaf, the way the oracle's parse errors do.
func harnessDecodeRefused(category string, refusal *RefusalError) *harnessRefusal {
	if strings.HasPrefix(refusal.Message, "[harness-adapters]") {
		return harnessFault(refusal.Code, refusal.Message)
	}
	if strings.HasPrefix(refusal.Message, config.Path+": ") {
		return harnessUnusable(category, refusal.Message)
	}
	return harnessFault(refusal.Code, refusal.Message)
}

// Entry points. Validation reads the model each binding recorded and never
// starts the declared command; generation resolves through the one boundary
// that may start it.

// checkHarness reports the adapters that differ from what generation would
// write, and the gap notes.
func checkHarness(document *config.Document, tree Tree) (harnessValidation, *harnessRefusal) {
	decoded, refusal := decodeHarness(document)
	if refusal != nil {
		return harnessValidation{}, harnessDecodeRefused("harness-adapters-validate", refusal)
	}
	inputs, reason, failed := harnessGather(decoded, tree)
	if failed {
		return harnessValidation{}, harnessRefused(reason)
	}
	plan, reason, failed := harnessPlan(decoded, inputs, tree, closedModelResolver{}, true)
	if failed {
		return harnessValidation{}, harnessRefused(reason)
	}
	excluded, excludesErr := document.ScanExcludeDirectories()
	if excludesErr != nil {
		return harnessValidation{}, harnessUnusable("harness-adapters-validate", excludesErr.Error())
	}
	if decoded.localFiles != nil {
		plan = harnessCommittedPlan(decoded, plan)
	}
	differences := harnessDifferences(tree, plan)
	contextFile, contextExample, contextErr := harnessContextFiles(document, decoded)
	if contextErr != nil {
		return harnessValidation{}, harnessFault(repository.ConfigUnusable, contextErr.Error())
	}
	markers, refused := harnessMarkerScan(decoded, tree, plan, excluded)
	if refused != nil {
		return harnessValidation{}, refused
	}
	differences = append(differences, markers...)
	local, notes, err := harnessLocalFindings(decoded, tree, inputs.sources, contextFile, contextExample)
	if err != nil {
		return harnessValidation{}, harnessFault(repository.RepositoryUnusable, "[harness-adapters] "+err.Error())
	}
	differences = append(differences, local...)
	sort.Strings(differences)
	return harnessValidation{differences: differences, notes: notes}, nil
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

// generateHarness writes the planned adapters. With localOnly set it writes only the machine-local families, which
// a repository has when it declares harness.machine-local.
func generateHarness(document *config.Document, tree Tree, adapters AdapterStore, models ModelResolver, localOnly bool) (harnessAnnotations, *harnessRefusal) {
	decoded, refusal := decodeHarness(document)
	if refusal != nil {
		return harnessAnnotations{}, harnessDecodeRefused("harness-adapters-generate", refusal)
	}
	if localOnly && decoded.localFiles == nil {
		return harnessAnnotations{}, harnessFault(repository.ConfigUndeclared,
			"[harness-adapters] --local needs the harness `machine-local` group, and "+config.Path+" does not declare it")
	}
	if adapters == nil {
		adapters = closedAdapterStore{}
	}
	if models == nil {
		models = closedModelResolver{}
	}
	run := &harnessGeneration{decoded: decoded, tree: tree, plan: nil, localOnly: localOnly, notes: nil}
	if refused := run.prepare(models); refused != nil {
		return harnessAnnotations{}, refused
	}
	markers, refused := run.staleMarkers(document)
	if refused != nil {
		return harnessAnnotations{}, refused
	}
	if refused = run.write(adapters); refused != nil {
		return harnessAnnotations{}, refused
	}
	// Generation owns only its families and exact files, so it cannot clear
	// a marker elsewhere. It writes what it owns, then refuses with the harness
	// code while a marker remains: exit 2, not the validator's exit 1, because
	// the run changed files and left the repository in a state it refuses.
	if len(markers) != 0 {
		refused = harnessRefused("generation wrote its adapters, but these generated markers remain: " + strings.Join(markers, "; "))
		refused.annotations = run.annotations()
		return harnessAnnotations{}, refused
	}
	return run.annotations(), nil
}

// harnessGeneration carries one generation run through its steps.
type harnessGeneration struct {
	decoded   *harnessConfig
	tree      Tree
	plan      *harnessPlanResult
	localOnly bool
	notes     []string
}

// annotations are the plan's warnings and the notes gathered so far.
func (run *harnessGeneration) annotations() harnessAnnotations {
	return harnessAnnotations{warnings: run.plan.warnings, notes: run.notes}
}

// prepare gathers the sources, applies the machine-local overlay when the
// harness declares one, and plans the adapters.
func (run *harnessGeneration) prepare(models ModelResolver) *harnessRefusal {
	inputs, reason, failed := harnessGather(run.decoded, run.tree)
	if failed {
		return harnessRefused(reason)
	}
	if run.decoded.localFiles != nil {
		overlay, refused := loadHarnessOverlay(run.decoded, run.tree, inputs.sources)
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
		return harnessRefused(reason)
	}
	run.plan = plan
	return nil
}

// staleMarkers finds the generated markers outside generation's reach. It
// reads before anything is written, so a marker surface that cannot be read
// refuses the run before generation acts.
func (run *harnessGeneration) staleMarkers(document *config.Document) ([]string, *harnessRefusal) {
	excluded, excludesErr := document.ScanExcludeDirectories()
	if excludesErr != nil {
		return nil, harnessUnusable("harness-adapters-generate", excludesErr.Error())
	}
	if _, _, contextErr := harnessContextFiles(document, run.decoded); contextErr != nil {
		return nil, harnessFault(repository.ConfigUnusable, contextErr.Error())
	}
	return harnessMarkerScan(run.decoded, run.tree, run.plan, excluded)
}

// write replaces the adapters when the plan changes any.
func (run *harnessGeneration) write(adapters AdapterStore) *harnessRefusal {
	transaction := run.plan.transaction
	var changed bool
	if run.decoded.localFiles != nil {
		var refused *harnessRefusal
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
		return harnessRefused(err.Error())
	}
	return nil
}

// scopedTransaction narrows the plan to the files a machine-local run may
// touch, and refuses a write over tracked or unrecorded files.
func (run *harnessGeneration) scopedTransaction() (AdapterTransaction, bool, *harnessRefusal) {
	recorded := harnessRecordedAdapters(run.decoded, run.tree)
	transaction := harnessScopedTransaction(run.decoded, run.tree, run.plan, recorded, run.localOnly)
	changed := len(transaction.Roots)+len(transaction.ExactPaths)+len(transaction.Removals) != 0
	run.notes = append(run.notes, harnessLeftNotes(run.decoded, run.tree, run.plan, transaction.Removals)...)
	if run.localOnly && changed {
		if refused := harnessTrackedRefusal(run.tree, transaction); refused != nil {
			refused.annotations = run.annotations()
			return transaction, changed, refused
		}
	}
	if refused := harnessUnrecordedRefusal(run.decoded, run.tree, transaction, recorded); refused != nil {
		refused.annotations = run.annotations()
		return transaction, changed, refused
	}
	return transaction, changed, nil
}
