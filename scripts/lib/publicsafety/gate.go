package publicsafety

import (
	"context"
	"path"
	"regexp"
	"strings"
)

const (
	errNoRepository   scanError = "not inside a Git repository"
	errNoLeaf         scanError = "the leaf wrapper is missing or not executable"
	errSurfaceUnset   scanError = "RHINO_GATE_SURFACE is unset"
	errSurfaceUnknown scanError = "RHINO_GATE_SURFACE is not a known surface"
	errHalfRange      scanError = "a range needs both PUBLIC_SAFETY_BASE and PUBLIC_SAFETY_HEAD"
	errIndexRange     scanError = "pre-commit screens the index, not a range"
	errNotCommit      scanError = "range input is not a commit ID"
	errListCommits    scanError = "cannot list the range's commits"
	errEmptyTree      scanError = "cannot resolve the empty tree"
	errMessages       scanError = "cannot read the range's messages"
	errRangeStage     scanError = "cannot create a staging directory"
	errListChanges    scanError = "cannot list a commit's changes"
	errStageAdditions scanError = "cannot stage a commit's additions"
	errReadAdditions  scanError = "cannot read a commit's additions"
	errReadBinary     scanError = "cannot read a binary addition"
	errNoRef          scanError = "cannot name the current branch"
)

// The surfaces a lifecycle dispatcher names.
const (
	preCommit   = "pre-commit"
	prePush     = "pre-push"
	pullRequest = "pull-request"
)

// shortCommit is how much of a commit ID a finding names.
const shortCommit = 12

// gateRequest is what the lifecycle surface asks to be screened. A range is
// set only when both of its ends are.
type gateRequest struct {
	surface string
	base    string
	head    string
}

// gateInput reads the surface and the range from the environment. A range is
// declared whole or not at all: half of one would screen a narrower subject
// than the caller asked for.
func gateInput(getenv func(string) string) (gateRequest, error) {
	asked := gateRequest{
		surface: getenv("RHINO_GATE_SURFACE"),
		base:    getenv("PUBLIC_SAFETY_BASE"),
		head:    getenv("PUBLIC_SAFETY_HEAD"),
	}
	switch asked.surface {
	case preCommit, prePush, pullRequest:
	case "":
		return gateRequest{}, errSurfaceUnset
	default:
		return gateRequest{}, errSurfaceUnknown
	}
	if asked.base == "" && asked.head == "" {
		return asked, nil
	}
	if asked.base == "" || asked.head == "" {
		return gateRequest{}, errHalfRange
	}
	if asked.surface == preCommit {
		return gateRequest{}, errIndexRange
	}
	return asked, nil
}

// gate is the repository's own gate: it decides what is outbound at a
// lifecycle surface, and the screen decides whether any of it is prohibited.
func gate(ctx context.Context, dependencies Dependencies, home string) int {
	root, err := dependencies.Listing.Toplevel(ctx, home)
	if err != nil {
		return refuse(dependencies, errNoRepository)
	}
	if !dependencies.Files.Executable(home + "/public-safety.sh") {
		return refuse(dependencies, errNoLeaf)
	}
	asked, err := gateInput(dependencies.Getenv)
	if err != nil {
		return refuse(dependencies, err)
	}
	dependencies.Files.Enter(root)
	run := &gateRun{home: home, root: root, Dependencies: dependencies}
	status, err := run.surface(ctx, asked)
	switch {
	// A screen that refused has already said why, and says it once.
	case err == nil && status == statusScanError:
		return status
	case ctx.Err() != nil:
		return refuse(dependencies, errInterrupted)
	case err != nil:
		return refuse(dependencies, err)
	default:
		return status
	}
}

// gateRun is one run of the gate inside the repository at root.
type gateRun struct {
	Dependencies

	home string
	root string
}

// screenInputs screens explicit or derived inputs on one surface.
func (g *gateRun) screenInputs(ctx context.Context, surface string, arguments ...string) int {
	return screen(ctx, g.Dependencies, g.home, append([]string{optionSurface, surface}, arguments...))
}

// surface screens what is outbound at the asked surface. A status other than
// clean ends the gate; a screen has already printed why.
func (g *gateRun) surface(ctx context.Context, asked gateRequest) (int, error) {
	if asked.base != "" {
		status, err := g.screenRange(ctx, asked.base, asked.head)
		if err != nil || status != statusClean {
			return status, err
		}
		return report{}.answer(g.Dependencies, "[public-safety] "+asked.surface+" range: clean"), nil
	}
	var status int
	switch asked.surface {
	case preCommit:
		// Only what this commit adds. The screen lists the staged files itself.
		status = g.screenInputs(ctx, surfaceDiff)
	case prePush:
		// The tracked tree and the branch name that is about to appear.
		status = g.screenInputs(ctx, surfaceBaseline)
		if status == statusClean {
			ref, err := g.Listing.CurrentRef(ctx)
			if err != nil {
				return statusScanError, errNoRef
			}
			status = g.screenInputs(ctx, surfaceRef, optionText, ref)
		}
	default:
		// A hosted runner publishes its logs, so its checked-out tree is
		// outbound again.
		status = g.screenInputs(ctx, surfaceBaseline)
	}
	if status != statusClean {
		return status, nil
	}
	return report{}.answer(g.Dependencies, "[public-safety] "+asked.surface+": clean"), nil
}

