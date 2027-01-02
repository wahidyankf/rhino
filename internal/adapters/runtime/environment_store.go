// The environment store and its file transaction.

package runtime

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/wahidyankf/rhino/internal/application"
)

// DiskEnvironmentStore is the only write boundary environment init, backup,
// and restore hold. It stages every byte before installing, and preserves an
// overwritten target until its replacement is durable.
type DiskEnvironmentStore struct{}

// Create installs declared targets that do not exist yet.
func (DiskEnvironmentStore) Create(root string, files []application.EnvironmentFile) error {
	seen := make(map[string]bool, len(files))
	contents := make(map[string]string, len(files))
	for _, file := range files {
		if seen[file.Path] {
			return fmt.Errorf("%w `%s`", errDuplicateEnvironmentTarget, file.Path)
		}
		seen[file.Path] = true
		contents[file.Path] = file.Contents
	}
	return installEnvironmentFiles(root, contents)
}

// Restore installs declared targets, replacing existing ones only when each
// file was planned with replacement authorized.
func (DiskEnvironmentStore) Restore(root string, files []application.EnvironmentRestoreFile) error {
	desired := make(map[string]restoreDesired, len(files))
	for _, file := range files {
		if _, ok := desired[file.Path]; ok {
			return fmt.Errorf("%w `%s`", errDuplicateEnvironmentTarget, file.Path)
		}
		desired[file.Path] = restoreDesired{contents: file.Contents, replace: file.Replace}
	}
	return restoreEnvironmentFiles(root, desired)
}

// restoreDesired is one staged restore: the backup bytes and whether an
// existing target may be replaced by them.
type restoreDesired struct {
	contents string
	replace  bool
}

func environmentRoot(root string) error {
	info, err := hostFiles.Lstat(root)
	if err != nil {
		return fmt.Errorf("%w: %s", errCannotInspectEnvironmentRoot, err.Error())
	}
	if !info.IsDir() || info.Mode()&fs.ModeSymlink != 0 {
		return errTheRepositoryRootIsNot
	}
	return nil
}

func installEnvironmentFiles(root string, files map[string]string) (err error) {
	ordered, err := orderedEnvironmentTargets(root, files)
	if err != nil {
		return err
	}
	stage, err := hostFiles.MkdirTemp(root, ".rhino-environment-transaction-*")
	if err != nil {
		return fmt.Errorf("%w: %s", errCannotStageEnvironmentTransaction, err.Error())
	}
	defer func() { err = finishStage(err, stage) }()
	for _, path := range ordered {
		if err := stageEnvironmentFile(stage, path, files[path]); err != nil {
			return err
		}
	}
	var installed []string
	for _, path := range ordered {
		if err := installEnvironmentFile(root, stage, path); err != nil {
			return failWithRollback(err, removeEnvironmentFiles(root, installed))
		}
		installed = append(installed, path)
	}
	return nil
}

// installEnvironmentFile moves one staged file to a target that must not
// exist yet.
func installEnvironmentFile(root, stage, path string) error {
	target := filepath.Join(root, filepath.FromSlash(path))
	if err := hostFiles.MkdirAll(filepath.Dir(target), directoryMode); err != nil {
		return fmt.Errorf("%w `%s`: %s", errCannotCreateEnvironmentParent, path, err.Error())
	}
	if err := ensureEnvironmentPathIsSafe(root, path); err != nil {
		return err
	}
	if _, err := hostFiles.Lstat(target); err == nil {
		return fmt.Errorf("%w `%s` already exists", errEnvironmentTarget, path)
	}
	if err := hostFiles.Rename(filepath.Join(stage, filepath.FromSlash(path)), target); err != nil {
		return fmt.Errorf("%w `%s`: %s", errCannotInstallEnvironmentTarget, path, err.Error())
	}
	return nil
}

func restoreEnvironmentFiles(root string, files map[string]restoreDesired) (err error) {
	ordered, err := orderedEnvironmentTargets(root, files)
	if err != nil {
		return err
	}
	stage, err := hostFiles.MkdirTemp(root, ".rhino-environment-transaction-*")
	if err != nil {
		return fmt.Errorf("%w: %s", errCannotStageEnvironmentTransaction, err.Error())
	}
	defer func() { err = finishStage(err, stage) }()
	desired := filepath.Join(stage, "desired")
	if err := hostFiles.Mkdir(desired, directoryMode); err != nil {
		return fmt.Errorf("%w: %s", errCannotStageEnvironmentRestore, err.Error())
	}
	for _, path := range ordered {
		if err := stageEnvironmentFile(desired, path, files[path].contents); err != nil {
			return err
		}
	}
	backups := filepath.Join(stage, "backups")
	if err := hostFiles.Mkdir(backups, directoryMode); err != nil {
		return fmt.Errorf("%w: %s", errCannotPrepareEnvironmentRollback, err.Error())
	}
	restore := &environmentRestore{root: root, desired: desired, backups: backups, files: files, done: nil}
	for index, path := range ordered {
		if err := restore.install(index, path); err != nil {
			return err
		}
	}
	return nil
}

// orderedEnvironmentTargets checks the environment root, and returns the
// target paths in order once every one is a normal path.
func orderedEnvironmentTargets[V any](root string, files map[string]V) ([]string, error) {
	if environmentErr := environmentRoot(root); environmentErr != nil {
		return nil, environmentErr
	}
	ordered := slices.Sorted(maps.Keys(files))
	for _, path := range ordered {
		if !isNormalPath(path) {
			return nil, fmt.Errorf("%w `%s`", errInvalidEnvironmentTarget, path)
		}
	}
	return ordered, nil
}

