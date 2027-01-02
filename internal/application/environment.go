// Environment operations: declared local setup and redacted validation.
//
// Validate is read-only: it opens only declared detector sources and reports
// only names, never values. Init, backup, and restore hold the narrow
// EnvironmentStore boundary; a nil store fails closed, so validators and
// dry-run planners never write.

package application

import (
	"sort"
	"strings"

	"github.com/wahidyankf/rhino/internal/application/config"
	repository "github.com/wahidyankf/rhino/internal/repository/domain"
)

// EnvironmentRefusal is why an environment command did not run.
type EnvironmentRefusal struct {
	Code    repository.ErrorCode
	Message string
}

// refusalOf builds a refusal under a closed code.
func refusalOf(code repository.ErrorCode, message string) *EnvironmentRefusal {
	return &EnvironmentRefusal{Code: code, Message: message}
}

// EnvironmentValidation is what one validation found and how much it read.
type EnvironmentValidation struct {
	Findings  []EnvironmentFinding
	Inspected int
}

// CheckEnvironment reports the declared environment setup that does not match
// the repository, by name only.
func CheckEnvironment(document *config.Document, tree Tree) (EnvironmentValidation, *EnvironmentRefusal) {
	policy, refusal := decodeEnvironment(document)
	if refusal != nil {
		return EnvironmentValidation{}, refusalOf(refusal.Code, refusal.Message)
	}
	if err := validateDetectorPolicy(policy); err != nil {
		return EnvironmentValidation{}, refusalOf(repository.ConfigUnusable, "environment detector policy: "+err.Error())
	}
	vaultFound, vaultInspected, failure := vaultChecks(document, tree)
	if failure != nil {
		return EnvironmentValidation{}, refusalOf(failure.Code, failure.Message)
	}
	scan := &environmentScan{findings: map[EnvironmentFinding]bool{}, inspected: vaultInspected}
	if refused := scan.staged(policy, tree); refused != nil {
		return EnvironmentValidation{}, refused
	}
	if refused := scan.detected(policy, tree); refused != nil {
		return EnvironmentValidation{}, refused
	}
	ordered := make([]EnvironmentFinding, 0, len(scan.findings)+len(vaultFound))
	for finding := range scan.findings {
		if finding.Rule == "staged-environment-file" || !allowlisted(policy, finding) {
			ordered = append(ordered, finding)
		}
	}
	// Vault findings take no allowlist: an allowlist entry must not be able to
	// excuse the very classification the vault rules exist to require.
	ordered = append(ordered, vaultFound...)
	sort.Slice(ordered, func(i, j int) bool { return compareEnvironmentFindings(ordered[i], ordered[j]) < 0 })
	return EnvironmentValidation{Findings: ordered, Inspected: scan.inspected}, nil
}

// environmentScan gathers the environment findings and counts what it read.
type environmentScan struct {
	findings  map[EnvironmentFinding]bool
	inspected int
}

// staged runs the staging guard: a staged file the guard forbids and does
// not allow is a finding.
func (scan *environmentScan) staged(policy *environmentPolicy, tree Tree) *EnvironmentRefusal {
	if policy.staged == nil {
		return nil
	}
	for _, path := range policy.staged.allowed {
		if !isExactPath(path) {
			return refusalOf(repository.PathEscapesRoot,
				"environment staging guard allows only exact repository-relative paths")
		}
	}
	forbidden, allowed, err := compileStaged(policy.staged)
	if err != nil {
		return refusalOf(repository.ConfigUnusable, "environment staging guard: "+err.Error())
	}
	indexed, ok := tree.(indexedTree)
	if !ok {
		return refusalOf(repository.RepositoryUnusable,
			"environment staging guard refused: this tree has no Git index snapshot boundary")
	}
	staged, err := indexed.IndexedPresentFiles()
	if err != nil {
		return refusalOf(repository.RepositoryUnusable,
			"environment staging guard refused: "+err.Error())
	}
	scan.inspected += len(staged)
	for _, path := range staged {
		if matchAny(forbidden, path) && !matchAny(allowed, path) {
			scan.findings[EnvironmentFinding{Rule: "staged-environment-file", Path: path}] = true
		}
	}
	return nil
}

