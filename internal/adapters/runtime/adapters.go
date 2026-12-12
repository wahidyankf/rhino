package runtime

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"github.com/wahidyankf/rhino/internal/application"
)

// maxModelOutput caps one declared model-listing child's captured output,
// the way the oracle bounds it: a child that exceeds the bound yields no
// output at all.
const maxModelOutput = 8 * 1024 * 1024

// adapterTransactionOrdinal numbers staged adapter transactions inside this
// process, so two generations never share a stage directory.
//
//nolint:gochecknoglobals // The counter must be shared across the process for its numbers to stay unique.
var adapterTransactionOrdinal atomic.Uint64

// DiskAdapterStore is the narrow write port only canonical adapter
// generation holds. It stages every byte below the selected repository
// root, rejects a link at any managed path component, and restores moved
// families and files when a later rename fails.
type DiskAdapterStore struct{}

// Replace installs one planned adapter transaction atomically per family:
// every desired byte is staged first, then each family and exact file is
// moved into place with its predecessor preserved for rollback.
func (DiskAdapterStore) Replace(root string, transaction application.AdapterTransaction) error {
	if err := checkAdapterRoot(root); err != nil {
		return err
	}
	roots, err := adapterRoots(transaction.Roots)
	if err != nil {
		return err
	}
	exactPaths, err := adapterExactPaths(roots, transaction.ExactPaths)
	if err != nil {
		return err
	}
	desired, err := adapterFiles(roots, exactPaths, transaction.Files)
	if err != nil {
		return err
	}
	removals, err := adapterRemovals(roots, desired, transaction.Removals)
	if err != nil {
		return err
	}
	for _, path := range slices.Concat(removals, roots, exactPaths) {
		if err := ensureNoAdapterLinks(root, path); err != nil {
			return err
		}
	}
	ordinal := adapterTransactionOrdinal.Add(1) - 1
	stage := filepath.Join(root, fmt.Sprintf(".rhino-adapter-transaction-%d-%d", hostEnv.Getpid(), ordinal))
	if err := hostFiles.Mkdir(stage, directoryMode); err != nil {
		return fmt.Errorf("%w: %s", errCannotCreateAdapterTransaction, err.Error())
	}
	return finishStage(replaceAdapterEntries(root, stage, roots, exactPaths, removals, desired), stage)
}

// checkAdapterRoot refuses a repository root that is not a real directory.
func checkAdapterRoot(root string) error {
	info, err := hostFiles.Lstat(root)
	if err != nil {
		return fmt.Errorf("%w: %s", errCannotInspectAdapterRoot, err.Error())
	}
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return errTheRepositoryRootIsNot
	}
	return nil
}

type managedAdapterKind int

const (
	managedFamily managedAdapterKind = iota
	managedFile
)

type movedAdapter struct {
	target    string
	backup    string
	installed bool
	kind      managedAdapterKind
}

func replaceAdapterEntries(root, stage string, roots, exactPaths, removals []string, desired map[string]string) (err error) {
	staged := filepath.Join(stage, "desired")
	if stageErr := stageAdapterFiles(staged, desired); stageErr != nil {
		return stageErr
	}
	backups := filepath.Join(stage, "backups")
	if mkdirErr := hostFiles.Mkdir(backups, directoryMode); mkdirErr != nil {
		return fmt.Errorf("%w: %s", errCannotPrepareAdapterRollback, mkdirErr.Error())
	}
	install := &adapterInstall{root: root, staged: staged, backups: backups, moved: nil, emptied: nil}
	// Every failure after this point rolls the family and file moves back. A
	// rollback that does not finish is joined to the report, never dropped.
	defer func() {
		if err != nil {
			err = failWithRollback(err, restoreAdapterEntries(install.moved))
		}
	}()
	if installErr := install.all(roots, removals, exactPaths); installErr != nil {
		return installErr
	}
	// Nothing can fail from here, so a directory the removal emptied can go. One that still holds a file stays,
	// because removing it fails.
	for _, directory := range install.emptied {
		_ = hostFiles.Remove(directory) //nolint:errcheck // A directory that still holds a file stays, so this removal may fail by design.
	}
	return nil
}

