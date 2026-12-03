package bdd

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// repositoryFileDeleted removes one repository file the scenario or a generation wrote.
func repositoryFileDeleted(ctx context.Context, rel string) error {
	w, err := stepWorld(ctx)
	if err != nil {
		return err
	}
	location, err := w.repoPath(rel)
	if err != nil {
		return err
	}
	return os.Remove(location)
}

// noteFileIdentity remembers which file sits at a path, so a later step can tell whether it was replaced.
func noteFileIdentity(ctx context.Context, rel string) error {
	w, err := stepWorld(ctx)
	if err != nil {
		return err
	}
	location, err := w.repoPath(rel)
	if err != nil {
		return err
	}
	info, err := os.Lstat(location)
	if err != nil {
		return err
	}
	if w.identities == nil {
		w.identities = map[string]os.FileInfo{}
	}
	w.identities[rel] = info
	return nil
}

// fileWasNotRewritten fails when the path now holds a different file or a later modification.
func fileWasNotRewritten(ctx context.Context, rel string) error {
	w, err := stepWorld(ctx)
	if err != nil {
		return err
	}
	before, noted := w.identities[rel]
	if !noted {
		return errors.New("no identity was noted for " + rel)
	}
	location, err := w.repoPath(rel)
	if err != nil {
		return err
	}
	after, err := os.Lstat(location)
	if err != nil {
		return err
	}
	if !os.SameFile(before, after) || !before.ModTime().Equal(after.ModTime()) {
		return fmt.Errorf("%s was rewritten", rel)
	}
	return nil
}

// committedAndFreshlyCloned commits everything Git does not ignore, then continues the scenario in a fresh clone, so
// the clone holds no ignored file.
func committedAndFreshlyCloned(ctx context.Context) error {
	w, err := stepWorld(ctx)
	if err != nil {
		return err
	}
	if err := w.ensureGit(ctx); err != nil {
		return err
	}
	if _, err := w.gitRun(ctx, "", nil, "add", "--all"); err != nil {
		return err
	}
	if _, err := w.gitRun(ctx, "", nil, "commit", "-q", "--allow-empty", "-m", "rhino bdd fixture"); err != nil {
		return err
	}
	clone := filepath.Join(w.dir, "clone")
	if _, err := w.gitRun(ctx, "", nil, "clone", "-q", w.repo, clone); err != nil {
		return err
	}
	w.repo = clone
	return nil
}
