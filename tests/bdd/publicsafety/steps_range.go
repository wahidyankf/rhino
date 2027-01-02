package publicsafety

import (
	"errors"
	"fmt"

	"github.com/wahidyankf/rhino/tests/bdd/vault"
)

const (
	rangeRepository = "repo"
	rangeHome       = rangeRepository + "/scripts/public-safety"
	shortCommit     = 12
)

// rangeHistory is the history the range scenario builds.
type rangeHistory struct {
	program string
	base    string
	clean   string
	adds    string
	leaky   string
}

// rangeBindings are the steps of a pushed range.
func rangeBindings() []vault.Binding {
	return []vault.Binding{
		bind(`^a range one of whose commits adds a maintainer home path that a later commit deletes$`, leakyRange),
		bind(`^the range is screened at pre-push or on a pull request$`, screenRange),
		bind(`^it exits 1 and names the commit, the file, and the line$`, namesCommit),
		bind(`^each commit message in the range is screened$`, screensMessages),
		bind(`^content the range did not add is not screened again$`, keepsAdopted),
		bind(`^a merge contributes only what it resolved beyond the automatic merge$`, mergeResolution),
		bind(`^a range missing its base or its head is a scan error$`, halfRange),
		bind(
			`^a committed symbolic link, and a staged regular file in its place that carries a private shape$`,
			typeChange),
		bind(`^the staged change and then the range that commits it are screened$`, screenTypeChange),
		bind(`^both screens exit 1 and name the file and the line$`, bothNameTheFile),
	}
}

// homePath is assembled at run time so that no tracked file carries it.
func homePath() string { return "/" + "Users" + "/" + SyntheticName + "/notes" }

// gateRepository creates a repository that holds the gate's home directory.
func gateRepository(driver Driver) (string, error) {
	shipped, err := ShippedShapes()
	if err != nil {
		return "", err
	}
	if made := driver.Init(rangeRepository); made != nil {
		return "", made
	}
	if written := driver.Write(rangeHome+"/"+shapesFile, shipped); written != nil {
		return "", written
	}
	program, err := driver.Scanner(ScannerNormal)
	if err != nil {
		return "", err
	}
	return program, driver.InstallScanner(program, rangeHome+"/public-safety.sh")
}

// gateCall runs the gate at surface, over a range when base or head is named.
func gateCall(program, surface, base, head string) Call {
	return Call{
		Gate: true, Directory: rangeRepository, Arguments: nil,
		Environment: map[string]string{
			scannerVariable:      program,
			"RHINO_GATE_SURFACE": surface,
			"PUBLIC_SAFETY_BASE": base,
			"PUBLIC_SAFETY_HEAD": head,
		},
	}
}

// leakyRange builds: a base that already holds the path, a portable change, a
// commit that adds the path, and a commit that deletes it again.
func leakyRange(current *scenario) error {
	program, err := gateRepository(current.driver)
	if err != nil {
		return err
	}
	current.ranges.program = program
	kept := "kept from before adoption: " + homePath() + "\n"
	portable := "see ~/notes for details\n"
	commits := []struct {
		message string
		files   map[string]string
		id      *string
	}{
		{"base", map[string]string{"old.md": kept + "second line\n"}, &current.ranges.base},
		{"portable change", map[string]string{"old.md": kept + "edited second line\n", scratchFile: portable}, &current.ranges.clean},
		{"add scratch", map[string]string{scratchFile: portable + "scratch " + homePath() + "\n"}, &current.ranges.adds},
		{"drop scratch", map[string]string{scratchFile: portable}, &current.ranges.leaky},
	}
	for _, commit := range commits {
		*commit.id, err = current.driver.Commit(rangeRepository, commit.message, commit.files)
		if err != nil {
			return err
		}
	}
	return nil
}

func screenRange(current *scenario) error {
	for _, surface := range []string{prePush, pullRequest} {
		current.add(gateCall(current.ranges.program, surface, current.ranges.base, current.ranges.leaky), "finding maintainer-path")
	}
	return runPending(current)
}