// stageAdapterFiles writes every desired file, in path order, under the
// staging directory.
func stageAdapterFiles(staged string, desired map[string]string) error {
	if mkdirErr := hostFiles.Mkdir(staged, directoryMode); mkdirErr != nil {
		return fmt.Errorf("%w: %s", errCannotStageAdapterBytes, mkdirErr.Error())
	}
	for _, path := range slices.Sorted(maps.Keys(desired)) {
		if err := stageAdapterFile(filepath.Join(staged, filepath.FromSlash(path)), desired[path]); err != nil {
			return err
		}
	}
	return nil
}

// stageAdapterFile writes and syncs one new staged file.
func stageAdapterFile(target, contents string) error {
	if mkdirErr := hostFiles.MkdirAll(filepath.Dir(target), directoryMode); mkdirErr != nil {
		return fmt.Errorf("%w: %s", errCannotCreateAdapterStagePath, mkdirErr.Error())
	}
	file, openErr := hostFiles.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_EXCL, createdFileMode)
	if openErr != nil {
		return fmt.Errorf("%w: %s", errCannotStageAdapterFile, openErr.Error())
	}
	if _, writeErr := file.WriteString(contents); writeErr != nil {
		return errors.Join(fmt.Errorf("%w: %s", errCannotWriteAdapterStageFile, writeErr.Error()), file.Close())
	}
	if syncErr := file.Sync(); syncErr != nil {
		return errors.Join(fmt.Errorf("%w: %s", errCannotSyncAdapterStageFile, syncErr.Error()), file.Close())
	}
	if closeErr := file.Close(); closeErr != nil {
		return fmt.Errorf("%w: %s", errCannotSyncAdapterStageFile, closeErr.Error())
	}
	return nil
}

// adapterInstall moves staged adapters into place, recording each move so a
// failure can roll every one back.
type adapterInstall struct {
	root    string
	staged  string
	backups string
	moved   []movedAdapter
	emptied []string
}

// all installs the families, then removes the stale exact adapters, then
// installs the exact ones. Removals go first: on a case-insensitive disk a
// removed name and a written one can be the same file.
func (install *adapterInstall) all(roots, removals, exactPaths []string) error {
	for index, managed := range roots {
		if err := install.family(index, managed); err != nil {
			return err
		}
	}
	for index, path := range removals {
		if err := install.removeStale(index, path); err != nil {
			return err
		}
	}
	for index, path := range exactPaths {
		if err := install.exact(index, path); err != nil {
			return err
		}
	}
	return nil
}

// family installs one staged adapter family, moving a current one aside.
func (install *adapterInstall) family(index int, managed string) error {
	target := filepath.Join(install.root, filepath.FromSlash(managed))
	stagedFamily := filepath.Join(install.staged, filepath.FromSlash(managed))
	if info, err := hostFiles.Stat(stagedFamily); err != nil || !info.IsDir() {
		return fmt.Errorf("%w `%s`", errAdapterTransactionGeneratedFamily, managed)
	}
	if err := hostFiles.MkdirAll(filepath.Dir(target), directoryMode); err != nil {
		return fmt.Errorf("%w `%s`: %s", errCannotCreateParentForAdapter, managed, err.Error())
	}
	backup := filepath.Join(install.backups, strconv.Itoa(index))
	if _, err := hostFiles.Stat(target); err == nil {
		metadata, err := hostFiles.Lstat(target)
		if err != nil {
			return fmt.Errorf("%w `%s`: %s", errCannotInspectCurrentAdapterFamily, managed, err.Error())
		}
		if metadata.Mode()&os.ModeSymlink != 0 || !metadata.IsDir() {
			return fmt.Errorf("adapter family `%s` %w", managed, errIsNotANonLink)
		}
		if err := hostFiles.Rename(target, backup); err != nil {
			return fmt.Errorf("%w `%s` aside: %s", errCannotMoveCurrentAdapterFamily, managed, err.Error())
		}
	}
	install.moved = append(install.moved, movedAdapter{target: target, backup: backup, kind: managedFamily})
	if err := hostFiles.Rename(stagedFamily, target); err != nil {
		return fmt.Errorf("%w `%s`: %s", errCannotInstallAdapterFamily, managed, err.Error())
	}
	install.moved[len(install.moved)-1].installed = true
	return nil
}

