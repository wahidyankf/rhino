// Environment operations: declared local setup and redacted validation.
//
// Validate is read-only: it opens only declared detector sources and reports
// only names, never values. Init, backup, and restore hold the narrow
// EnvironmentStore boundary; a nil store fails closed, so validators and
// dry-run planners never write.

package application

import (
	"fmt"
	"sort"

	"github.com/wahidyankf/rhino/internal/application/config"
	"github.com/wahidyankf/rhino/internal/domain"
)

func environmentValidate(document *config.Document, tree Tree, format Format) Outcome {
	policy, refusal := decodeEnvironment(document)
	if refusal != nil {
		return refuseEnvironment(format, refusal)
	}
	if err := validateDetectorPolicy(policy); err != nil {
		return RefuseWith(format, domain.ConfigUnusable, "environment detector policy: "+err.Error())
	}
	vaultFound, vaultInspected, failure := vaultChecks(document, tree)
	if failure != nil {
		return RefuseWith(format, failure.code, failure.message)
	}
	scan := &environmentScan{findings: map[environmentFinding]bool{}, inspected: vaultInspected}
	if refused := scan.staged(policy, tree, format); refused != nil {
		return *refused
	}
	if refused := scan.detected(policy, tree, format); refused != nil {
		return *refused
	}
	ordered := make([]environmentFinding, 0, len(scan.findings)+len(vaultFound))
	for finding := range scan.findings {
		if finding.rule == "staged-environment-file" || !allowlisted(policy, finding) {
			ordered = append(ordered, finding)
		}
	}
	// Vault findings take no allowlist: an allowlist entry must not be able to
	// excuse the very classification the vault rules exist to require.
	ordered = append(ordered, vaultFound...)
	sort.Slice(ordered, func(i, j int) bool { return compareEnvironmentFindings(ordered[i], ordered[j]) < 0 })
	return renderEnvironmentFindings(ordered, scan.inspected, format)
}

// environmentScan gathers the environment findings and counts what it read.
type environmentScan struct {
	findings  map[environmentFinding]bool
	inspected int
}

// staged runs the staging guard: a staged file the guard forbids and does
// not allow is a finding.
func (scan *environmentScan) staged(policy *environmentPolicy, tree Tree, format Format) *Outcome {
	if policy.staged == nil {
		return nil
	}
	for _, path := range policy.staged.allowed {
		if !isExactPath(path) {
			return refusalOf(format, domain.PathEscapesRoot,
				"environment staging guard allows only exact repository-relative paths")
		}
	}
	forbidden, allowed, err := compileStaged(policy.staged)
	if err != nil {
		return refusalOf(format, domain.ConfigUnusable, "environment staging guard: "+err.Error())
	}
	indexed, ok := tree.(indexedTree)
	if !ok {
		return refusalOf(format, domain.RepositoryUnusable,
			"environment staging guard refused: this tree has no Git index snapshot boundary")
	}
	staged, err := indexed.IndexedPresentFiles()
	if err != nil {
		return refusalOf(format, domain.RepositoryUnusable,
			"environment staging guard refused: "+err.Error())
	}
	scan.inspected += len(staged)
	for _, path := range staged {
		if matchAny(forbidden, path) && !matchAny(allowed, path) {
			scan.findings[environmentFinding{rule: "staged-environment-file", path: path}] = true
		}
	}
	return nil
}

// detected reads each detector source for the keys it reads, and compares
// them with the declared contracts both ways.
func (scan *environmentScan) detected(policy *environmentPolicy, tree Tree, format Format) *Outcome {
	declared := map[[2]string]bool{}
	declaredKeys := map[string]bool{}
	for _, contract := range policy.contracts {
		for _, key := range contract.keys {
			declared[[2]string{contract.path, key}] = true
			declaredKeys[key] = true
		}
	}
	readKeys := map[string]bool{}
	for _, detector := range policy.detectors {
		for _, path := range detector.paths {
			if refused := scan.detect(detector.language, path, tree, declaredKeys, readKeys, format); refused != nil {
				return refused
			}
		}
	}
	for pair := range declared {
		if !readKeys[pair[1]] {
			scan.findings[environmentFinding{rule: "declared-but-unread", path: pair[0], key: pair[1], hasKey: true}] = true
		}
	}
	return nil
}