// detected reads each detector source for the keys it reads, and compares
// them with the declared contracts both ways.
func (scan *environmentScan) detected(policy *environmentPolicy, tree Tree) *EnvironmentRefusal {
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
			if refused := scan.detect(detector.language, path, tree, declaredKeys, readKeys); refused != nil {
				return refused
			}
		}
	}
	for pair := range declared {
		if !readKeys[pair[1]] {
			scan.findings[EnvironmentFinding{Rule: "declared-but-unread", Path: pair[0], Key: pair[1], HasKey: true}] = true
		}
	}
	return nil
}

// detect reads one detector source and records the keys it reads.
func (scan *environmentScan) detect(language, path string, tree Tree, declaredKeys, readKeys map[string]bool) *EnvironmentRefusal {
	scan.inspected++
	source, readErr := tree.Read(path)
	if readErr != nil {
		switch readErr.Kind {
		case ReadMissing:
			scan.findings[EnvironmentFinding{Rule: "declared-source-unread", Path: path}] = true
			return nil
		case ReadNotText:
			return refusalOf(repository.FileUnreadable,
				"environment detector source `"+path+"` holds no text")
		default:
			return refusalOf(repository.FileUnreadable,
				"environment detector source `"+path+"` is unreadable: "+readErr.Reason)
		}
	}
	keys, dynamic := detectorAccesses(language, source)
	for _, key := range keys {
		readKeys[key] = true
		if !declaredKeys[key] {
			scan.findings[EnvironmentFinding{Rule: "read-but-undeclared", Path: path, Key: key, HasKey: true}] = true
		}
	}
	if dynamic {
		scan.findings[EnvironmentFinding{Rule: "unsupported-dynamic-access", Path: path, Key: "<dynamic>", HasKey: true}] = true
	}
	return nil
}

// InitEnvironment plans the declared example copies, and writes them only
// with explicit authorization. A plan never reaches the write boundary. It
// returns the targets, one for each file it planned or wrote.
func InitEnvironment(document *config.Document, tree Tree, store EnvironmentStore, apply bool) ([]string, *EnvironmentRefusal) {
	policy, refusal := decodeEnvironment(document)
	if refusal != nil {
		return nil, refusalOf(refusal.Code, refusal.Message)
	}
	if len(policy.examples) == 0 {
		return nil, refusalOf(repository.ConfigUndeclared, "environment policy declares no example targets")
	}
	files, targets, refused := environmentInitFiles(policy, tree)
	if refused != nil {
		return nil, refused
	}
	if !apply {
		return targets, nil
	}
	if store == nil {
		return nil, refusalOf(repository.FileUnwritable,
			"environment initialization refused: this entry point has no environment write boundary")
	}
	if refused := createEnvironmentFiles(tree, store, files, "environment initialization"); refused != nil {
		return nil, refused
	}
	return targets, nil
}

