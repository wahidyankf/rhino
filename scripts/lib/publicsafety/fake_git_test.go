package publicsafety_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"

	"github.com/wahidyankf/rhino/scripts/lib/publicsafety"
)

// emptyTreeID stands for the tree that holds nothing.
const emptyTreeID = "0000000000"

// linkMarker starts the tree content of a symbolic link, before its target.
const linkMarker = "\x01link:"

// commit is one commit of a fake repository.
type commit struct {
	id       string
	message  string
	parents  []*commit
	tree     map[string]string
	resolved []string
}

// repository is a fake Git repository over the fake disk.
type repository struct {
	root    string
	commits []*commit
	index   map[string]string
	head    *commit
	broken  bool
	// forgotten names the staged files whose content is lost.
	forgotten map[string]bool
}

// git holds every repository of one world.
type git struct {
	disk         *disk
	repositories map[string]*repository
	failures     map[string]bool
	changes      []byte
	patched      []byte
}

func newGit(files *disk) *git {
	return &git{disk: files, repositories: map[string]*repository{}, failures: map[string]bool{}, changes: nil, patched: nil}
}

// fail answers the injected failure of an operation.
func (g *git) fail(operation string) error {
	if g.failures[operation] {
		return fmt.Errorf("%s: %w", operation, errFake)
	}
	return nil
}

// around returns the repository that holds directory.
func (g *git) around(directory string) (*repository, error) {
	for name := directory; name != "/" && name != "."; name = path.Dir(name) {
		if found := g.repositories[name]; found != nil {
			return found, nil
		}
	}
	return nil, fmt.Errorf("no repository at %s: %w", directory, errFake)
}

// snapshot reads every working file of a repository.
func (g *git) snapshot(repo *repository) map[string]string {
	g.disk.lock.Lock()
	defer g.disk.lock.Unlock()
	tree := map[string]string{}
	for _, name := range g.disk.below(repo.root) {
		if found := g.disk.nodes[name]; found != nil && !found.directory {
			content := string(found.content)
			if found.link {
				content = linkMarker + content
			}
			tree[strings.TrimPrefix(name, repo.root+"/")] = content
		}
	}
	return tree
}

func (g *git) add(repo *repository, message string, tree map[string]string, parents []*commit) *commit {
	id := sha256.Sum256([]byte(fmt.Sprintf("%s %d %s", repo.root, len(repo.commits), message)))
	made := &commit{
		id: hex.EncodeToString(id[:])[:40], message: message, parents: parents, tree: tree, resolved: nil,
	}
	repo.commits = append(repo.commits, made)
	return made
}

func (g *git) find(revision string) (*commit, bool) {
	for _, repo := range g.repositories {
		for _, candidate := range repo.commits {
			if candidate.id == revision {
				return candidate, true
			}
		}
	}
	return nil, false
}

// view is one run's Git, in the directory of its files.
type view struct {
	*git

	files *files
}

func (v view) here(operation string) (*repository, error) {
	if err := v.fail(operation); err != nil {
		return nil, err
	}
	return v.around(v.files.directory)
}

func (v view) Toplevel(_ context.Context, directory string) (string, error) {
	repo, err := v.around(v.files.resolve(directory))
	if err != nil {
		return "", err
	}
	return repo.root, v.fail("Toplevel")
}

// listing ends every name with a zero byte.
func listing(names []string) []byte {
	var out strings.Builder
	for _, name := range names {
		out.WriteString(name + "\x00")
	}
	return []byte(out.String())
}

func (v view) Tracked(context.Context) ([]byte, error) {
	repo, err := v.here("Tracked")
	if err != nil || repo.broken {
		return nil, fmt.Errorf("list: %w", errFake)
	}
	return listing(slices.Sorted(maps.Keys(repo.index))), nil
}

func (v view) Staged(context.Context) ([]byte, error) {
	repo, err := v.here("Staged")
	if err != nil || repo.broken {
		return nil, fmt.Errorf("list: %w", errFake)
	}
	var names []string
	for _, name := range slices.Sorted(maps.Keys(repo.index)) {
		if repo.head == nil {
			names = append(names, name)
			continue
		}
		if before, held := repo.head.tree[name]; !held || before != repo.index[name] {
			names = append(names, name)
		}
	}
	return listing(names), nil
}

func (v view) StagedContent(_ context.Context, name string) ([]byte, error) {
	repo, err := v.here("StagedContent")
	if err != nil {
		return nil, err
	}
	content, held := repo.index[name]
	if !held || repo.forgotten[name] {
		return nil, fmt.Errorf("read the index: %w", errFake)
	}
	return []byte(strings.TrimPrefix(content, linkMarker)), nil
}

func (v view) CurrentRef(context.Context) (string, error) {
	return "main", v.fail("CurrentRef")
}

// ancestors marks a commit and everything behind it.
func ancestors(from *commit, seen map[*commit]bool) {
	if from == nil || seen[from] {
		return
	}
	seen[from] = true
	for _, parent := range from.parents {
		ancestors(parent, seen)
	}
}

func (v view) between(operation, base, head string) ([]*commit, error) {
	repo, err := v.here(operation)
	if err != nil {
		return nil, err
	}
	from, baseFound := v.find(base)
	tip, headFound := v.find(head)
	if !baseFound || !headFound {
		return nil, fmt.Errorf("unknown revision: %w", errFake)
	}
	old, reached := map[*commit]bool{}, map[*commit]bool{}
	ancestors(from, old)
	ancestors(tip, reached)
	var commits []*commit
	for _, candidate := range repo.commits {
		if reached[candidate] && !old[candidate] {
			commits = append(commits, candidate)
		}
	}
	return commits, nil
}

