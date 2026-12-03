package cli

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/wahidyankf/rhino/internal/application"
)

func unitFileDeleted(ctx context.Context, rel string) error {
	w, err := unitWorldFrom(ctx)
	if err != nil {
		return err
	}
	location, err := w.repoPath(rel)
	if err != nil {
		return err
	}
	if _, ok := w.files.lstat(location); !ok {
		return fmt.Errorf("%s does not exist", rel)
	}
	w.files.removeAll(location)
	return nil
}

// unitNoteFileIdentity remembers the entry at a path. A write replaces the entry, so the same pointer later means
// the file was left alone.
func unitNoteFileIdentity(ctx context.Context, rel string) error {
	w, err := unitWorldFrom(ctx)
	if err != nil {
		return err
	}
	location, err := w.repoPath(rel)
	if err != nil {
		return err
	}
	entry, ok := w.files.lstat(location)
	if !ok {
		return fmt.Errorf("%s does not exist", rel)
	}
	if w.identities == nil {
		w.identities = map[string]*memEntry{}
	}
	w.identities[rel] = entry
	return nil
}

func unitFileWasNotRewritten(ctx context.Context, rel string) error {
	w, err := unitWorldFrom(ctx)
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
	if after, ok := w.files.lstat(location); !ok || after != before {
		return fmt.Errorf("%s was rewritten", rel)
	}
	return nil
}

// unitCommittedAndFreshlyCloned is the in-memory form of a commit followed by a fresh clone: every ignored file is
// gone, and the index tracks every file that remains. It reads the root .gitignore as the scenarios write it: a
// directory prefix ending in "/", or a glob.
func unitCommittedAndFreshlyCloned(ctx context.Context) error {
	w, err := unitWorldFrom(ctx)
	if err != nil {
		return err
	}
	patterns := strings.Fields(w.workingContent(".gitignore"))
	w.ensureGit()
	w.git.resetIndex()
	for _, rel := range newMemTree(w.files, unitRepo, w.git).Files() {
		ignored := false
		for _, pattern := range patterns {
			matched, err := application.Match(pattern, rel)
			if err != nil {
				return err
			}
			if matched || (strings.HasSuffix(pattern, "/") && strings.HasPrefix(rel, pattern)) {
				ignored = true
				break
			}
		}
		if ignored {
			w.files.removeAll(unitRepo + "/" + rel)
			continue
		}
		w.git.setIndex(rel, w.workingContent(rel))
	}
	return nil
}