// rangeCommits returns the commits of a range and the empty tree, after it has
// screened the range's messages.
func (g *gateRun) rangeCommits(ctx context.Context, base, head string) ([]string, string, string, error) {
	commitID := regexp.MustCompile(`^[0-9a-fA-F]{7,64}$`)
	if !commitID.MatchString(base) || !commitID.MatchString(head) {
		return nil, "", "", errNotCommit
	}
	commits, err := g.History.Commits(ctx, base, head)
	if err != nil {
		return nil, "", "", errListCommits
	}
	emptyTree, err := g.History.EmptyTree(ctx)
	if err != nil {
		return nil, "", "", errEmptyTree
	}
	messages, err := g.History.Messages(ctx, base, head)
	if err != nil {
		return nil, "", "", errMessages
	}
	return strings.Fields(commits), emptyTree, strings.TrimRight(messages, "\n"), nil
}

// screenRange screens every commit of the range on its own. History keeps what
// a later commit deletes, so each commit contributes its message and only the
// lines it added, staged as <commit>/<path> outside the repository. Content the
// range did not touch is not screened again.
func (g *gateRun) screenRange(ctx context.Context, base, head string) (int, error) {
	commits, emptyTree, messages, err := g.rangeCommits(ctx, base, head)
	if err != nil {
		return statusScanError, err
	}
	// Messages are outbound text in their own right. A rebase or an amend can
	// produce a commit that no commit-msg hook saw.
	if status := g.screenInputs(ctx, surfaceCommit, optionText, messages); status != statusClean {
		return status, nil
	}
	work, err := g.Files.MakeTemporary(temporaryRoot(g.Dependencies), "rhino-public-safety-range.*")
	if err != nil {
		return statusScanError, errRangeStage
	}
	status, err := g.screenAdditions(ctx, work, emptyTree, commits)
	if g.Files.RemoveAll(work) != nil && err == nil && status == statusClean {
		return statusScanError, errNoCleanup
	}
	return status, err
}

// screenAdditions stages every commit's additions under work and screens them.
func (g *gateRun) screenAdditions(ctx context.Context, work, emptyTree string, commits []string) (int, error) {
	history := work + "/history"
	var arguments []string
	for _, commit := range commits {
		staged, err := g.stageCommit(ctx, history, emptyTree, commit)
		if err != nil {
			return statusScanError, err
		}
		for _, label := range staged {
			arguments = append(arguments, optionFile, label)
		}
	}
	// A range that adds no file has nothing more to screen.
	if len(arguments) == 0 {
		return statusClean, nil
	}
	g.Files.Enter(history)
	defer g.Files.Enter(g.root)
	return g.screenInputs(ctx, surfaceDiff, arguments...), nil
}

// compare names what commit is compared with. A merge contributes only what it
// resolved beyond the automatic merge.
func (g *gateRun) compare(ctx context.Context, emptyTree, commit string) Comparison {
	if _, merge := g.History.Resolve(ctx, commit+"^2"); merge {
		return Comparison{Commit: commit, Parent: "", Merge: true}
	}
	parent, found := g.History.Resolve(ctx, commit+"^1")
	if !found {
		parent = emptyTree
	}
	return Comparison{Commit: commit, Parent: parent, Merge: false}
}

// stageCommit stages what one commit added and returns the staged names.
func (g *gateRun) stageCommit(ctx context.Context, history, emptyTree, commit string) ([]string, error) {
	comparison := g.compare(ctx, emptyTree, commit)
	listing, err := g.History.Changes(ctx, comparison)
	if err != nil {
		return nil, errListChanges
	}
	changes, err := parseChanges(listing)
	if err != nil {
		return nil, err
	}
	short := commit[:min(shortCommit, len(commit))]
	var staged []string
	for _, changed := range changes {
		label := short + "/" + changed.to
		// An empty addition is still a name this commit publishes.
		if err := g.stageFile(ctx, comparison, changed, history+"/"+label); err != nil {
			return nil, err
		}
		staged = append(staged, label)
	}
	return staged, nil
}

// stageFile writes the additions of one file to the staged file out.
func (g *gateRun) stageFile(ctx context.Context, comparison Comparison, changed change, out string) error {
	if err := g.Files.MakeDirectories(path.Dir(out)); err != nil {
		return errStageAdditions
	}
	patch, err := g.History.Additions(ctx, comparison, changed.from, changed.to)
	if err != nil {
		return errReadAdditions
	}
	content, binary := addedLines(patch)
	unwritten := errStageAdditions
	if binary {
		unwritten = errReadBinary
		content, err = g.History.Blob(ctx, comparison.Commit, changed.to)
		if err != nil {
			return errReadBinary
		}
	}
	if err := g.Files.Write(out, content); err != nil {
		return unwritten
	}
	return nil
}