// environmentInitFiles reads each example for its target. A target declared
// twice, or present already, refuses.
func environmentInitFiles(policy *environmentPolicy, tree Tree) ([]EnvironmentFile, []string, *EnvironmentRefusal) {
	files := make([]EnvironmentFile, 0, len(policy.examples))
	targets := make([]string, 0, len(policy.examples))
	seen := map[string]bool{}
	for _, example := range policy.examples {
		if refused := environmentExampleRefusal(example, seen, tree); refused != nil {
			return nil, nil, refused
		}
		seen[example.target] = true
		contents, refused := readEnvironmentFile(tree, example.source, "example")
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
func environmentExampleRefusal(example environmentExample, seen map[string]bool, tree Tree) *EnvironmentRefusal {
	switch {
	case !isRelativeFile(example.source) || !isRelativeFile(example.target):
		return refusalOf(repository.PathEscapesRoot, "environment example leaves the repository root")
	case example.source == example.target:
		return refusalOf(repository.ConfigUnusable, "environment example source and target are the same")
	case seen[example.target]:
		return refusalOf(repository.ConfigUnusable,
			"environment target `"+example.target+"` is declared more than once")
	case tree.Exists(example.target):
		return refusalOf(repository.FileExists,
			"environment target `"+example.target+"` already exists")
	}
	return nil
}

// environmentDirectoryRefusal refuses a missing --dir and one that leaves
// the repository root.
func environmentDirectoryRefusal(directory *string, command string) *EnvironmentRefusal {
	if directory == nil {
		return refusalOf(repository.ArgsIncomplete, "environment "+command+" requires --dir")
	}
	if leavesRootPattern(*directory) || strings.TrimSpace(*directory) == "" {
		return refusalOf(repository.PathEscapesRoot, "backup destination leaves the repository root")
	}
	return nil
}

// BackUpEnvironment copies declared targets into an explicit destination. An
// explicitly empty policy is a valid zero-file plan. It returns the paths it
// wrote.
func BackUpEnvironment(document *config.Document, tree Tree, store EnvironmentStore,
	destination *string,
) ([]string, *EnvironmentRefusal) {
	policy, refusal := decodeEnvironment(document)
	if refusal != nil {
		return nil, refusalOf(refusal.Code, refusal.Message)
	}
	if refused := environmentDirectoryRefusal(destination, "backup"); refused != nil {
		return nil, refused
	}
	files := make([]EnvironmentFile, 0, len(policy.examples))
	written := make([]string, 0, len(policy.examples))
	for _, example := range policy.examples {
		if !isRelativeFile(example.target) {
			return nil, refusalOf(repository.PathEscapesRoot, "environment example leaves the repository root")
		}
		contents, refused := readEnvironmentFile(tree, example.target, "target")
		if refused != nil {
			return nil, refused
		}
		path := backupPath(*destination, example.target)
		files = append(files, EnvironmentFile{Path: path, Contents: contents})
		written = append(written, path)
	}
	if refused := createEnvironmentFiles(tree, store, files, "environment backup"); refused != nil {
		return nil, refused
	}
	return written, nil
}

// createEnvironmentFiles writes the files through the store. Writing none
// needs no store.
func createEnvironmentFiles(tree Tree, store EnvironmentStore, files []EnvironmentFile, action string) *EnvironmentRefusal {
	if len(files) == 0 {
		return nil
	}
	if store == nil {
		return refusalOf(repository.FileUnwritable,
			action+" refused: this entry point has no environment write boundary")
	}
	if err := store.Create(tree.Root(), files); err != nil {
		return refusalOf(repository.FileUnwritable, action+" refused: "+err.Error())
	}
	return nil
}

// RestoreEnvironment copies declared targets back from an explicit backup
// directory. A conflicting target is never overwritten without --force. It
// returns the targets it restored.
func RestoreEnvironment(document *config.Document, tree Tree, store EnvironmentStore,
	directory *string, force bool,
) ([]string, *EnvironmentRefusal) {
	policy, refusal := decodeEnvironment(document)
	if refusal != nil {
		return nil, refusalOf(refusal.Code, refusal.Message)
	}
	if refused := environmentDirectoryRefusal(directory, "restore"); refused != nil {
		return nil, refused
	}
	files, written, refused := environmentRestoreFiles(policy, tree, *directory, force)
	if refused != nil {
		return nil, refused
	}
	if store == nil {
		return nil, refusalOf(repository.FileUnwritable,
			"environment restore refused: this entry point has no environment write boundary")
	}
	if err := store.Restore(tree.Root(), files); err != nil {
		return nil, refusalOf(repository.FileUnwritable,
			"environment restore refused: "+err.Error())
	}
	return written, nil
}

// environmentRestoreFiles reads each declared target's backup. A target that
// exists already refuses unless force replaces it.
func environmentRestoreFiles(policy *environmentPolicy, tree Tree, directory string, force bool) ([]EnvironmentRestoreFile, []string, *EnvironmentRefusal) {
	files := make([]EnvironmentRestoreFile, 0, len(policy.examples))
	written := make([]string, 0, len(policy.examples))
	for _, example := range policy.examples {
		if !isRelativeFile(example.target) {
			return nil, nil, refusalOf(repository.PathEscapesRoot, "environment example leaves the repository root")
		}
		source := backupPath(directory, example.target)
		contents, refused := readEnvironmentFile(tree, source, "backup")
		if refused != nil {
			return nil, nil, refused
		}
		if tree.Exists(example.target) && !force {
			return nil, nil, refusalOf(repository.FileExists,
				"environment target `"+example.target+"` already exists; use --force")
		}
		files = append(files, EnvironmentRestoreFile{Path: example.target, Contents: contents, Replace: force})
		written = append(written, example.target)
	}
	return files, written, nil
}

// readEnvironmentFile reads one declared file, refusing one that is missing
// or unreadable.
func readEnvironmentFile(tree Tree, path, noun string) (string, *EnvironmentRefusal) {
	contents, readErr := tree.Read(path)
	switch {
	case readErr == nil:
		return contents, nil
	case readErr.Kind == ReadMissing:
		return "", refusalOf(repository.FileMissing, "environment "+noun+" `"+path+"` is missing")
	default:
		return "", refusalOf(repository.FileUnreadable, "environment "+noun+" `"+path+"` is unreadable")
	}
}
