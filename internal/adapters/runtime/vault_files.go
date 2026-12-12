package runtime

import (
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"

	"github.com/wahidyankf/rhino/internal/application"
)

// DiskVaultFileStore is the write boundary only env pull holds. It writes one
// declared file through a temporary file beside the target: the temporary file
// takes the declared mode, is synced, and is renamed over the target, so the
// target is either the old bytes or the new ones, never a mix. A link on the
// path refuses the write, checked component by component and never followed.
// A failed write removes its temporary file and leaves the target as it was.
type DiskVaultFileStore struct {
	// fail, when set, is asked before each step of a write, and a non-nil answer
	// fails that step as if the operating system had. It is a test seam only; the
	// product never sets it.
	fail func(step string) error
}

// The steps of one write, in order. A test names one to fail it.
const (
	stepStage         = "stage"
	stepWrite         = "write"
	stepChmod         = "chmod"
	stepSync          = "sync"
	stepClose         = "close"
	stepRename        = "rename"
	stepSyncDirectory = "sync-directory"
)

// Write installs file under root. It refuses an existing target unless
// file.Replace is set, and a target that is a directory always.
func (s DiskVaultFileStore) Write(root string, file application.VaultFile) (err error) {
	target, err := prepareVaultTarget(root, file)
	if err != nil {
		return err
	}
	parent := filepath.Dir(target)
	if stepErr := s.step(stepStage); stepErr != nil {
		return fmt.Errorf("%w `%s`: %s", errCannotStage, file.Path, stepErr.Error())
	}
	staged, err := hostFiles.CreateTemp(parent, ".rhino-vault-*")
	if err != nil {
		return fmt.Errorf("%w `%s`: %s", errCannotStage, file.Path, err.Error())
	}
	stagedName := staged.Name()
	installed := false
	defer func() {
		if !installed {
			err = finishStagedFile(err, stagedName)
		}
	}()
	if err := s.closeStaged(staged, file); err != nil {
		return err
	}
	if err := s.step(stepRename); err != nil {
		return fmt.Errorf("%w `%s`: %s", errCannotInstall, file.Path, err.Error())
	}
	if err := hostFiles.Rename(stagedName, target); err != nil {
		return fmt.Errorf("%w `%s`: %s", errCannotInstall, file.Path, err.Error())
	}
	installed = true
	if err := s.step(stepSyncDirectory); err != nil {
		return fmt.Errorf("%w %s: %s", errCannotSync, filepath.Base(parent), err.Error())
	}
	return syncDirectory(parent)
}

// prepareVaultTarget checks the target path and creates its parent. A
// directory there refuses, and so does an existing file the write may not
// replace.
func prepareVaultTarget(root string, file application.VaultFile) (string, error) {
	if environmentErr := environmentRoot(root); environmentErr != nil {
		return "", environmentErr
	}
	if !isNormalPath(file.Path) {
		return "", fmt.Errorf("%w `%s`", errInvalidTarget, file.Path)
	}
	if ensureErr := ensureEnvironmentPathIsSafe(root, file.Path); ensureErr != nil {
		return "", ensureErr
	}
	target := filepath.Join(root, filepath.FromSlash(file.Path))
	if mkdirErr := hostFiles.MkdirAll(filepath.Dir(target), privateDirectoryMode); mkdirErr != nil {
		return "", fmt.Errorf("%w `%s`: %s", errCannotCreateTheParentOf, file.Path, mkdirErr.Error())
	}
	if info, lstatErr := hostFiles.Lstat(target); lstatErr == nil {
		if info.IsDir() {
			return "", fmt.Errorf("`%s` %w", file.Path, errIsADirectory)
		}
		if !file.Replace {
			return "", fmt.Errorf("`%s` %w", file.Path, errAlreadyExists)
		}
	}
	return target, nil
}

// closeStaged writes the staged file's contents and closes it.
func (s DiskVaultFileStore) closeStaged(staged stagedFile, file application.VaultFile) error {
	if err := s.stageContents(staged, file); err != nil {
		return errors.Join(err, staged.Close())
	}
	if err := s.step(stepClose); err != nil {
		return errors.Join(fmt.Errorf("%w `%s`: %s", errCannotClose, file.Path, err.Error()), staged.Close())
	}
	if err := staged.Close(); err != nil {
		return fmt.Errorf("%w `%s`: %s", errCannotClose, file.Path, err.Error())
	}
	return nil
}

// stageContents writes the bytes, sets the mode, and syncs the temporary file.
func (s DiskVaultFileStore) stageContents(staged stagedFile, file application.VaultFile) error {
	if err := s.step(stepWrite); err != nil {
		return fmt.Errorf("%w `%s`: %s", errCannotWrite, file.Path, err.Error())
	}
	if _, err := staged.Write(file.Contents); err != nil {
		return fmt.Errorf("%w `%s`: %s", errCannotWrite, file.Path, err.Error())
	}
	if err := s.step(stepChmod); err != nil {
		return fmt.Errorf("%w `%s`: %s", errCannotSetTheModeOf, file.Path, err.Error())
	}
	if err := staged.Chmod(fs.FileMode(file.Mode)); err != nil {
		return fmt.Errorf("%w `%s`: %s", errCannotSetTheModeOf, file.Path, err.Error())
	}
	if err := s.step(stepSync); err != nil {
		return fmt.Errorf("%w `%s`: %s", errCannotSync, file.Path, err.Error())
	}
	if err := staged.Sync(); err != nil {
		return fmt.Errorf("%w `%s`: %s", errCannotSync, file.Path, err.Error())
	}
	return nil
}

// step asks the test seam, when one is set, whether this step fails.
func (s DiskVaultFileStore) step(name string) error {
	if s.fail == nil {
		return nil
	}
	return s.fail(name)
}

// syncDirectory makes the rename durable by syncing the directory that holds it.
func syncDirectory(directory string) error {
	handle, err := hostFiles.Open(directory)
	if err != nil {
		return fmt.Errorf("%w %s to sync it: %s", errCannotOpen, filepath.Base(directory), err.Error())
	}
	if err := handle.Sync(); err != nil {
		return errors.Join(fmt.Errorf("%w %s: %s", errCannotSync, filepath.Base(directory), err.Error()), handle.Close())
	}
	return handle.Close()
}