// detect reads one detector source and records the keys it reads.
func (scan *environmentScan) detect(language, path string, tree Tree, declaredKeys, readKeys map[string]bool, format Format) *Outcome {
	scan.inspected++
	source, readErr := tree.Read(path)
	if readErr != nil {
		switch readErr.Kind {
		case ReadMissing:
			scan.findings[environmentFinding{rule: "declared-source-unread", path: path}] = true
			return nil
		case ReadNotText:
			return refusalOf(format, domain.FileUnreadable,
				"environment detector source `"+path+"` holds no text")
		default:
			return refusalOf(format, domain.FileUnreadable,
				"environment detector source `"+path+"` is unreadable: "+readErr.Reason)
		}
	}
	keys, dynamic := detectorAccesses(language, source)
	for _, key := range keys {
		readKeys[key] = true
		if !declaredKeys[key] {
			scan.findings[environmentFinding{rule: "read-but-undeclared", path: path, key: key, hasKey: true}] = true
		}
	}
	if dynamic {
		scan.findings[environmentFinding{rule: "unsupported-dynamic-access", path: path, key: "<dynamic>", hasKey: true}] = true
	}
	return nil
}

// environmentInit plans the declared example copies, and writes them only
// with explicit authorization. A plan never reaches the write boundary.
func environmentInit(document *config.Document, tree Tree, store EnvironmentStore, apply bool, format Format) Outcome {
	policy, refusal := decodeEnvironment(document)
	if refusal != nil {
		return refuseEnvironment(format, refusal)
	}
	if len(policy.examples) == 0 {
		return RefuseWith(format, domain.ConfigUndeclared, "environment policy declares no example targets")
	}
	files, targets, refused := environmentInitFiles(policy, tree, format)
	if refused != nil {
		return *refused
	}
	if !apply {
		if format == JSON {
			return Clean(fmt.Sprintf("{\"command\":\"environment-init\",\"count\":%d,\"schemaVersion\":1,"+
				"\"status\":\"planned\",\"targets\":[%s]}\n",
				len(files), quoteList(targets)))
		}
		return Clean(fmt.Sprintf("[environment-init] planned %d declared targets; pass --apply to write\n", len(files)))
	}
	if store == nil {
		return RefuseWith(format, domain.FileUnwritable,
			"environment initialization refused: this entry point has no environment write boundary")
	}
	if refused := createEnvironmentFiles(tree, store, files, "environment initialization", format); refused != nil {
		return *refused
	}
	if format == JSON {
		return Clean(fmt.Sprintf("{\"command\":\"environment-init\",\"count\":%d,\"schemaVersion\":1,"+
			"\"status\":\"completed\",\"targets\":[%s]}\n",
			len(targets), quoteList(targets)))
	}
	return Clean("[environment-init] created declared targets\n")
}

// environmentInitFiles reads each example for its target. A target declared
// twice, or present already, refuses.
func environmentInitFiles(policy *environmentPolicy, tree Tree, format Format) ([]EnvironmentFile, []string, *Outcome) {
	files := make([]EnvironmentFile, 0, len(policy.examples))
	targets := make([]string, 0, len(policy.examples))
	seen := map[string]bool{}
	for _, example := range policy.examples {
		if refused := environmentExampleRefusal(example, seen, tree, format); refused != nil {
			return nil, nil, refused
		}
		seen[example.target] = true
		contents, refused := readEnvironmentFile(tree, example.source, "example", format)
		if refused != nil {
			return nil, nil, refused
		}
		files = append(files, EnvironmentFile{Path: example.target, Contents: contents})
		targets = append(targets, example.target)
	}
	return files, targets, nil
}

// environmentExampleRefusal refuses an example whose paths leave the root or
// coincide, and a target already declared or present.
func environmentExampleRefusal(example environmentExample, seen map[string]bool, tree Tree, format Format) *Outcome {
	switch {
	case !isRelativeFile(example.source) || !isRelativeFile(example.target):
		return refusalOf(format, domain.PathEscapesRoot, "environment example leaves the repository root")
	case example.source == example.target:
		return refusalOf(format, domain.ConfigUnusable, "environment example source and target are the same")
	case seen[example.target]:
		return refusalOf(format, domain.ConfigUnusable,
			"environment target `"+example.target+"` is declared more than once")
	case tree.Exists(example.target):
		return refusalOf(format, domain.FileExists,
			"environment target `"+example.target+"` already exists")
	}
	return nil
}