func (v view) Commits(_ context.Context, base, head string) (string, error) {
	commits, err := v.between("Commits", base, head)
	out := make([]string, 0, len(commits))
	for _, each := range commits {
		out = append(out, each.id)
	}
	return strings.Join(out, "\n"), err
}

func (v view) Messages(_ context.Context, base, head string) (string, error) {
	commits, err := v.between("Messages", base, head)
	var out strings.Builder
	for _, each := range commits {
		out.WriteString(each.message + "\n\n")
	}
	return out.String(), err
}

func (v view) EmptyTree(context.Context) (string, error) { return emptyTreeID, v.fail("EmptyTree") }

func (v view) Resolve(_ context.Context, revision string) (string, bool) {
	name, number, _ := strings.Cut(revision, "^")
	found, ok := v.find(name)
	at := map[string]int{"1": 0, "2": 1}[number]
	if !ok || at >= len(found.parents) {
		return "", false
	}
	return found.parents[at].id, true
}

// trees returns what a comparison compares.
func (v view) trees(comparison publicsafety.Comparison) (map[string]string, *commit) {
	after, found := v.find(comparison.Commit)
	if !found {
		return nil, nil
	}
	if comparison.Merge {
		return after.parents[0].tree, after
	}
	before, found := v.find(comparison.Parent)
	if !found {
		return map[string]string{}, after
	}
	return before.tree, after
}

// renamedFrom returns the deleted name whose content moved to name.
func renamedFrom(before, after map[string]string, name string) (string, bool) {
	for _, old := range slices.Sorted(maps.Keys(before)) {
		if _, kept := after[old]; !kept && before[old] == after[name] && before[old] != "" {
			return old, true
		}
	}
	return "", false
}

func (v view) Changes(_ context.Context, comparison publicsafety.Comparison) ([]byte, error) {
	if err := v.fail("Changes"); err != nil {
		return nil, err
	}
	if v.changes != nil {
		return v.changes, nil
	}
	before, made := v.trees(comparison)
	if made == nil {
		return nil, fmt.Errorf("unknown commit: %w", errFake)
	}
	if comparison.Merge {
		return listing(modified(made.resolved)), nil
	}
	return listing(differences(before, made)), nil
}

// modified records each name a merge resolved.
func modified(names []string) []string {
	records := make([]string, 0, len(names))
	for _, name := range names {
		records = append(records, "M", name)
	}
	return records
}

// differences records what made added, changed, or renamed.
func differences(before map[string]string, made *commit) []string {
	var records []string
	for _, name := range slices.Sorted(maps.Keys(made.tree)) {
		content, held := before[name]
		old, renamed := renamedFrom(before, made.tree, name)
		switch {
		case held && content == made.tree[name]:
		case held && strings.HasPrefix(content, linkMarker) != strings.HasPrefix(made.tree[name], linkMarker):
			records = append(records, "T", name)
		case held:
			records = append(records, "M", name)
		case renamed:
			records = append(records, "R100", old, name)
		default:
			records = append(records, "A", name)
		}
	}
	return records
}

// lines splits content, and holds nothing for an empty file.
func lines(content string) []string {
	if content == "" {
		return []string{}
	}
	return strings.Split(strings.TrimSuffix(content, "\n"), "\n")
}

// patch is Git's zero-context patch of one file. A type change is shown as the
// deletion of the old file and then the creation of the new one.
func patch(before, after string) []byte {
	old, wasLink := strings.CutPrefix(before, linkMarker)
	added, isLink := strings.CutPrefix(after, linkMarker)
	if before != "" && wasLink != isLink {
		header := "diff --git a/file b/file\ndeleted file mode 000000\n@@ -1 +0,0 @@\n-" + old +
			"\ndiff --git a/file b/file\nnew file mode 000000\n--- /dev/null\n+++ b/file\n"
		return append([]byte(header), textPatch("", added)...)
	}
	return textPatch(old, added)
}

// textPatch replaces the middle the two texts do not share.
func textPatch(before, after string) []byte {
	if strings.Contains(before+after, "\x00") {
		return []byte("Binary files a/file and b/file differ\n")
	}
	old, added := lines(before), lines(after)
	start := 0
	for start < min(len(old), len(added)) && old[start] == added[start] {
		start++
	}
	kept := 0
	for kept < min(len(old), len(added))-start && old[len(old)-1-kept] == added[len(added)-1-kept] {
		kept++
	}
	var out strings.Builder
	fmt.Fprintf(&out, "@@ -%d +%d,%d @@\n", start+1, start+1, len(added)-start-kept)
	for _, line := range added[start : len(added)-kept] {
		out.WriteString("+" + line + "\n")
	}
	return []byte(out.String())
}

func (v view) Additions(_ context.Context, comparison publicsafety.Comparison, from, into string) ([]byte, error) {
	if err := v.fail("Additions"); err != nil {
		return nil, err
	}
	if v.patched != nil {
		return v.patched, nil
	}
	before, made := v.trees(comparison)
	if made == nil {
		return nil, fmt.Errorf("unknown commit: %w", errFake)
	}
	return patch(before[from], made.tree[into]), nil
}

func (v view) Blob(_ context.Context, revision, name string) ([]byte, error) {
	found, ok := v.find(revision)
	if !ok {
		return nil, fmt.Errorf("unknown commit: %w", errFake)
	}
	return []byte(strings.TrimPrefix(found.tree[name], linkMarker)), v.fail("Blob")
}
