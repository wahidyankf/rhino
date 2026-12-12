package cli

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/wahidyankf/rhino/internal/application"
)

func unitFileDeleted(ctx context.Context, rel string) error {
	unitWorld, err := unitWorldFrom(ctx)
	if err != nil {
		return err
	}
	location, err := unitWorld.repoPath(rel)
	if err != nil {
		return err
	}
	if _, ok := unitWorld.files.lstat(location); !ok {
		return fmt.Errorf("%s does not exist", rel)
	}
	unitWorld.files.removeAll(location)
	return nil
}

// unitNoteFileIdentity remembers the entry at a path. A write replaces the entry, so the same pointer later means
// the file was left alone.
func unitNoteFileIdentity(ctx context.Context, rel string) error {
	unitWorld, err := unitWorldFrom(ctx)
	if err != nil {
		return err
	}
	location, err := unitWorld.repoPath(rel)
	if err != nil {
		return err
	}
	entry, ok := unitWorld.files.lstat(location)
	if !ok {
		return fmt.Errorf("%s does not exist", rel)
	}
	if unitWorld.identities == nil {
		unitWorld.identities = map[string]*memEntry{}
	}
	unitWorld.identities[rel] = entry
	return nil
}

func unitFileWasNotRewritten(ctx context.Context, rel string) error {
	unitWorld, err := unitWorldFrom(ctx)
	if err != nil {
		return err
	}
	before, noted := unitWorld.identities[rel]
	if !noted {
		return errors.New("no identity was noted for " + rel)
	}
	location, err := unitWorld.repoPath(rel)
	if err != nil {
		return err
	}
	if after, ok := unitWorld.files.lstat(location); !ok || after != before {
		return fmt.Errorf("%s was rewritten", rel)
	}
	return nil
}

// unitCommittedAndFreshlyCloned is the in-memory form of a commit followed by a fresh clone: every ignored file is
// gone, and the index tracks every file that remains. It reads the root .gitignore as the scenarios write it: a
// directory prefix ending in "/", or a glob.
func unitCommittedAndFreshlyCloned(ctx context.Context) error {
	unitWorld, err := unitWorldFrom(ctx)
	if err != nil {
		return err
	}
	patterns := strings.Fields(unitWorld.workingContent(".gitignore"))
	unitWorld.ensureGit()
	unitWorld.git.resetIndex()
	for _, rel := range newMemTree(unitWorld.files, unitRepo, unitWorld.git).Files() {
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
			unitWorld.files.removeAll(unitRepo + "/" + rel)
			continue
		}
		unitWorld.git.setIndex(rel, unitWorld.workingContent(rel))
	}
	return nil
}