// removeStale moves one stale exact adapter aside; one already gone is
// fine.
func (install *adapterInstall) removeStale(index int, path string) error {
	target := filepath.Join(install.root, filepath.FromSlash(path))
	metadata, err := hostFiles.Lstat(target)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("%w `%s`: %s", errCannotInspectStaleExactAdapter, path, err.Error())
	}
	if !metadata.Mode().IsRegular() {
		return fmt.Errorf("stale exact adapter `%s` %w", path, errIsNotARegularNon)
	}
	backup := filepath.Join(install.backups, fmt.Sprintf("removed-%d", index))
	if err := hostFiles.Rename(target, backup); err != nil {
		return fmt.Errorf("%w `%s`: %s", errCannotRemoveStaleExactAdapter, path, err.Error())
	}
	install.moved = append(install.moved, movedAdapter{target: target, backup: backup, kind: managedFile})
	install.emptied = append(install.emptied, filepath.Dir(target))
	return nil
}

// exact installs one staged exact adapter, moving a current one aside.
func (install *adapterInstall) exact(index int, path string) error {
	target := filepath.Join(install.root, filepath.FromSlash(path))
	stagedFile := filepath.Join(install.staged, filepath.FromSlash(path))
	if info, err := hostFiles.Stat(stagedFile); err != nil || info.IsDir() {
		return fmt.Errorf("%w `%s`", errAdapterTransactionGeneratedFile, path)
	}
	if err := hostFiles.MkdirAll(filepath.Dir(target), directoryMode); err != nil {
		return fmt.Errorf("%w `%s`: %s", errCannotCreateParentForExact, path, err.Error())
	}
	backup := filepath.Join(install.backups, fmt.Sprintf("exact-%d", index))
	if _, err := hostFiles.Stat(target); err == nil {
		metadata, err := hostFiles.Lstat(target)
		if err != nil {
			return fmt.Errorf("%w `%s`: %s", errCannotInspectCurrentExactAdapter, path, err.Error())
		}
		if metadata.Mode()&os.ModeSymlink != 0 || !metadata.Mode().IsRegular() {
			return fmt.Errorf("exact adapter `%s` %w", path, errIsNotARegularNon)
		}
		if err := hostFiles.Rename(target, backup); err != nil {
			return fmt.Errorf("%w `%s` aside: %s", errCannotMoveCurrentExactAdapter, path, err.Error())
		}
	}
	install.moved = append(install.moved, movedAdapter{target: target, backup: backup, kind: managedFile})
	if err := hostFiles.Rename(stagedFile, target); err != nil {
		return fmt.Errorf("%w `%s`: %s", errCannotInstallExactAdapter, path, err.Error())
	}
	install.moved[len(install.moved)-1].installed = true
	return nil
}

// adapterRemovals checks the stale exact adapters to remove: each is a normal repository path that no family
// replaces and nothing in this transaction writes.
func adapterRemovals(roots []string, desired map[string]string, removals []string) ([]string, error) {
	normalized := make([]string, 0, len(removals))
	for _, path := range removals {
		clean, ok := normalAdapterPath(path)
		if !ok {
			return nil, fmt.Errorf("%w `%s`", errInvalidStaleAdapterPath, path)
		}
		if _, written := desired[clean]; written {
			return nil, fmt.Errorf("%w `%s` is also generated", errStaleAdapterPath, clean)
		}
		for _, root := range roots {
			if underAdapterRoot(clean, root) {
				return nil, fmt.Errorf("stale adapter path `%s` %w", clean, errIsInsideAReplacedFamily)
			}
		}
		normalized = append(normalized, clean)
	}
	return normalized, nil
}