func namesCommit(current *scenario) error {
	want := findingOf(current.ranges.adds[:shortCommit], scratchFile, 2)
	return current.each(func(ran expectation) error {
		if err := wantStatus(ran.result, 1, ran.says); err != nil {
			return err
		}
		if !want.MatchString(ran.result.Stdout) {
			return fmt.Errorf("no finding matches %s", want)
		}
		return absent(ran.result.Output(), SyntheticName)
	})
}

// gateRun runs the gate and checks its status.
func (current *scenario) gateRun(surface, base, head string, status int, says ...string) error {
	result, err := current.driver.Run(gateCall(current.ranges.program, surface, base, head))
	if err != nil {
		return err
	}
	if err := absent(result.Output(), SyntheticName); err != nil {
		return err
	}
	return wantStatus(result, status, says...)
}

func screensMessages(current *scenario) error {
	message, err := current.driver.Commit(rangeRepository, "copied from "+homePath(),
		map[string]string{"later.md": "later note\n"})
	if err != nil {
		return err
	}
	if message == "" {
		return errors.New("no commit carries the message")
	}
	return current.gateRun(prePush, current.ranges.leaky, message, 1, "finding maintainer-path <commit-text-1>:1")
}

func keepsAdopted(current *scenario) error {
	return current.gateRun(prePush, current.ranges.base, current.ranges.clean, 0, "[public-safety] pre-push range: clean")
}

// mergeResolution merges a clean side branch, whose range stays clean.
func mergeResolution(current *scenario) error {
	before, err := current.driver.Commit(rangeRepository, "before the merge", map[string]string{"main.md": "main note\n"})
	if err != nil {
		return err
	}
	merge, err := current.driver.Merge(rangeRepository, current.ranges.clean, map[string]string{"side.md": "side note\n"}, nil)
	if err != nil {
		return err
	}
	return current.gateRun(prePush, before, merge, 0, "[public-safety] pre-push range: clean")
}

// retyped is the file whose type the scenario changes.
const retyped = "moved.md"

// typeChange commits a link, and stages a regular file in its place.
func typeChange(current *scenario) error {
	program, err := gateRepository(current.driver)
	if err != nil {
		return err
	}
	current.ranges.program = program
	if linked := current.driver.Link(rangeRepository, retyped, "elsewhere.md"); linked != nil {
		return linked
	}
	current.ranges.base, err = current.driver.Commit(rangeRepository, "link", nil)
	if err != nil {
		return err
	}
	return current.driver.Stage(rangeRepository, map[string]string{retyped: "ran from " + homePath() + "\n"})
}

// screenTypeChange screens the change while it is staged, and again as a commit.
func screenTypeChange(current *scenario) error {
	current.add(gateCall(current.ranges.program, "pre-commit", "", ""), "finding maintainer-path "+retyped+":1")
	if err := runPending(current); err != nil {
		return err
	}
	head, err := current.driver.Commit(rangeRepository, "retype", nil)
	if err != nil {
		return err
	}
	current.add(gateCall(current.ranges.program, prePush, current.ranges.base, head),
		"finding maintainer-path "+head[:shortCommit]+"/"+retyped+":1")
	return runPending(current)
}

func bothNameTheFile(current *scenario) error {
	if len(current.results) != 2 {
		return fmt.Errorf("%d screens ran, want the staged one and the range", len(current.results))
	}
	return current.each(func(ran expectation) error {
		if err := wantStatus(ran.result, 1, ran.says); err != nil {
			return err
		}
		return absent(ran.result.Output(), SyntheticName)
	})
}

func halfRange(current *scenario) error {
	if err := current.gateRun(prePush, current.ranges.base, "", 2, "a range needs both"); err != nil {
		return err
	}
	return current.gateRun(pullRequest, "", current.ranges.leaky, 2, "a range needs both")
}