// environmentRestore installs staged environment files, preserving each
// target it replaces so a failure can roll every install back.
type environmentRestore struct {
	root    string
	desired string
	backups string
	files   map[string]restoreDesired
	done    []restoredTarget
}

// restoredTarget is one installed target and the backup of what it
// replaced, if anything.
type restoredTarget struct {
	target string
	backup string
}

// rollback removes every installed target, newest first, and returns each
// backup.
func (restore *environmentRestore) rollback() error {
	var failures []error
	for _, done := range slices.Backward(restore.done) {
		failures = append(failures, hostFiles.Remove(done.target))
		if done.backup != "" {
			failures = append(failures, hostFiles.Rename(done.backup, done.target))
		}
	}
	return errors.Join(failures...)
}

// install installs one staged file. A target that is a link or a
// directory, or that exists when the restore may not replace it, rolls the
// restore back.
func (restore *environmentRestore) install(index int, path string) error {
	target := filepath.Join(restore.root, filepath.FromSlash(path))
	if err := hostFiles.MkdirAll(filepath.Dir(target), directoryMode); err != nil {
		return failWithRollback(fmt.Errorf("%w `%s`: %s", errCannotCreateEnvironmentParent, path, err.Error()), restore.rollback())
	}
	if err := ensureEnvironmentPathIsSafe(restore.root, path); err != nil {
		return failWithRollback(err, restore.rollback())
	}
	backup, err := restore.preserve(index, path, target)
	if err != nil {
		return failWithRollback(err, restore.rollback())
	}
	if err := hostFiles.Rename(filepath.Join(restore.desired, filepath.FromSlash(path)), target); err != nil {
		var undo error
		if backup != "" {
			undo = hostFiles.Rename(backup, target)
		}
		return failWithRollback(fmt.Errorf("%w `%s`: %s", errCannotRestoreEnvironmentTarget, path, err.Error()),
			errors.Join(undo, restore.rollback()))
	}
	restore.done = append(restore.done, restoredTarget{target: target, backup: backup})
	return nil
}

// preserve moves an existing target aside and names its backup; a target
// that is absent needs none.
func (restore *environmentRestore) preserve(index int, path, target string) (string, error) {
	info, err := hostFiles.Lstat(target)
	if err == nil {
		return restore.preserveExisting(index, path, target, info)
	}
	return "", nil
}

// preserveExisting moves an existing regular target aside, when the restore
// may replace it.
func (restore *environmentRestore) preserveExisting(index int, path, target string, info fs.FileInfo) (string, error) {
	if info.Mode()&fs.ModeSymlink != 0 || info.IsDir() {
		return "", fmt.Errorf("environment target `%s` %w", path, errIsNotARegularNon)
	}
	if !restore.files[path].replace {
		return "", fmt.Errorf("%w `%s` already exists", errEnvironmentTarget, path)
	}
	backup := filepath.Join(restore.backups, strconv.Itoa(index))
	if err := hostFiles.Rename(target, backup); err != nil {
		return "", fmt.Errorf("%w `%s`: %s", errCannotPreserveEnvironmentTarget, path, err.Error())
	}
	return backup, nil
}

func stageEnvironmentFile(stage, path, contents string) error {
	staged := filepath.Join(stage, filepath.FromSlash(path))
	if err := hostFiles.MkdirAll(filepath.Dir(staged), directoryMode); err != nil {
		return fmt.Errorf("%w `%s`: %s", errCannotStageEnvironmentTarget, path, err.Error())
	}
	file, err := hostFiles.OpenFile(staged, os.O_WRONLY|os.O_CREATE|os.O_EXCL, privateFileMode)
	if err != nil {
		return fmt.Errorf("%w `%s`: %s", errCannotCreateEnvironmentStage, path, err.Error())
	}
	if _, err := file.WriteString(contents); err != nil {
		return errors.Join(fmt.Errorf("%w `%s`: %s", errCannotWriteEnvironmentStage, path, err.Error()), file.Close())
	}
	if err := file.Sync(); err != nil {
		return errors.Join(fmt.Errorf("%w `%s`: %s", errCannotSyncEnvironmentStage, path, err.Error()), file.Close())
	}
	return file.Close()
}

func removeEnvironmentFiles(root string, installed []string) error {
	var failures []error
	for _, i := range slices.Backward(installed) {
		if err := hostFiles.Remove(filepath.Join(root, filepath.FromSlash(i))); err != nil {
			failures = append(failures, err)
		}
	}
	return errors.Join(failures...)
}

// ensureEnvironmentPathIsSafe refuses a target crossing a filesystem link,
// checked component by component from the link itself, never by following it.
func ensureEnvironmentPathIsSafe(root, relative string) error {
	current := root
	for segment := range strings.SplitSeq(relative, "/") {
		current = filepath.Join(current, segment)
		if info, err := hostFiles.Lstat(current); err == nil && info.Mode()&fs.ModeSymlink != 0 {
			return fmt.Errorf("environment target `%s` %w", relative, errCrossesASymbolicLink)
		}
	}
	return nil
}

func isNormalPath(path string) bool {
	trimmed := strings.Trim(path, "/")
	if trimmed == "" {
		return false
	}
	for segment := range strings.SplitSeq(trimmed, "/") {
		if segment == "" || segment == "." || segment == ".." || strings.ContainsRune(segment, '\\') {
			return false
		}
	}
	return true
}