// restoreAdapterEntries undoes the moves in reverse order and reports every step
// that failed, so an incomplete rollback is never mistaken for a restored tree.
func restoreAdapterEntries(moved []movedAdapter) error {
	var failures []error
	for _, entry := range slices.Backward(moved) {
		failures = append(failures, uninstallAdapter(entry)...)
		if _, err := hostFiles.Stat(entry.backup); err == nil {
			failures = append(failures, hostFiles.Rename(entry.backup, entry.target))
		}
	}
	return errors.Join(failures...)
}

// uninstallAdapter removes what an installed move put in place, so its
// backup can return.
func uninstallAdapter(entry movedAdapter) []error {
	if !entry.installed {
		return nil
	}
	if _, err := hostFiles.Stat(entry.target); err != nil {
		return nil
	}
	switch entry.kind {
	case managedFamily:
		return []error{hostFiles.RemoveAll(entry.target)}
	case managedFile:
		return []error{hostFiles.Remove(entry.target)}
	}
	return nil
}

// ensureNoAdapterLinks refuses a managed path crossing a filesystem link,
// checked component by component from the link itself, never by following
// it.
func ensureNoAdapterLinks(root, relative string) error {
	current := root
	for segment := range strings.SplitSeq(relative, "/") {
		current = filepath.Join(current, segment)
		info, err := hostFiles.Lstat(current)
		if err != nil {
			if os.IsNotExist(err) {
				break
			}
			return fmt.Errorf("%w `%s`: %s", errCannotInspectAdapterPath, relative, err.Error())
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("adapter path `%s` %w", relative, errCrossesASymbolicLink)
		}
	}
	return nil
}

func normalAdapterPath(path string) (string, bool) {
	trimmed := strings.Trim(path, "/")
	if trimmed == "" {
		return "", false
	}
	for segment := range strings.SplitSeq(trimmed, "/") {
		if segment == "" || segment == "." || segment == ".." || strings.ContainsRune(segment, '\\') {
			return "", false
		}
	}
	return trimmed, true
}

func underAdapterRoot(path, root string) bool {
	return path == root || (strings.HasPrefix(path, root) && len(path) > len(root) && path[len(root)] == '/')
}

func adapterRoots(roots []string) ([]string, error) {
	normalized := make([]string, 0, len(roots))
	for _, root := range roots {
		path, ok := normalAdapterPath(root)
		if !ok {
			return nil, fmt.Errorf("%w `%s`", errInvalidAdapterRoot, root)
		}
		normalized = append(normalized, path)
	}
	sort.Strings(normalized)
	for i := 1; i < len(normalized); i++ {
		if normalized[i] == normalized[i-1] {
			return nil, errAdapterRootsMustBeDistinct
		}
	}
	for i := 1; i < len(normalized); i++ {
		if underAdapterRoot(normalized[i], normalized[i-1]) {
			return nil, errAdapterRootsMustBeDistinct
		}
	}
	return normalized, nil
}

func adapterExactPaths(roots, exact []string) ([]string, error) {
	normalized := make([]string, 0, len(exact))
	for _, path := range exact {
		clean, ok := normalAdapterPath(path)
		if !ok {
			return nil, fmt.Errorf("%w `%s`", errInvalidExactAdapterPath, path)
		}
		normalized = append(normalized, clean)
	}
	sort.Strings(normalized)
	for i := 1; i < len(normalized); i++ {
		if normalized[i] == normalized[i-1] {
			return nil, errExactAdapterPathsMustBe
		}
	}
	for _, path := range normalized {
		for _, root := range roots {
			if underAdapterRoot(path, root) {
				return nil, errExactAdapterPathsMustBe
			}
		}
	}
	return normalized, nil
}

func adapterFiles(roots, exactPaths []string, files []application.AdapterFile) (map[string]string, error) {
	desired := make(map[string]string, len(files))
	for _, file := range files {
		path, ok := normalAdapterPath(file.Path)
		if !ok {
			return nil, fmt.Errorf("%w `%s`", errInvalidGeneratedAdapterPath, file.Path)
		}
		under := false
		for _, root := range roots {
			if underAdapterRoot(path, root) {
				under = true
				break
			}
		}
		if !under && !containsAdapterPath(exactPaths, path) {
			return nil, fmt.Errorf("generated adapter path `%s` %w", path, errIsOutsideEveryDeclaredAdapter)
		}
		if _, present := desired[path]; present {
			return nil, fmt.Errorf("%w `%s`", errDuplicateGeneratedAdapterPath, path)
		}
		desired[path] = file.Contents
	}
	for _, path := range exactPaths {
		if _, present := desired[path]; !present {
			return nil, errEveryExactAdapterPathMust
		}
	}
	return desired, nil
}