// environmentBackup copies declared targets into an explicit destination.
// An explicitly empty policy is a valid zero-file plan.
func environmentBackup(document *config.Document, tree Tree, store EnvironmentStore,
	destination *string, format Format,
) Outcome {
	policy, refusal := decodeEnvironment(document)
	if refusal != nil {
		return refuseEnvironment(format, refusal)
	}
	if refused := environmentDirectoryRefusal(destination, "backup", format); refused != nil {
		return *refused
	}
	files := make([]EnvironmentFile, 0, len(policy.examples))
	written := make([]string, 0, len(policy.examples))
	for _, example := range policy.examples {
		if !isRelativeFile(example.target) {
			return RefuseWith(format, domain.PathEscapesRoot, "environment example leaves the repository root")
		}
		contents, refused := readEnvironmentFile(tree, example.target, "target", format)
		if refused != nil {
			return *refused
		}
		path := backupPath(*destination, example.target)
		files = append(files, EnvironmentFile{Path: path, Contents: contents})
		written = append(written, path)
	}
	if refused := createEnvironmentFiles(tree, store, files, "environment backup", format); refused != nil {
		return *refused
	}
	if format == JSON {
		return Clean(fmt.Sprintf("{\"command\":\"environment-backup\",\"count\":%d,\"destination\":%s,"+
			"\"files\":[%s],\"schemaVersion\":1,\"status\":\"completed\"}\n",
			len(written), domain.Quote(*destination), quoteList(written)))
	}
	return Clean(fmt.Sprintf("[environment-backup] completed %d declared files into %s\n", len(written), *destination))
}

// createEnvironmentFiles writes the files through the store. Writing none
// needs no store.
func createEnvironmentFiles(tree Tree, store EnvironmentStore, files []EnvironmentFile, action string, format Format) *Outcome {
	if len(files) == 0 {
		return nil
	}
	if store == nil {
		return refusalOf(format, domain.FileUnwritable,
			action+" refused: this entry point has no environment write boundary")
	}
	if err := store.Create(tree.Root(), files); err != nil {
		return refusalOf(format, domain.FileUnwritable, action+" refused: "+err.Error())
	}
	return nil
}

// environmentRestore copies declared targets back from an explicit backup
// directory. A conflicting target is never overwritten without --force.
func environmentRestore(document *config.Document, tree Tree, store EnvironmentStore,
	directory *string, force bool, format Format,
) Outcome {
	policy, refusal := decodeEnvironment(document)
	if refusal != nil {
		return refuseEnvironment(format, refusal)
	}
	if refused := environmentDirectoryRefusal(directory, "restore", format); refused != nil {
		return *refused
	}
	files, written, refused := environmentRestoreFiles(policy, tree, *directory, force, format)
	if refused != nil {
		return *refused
	}
	if store == nil {
		return RefuseWith(format, domain.FileUnwritable,
			"environment restore refused: this entry point has no environment write boundary")
	}
	if err := store.Restore(tree.Root(), files); err != nil {
		return RefuseWith(format, domain.FileUnwritable,
			"environment restore refused: "+err.Error())
	}
	if format == JSON {
		return Clean(fmt.Sprintf("{\"command\":\"environment-restore\",\"count\":%d,\"schemaVersion\":1,"+
			"\"status\":\"completed\",\"targets\":[%s]}\n",
			len(written), quoteList(written)))
	}
	return Clean("[environment-restore] restored declared targets\n")
}

// environmentRestoreFiles reads each declared target's backup. A target that
// exists already refuses unless force replaces it.
func environmentRestoreFiles(policy *environmentPolicy, tree Tree, directory string, force bool, format Format) ([]EnvironmentRestoreFile, []string, *Outcome) {
	files := make([]EnvironmentRestoreFile, 0, len(policy.examples))
	written := make([]string, 0, len(policy.examples))
	for _, example := range policy.examples {
		if !isRelativeFile(example.target) {
			return nil, nil, refusalOf(format, domain.PathEscapesRoot, "environment example leaves the repository root")
		}
		source := backupPath(directory, example.target)
		contents, refused := readEnvironmentFile(tree, source, "backup", format)
		if refused != nil {
			return nil, nil, refused
		}
		if tree.Exists(example.target) && !force {
			return nil, nil, refusalOf(format, domain.FileExists,
				"environment target `"+example.target+"` already exists; use --force")
		}
		files = append(files, EnvironmentRestoreFile{Path: example.target, Contents: contents, Replace: force})
		written = append(written, example.target)
	}
	return files, written, nil
}

// readEnvironmentFile reads one declared file, refusing one that is missing
// or unreadable.
func readEnvironmentFile(tree Tree, path, noun string, format Format) (string, *Outcome) {
	contents, readErr := tree.Read(path)
	switch {
	case readErr == nil:
		return contents, nil
	case readErr.Kind == ReadMissing:
		return "", refusalOf(format, domain.FileMissing, "environment "+noun+" `"+path+"` is missing")
	default:
		return "", refusalOf(format, domain.FileUnreadable, "environment "+noun+" `"+path+"` is unreadable")
	}
}