func containsAdapterPath(paths []string, path string) bool {
	return slices.Contains(paths, path)
}

// boundedCapture keeps at most one byte past its limit and counts the rest
// without retaining it. It never blocks the child, so Wait owns the copy and no
// reader can race the pipe being closed under it.
type boundedCapture struct {
	limit int
	kept  []byte
	total int64
}

func (c *boundedCapture) Write(path []byte) (int, error) {
	c.total += int64(len(path))
	if room := c.limit + 1 - len(c.kept); room > 0 {
		if len(path) < room {
			room = len(path)
		}
		c.kept = append(c.kept, path[:room]...)
	}
	return len(path), nil
}

// DiskModelResolver is the no-shell process boundary for a declared
// model-listing command. Its output is read only for model names and never
// enters a report; a bound keeps a hostile child from retaining unbounded
// output.
type DiskModelResolver struct{}

// Resolve starts one declared model vector and reports its standard output.
func (DiskModelResolver) Resolve(launch application.ModelLaunch) (string, error) {
	if len(launch.Arguments) == 0 {
		return "", errTheModelCommandDeclaresNo
	}
	program := launch.Arguments[0]
	if strings.TrimSpace(program) == "" || strings.HasPrefix(program, "-") {
		return "", errTheModelCommandSExecutable
	}
	command := hostCommands.Command(program, launch.Arguments[1:]...)
	command.Dir = launch.Directory
	// A grandchild that keeps the output open must not hold the boundary
	// past its timeout: once the child is reaped, the copy gets this long.
	command.WaitDelay = time.Second
	captured := boundedCapture{limit: maxModelOutput}
	command.Stdout = &captured
	if err := hostCommands.Start(command); err != nil {
		return "", fmt.Errorf("%w: %s", errCouldNotStartModelCommand, err.Error())
	}
	// The wait error is discarded on purpose: the exit below is read from the
	// reaped process state, which reports a signal death and a nonzero status
	// alike. Only the reap is signalled.
	waited := make(chan struct{}, 1)
	go func() { _ = command.Wait(); waited <- struct{}{} }() //nolint:errcheck // The exit is read from the reaped process state.
	//nolint:gosec // Every caller passes the 30-second model-listing bound, so the conversion cannot wrap.
	timer := time.NewTimer(time.Duration(launch.TimeoutSeconds) * time.Second)
	defer timer.Stop()
	select {
	case <-timer.C:
		if err := killFailure(command.Process.Kill()); err != nil {
			// A child that still runs cannot be reaped here, so the failure is
			// reported without waiting for it.
			return "", errors.Join(errTheModelCommandExceededIts, err)
		}
		// The timeout is the reported failure, so only the reap is awaited.
		<-waited
		return "", errTheModelCommandExceededIts
	case <-waited:
		return finishModel(command, &captured)
	}
}

// killFailure reports a failed kill of a child that outlived its timeout. A
// child that already exited has no process to signal, so that outcome is not a
// failure: the timeout is reported either way.
func killFailure(err error) error {
	if err == nil || errors.Is(err, os.ErrProcessDone) {
		return nil
	}
	return err
}

func finishModel(command *exec.Cmd, captured *boundedCapture) (string, error) {
	if captured.total > maxModelOutput {
		return "", errTheModelCommandEmittedToo
	}
	state := command.ProcessState
	if state == nil || state.ExitCode() == -1 {
		return "", errTheModelCommandEndedBy
	}
	if state.ExitCode() != 0 {
		return "", fmt.Errorf("%w %d", errTheModelCommandExitedWith, state.ExitCode())
	}
	if !utf8.Valid(captured.kept) {
		return "", errTheModelCommandEmittedNon
	}
	return string(captured.kept), nil
}
