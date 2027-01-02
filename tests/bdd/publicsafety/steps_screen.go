package publicsafety

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/wahidyankf/rhino/tests/bdd/vault"
)

// shapeBindings are the steps of the shape set and of a scanner error.
func shapeBindings() []vault.Binding {
	return []vault.Binding{
		bind(`^a shape set that is absent, unreadable, empty, or malformed$`, untrustedShapes),
		bind(`^the wrapper runs$`, runPending),
		bind(`^it exits 2 and names what could not be trusted$`, refusedAndNamed),
		bind(`^it never prints a line of the shape set$`, quotesNoRow),
		bind(`^a shape set row whose kind is not a regular expression$`, literalRow),
		bind(`^the reason is that a public repository's shape set states shapes only$`, statesShapesOnly),
		bind(`^a scanner that fails or emits a record shape nobody declared$`, failingScanners),
		bind(`^no scanner stream reaches the output$`, noStream),
	}
}

// shapeRows are the rows that make a shape set unusable, with the reason.
func shapeRows() []struct{ row, says string } {
	return []struct{ row, says string }{
		{"# only a comment\n\n", "shape set is empty"},
		{"maintainer-path\n", "line 1: a class, a kind, and a pattern are required"},
		{"no-such-class regex abc\n", "line 1: unknown class"},
		{"# comment\nmaintainer-path regex [zz-open\n", "line 2: the pattern is not a usable regular expression"},
	}
}

// shapeCall screens a clean file against the named shape set.
func shapeCall(program, shapes string) Call {
	return Call{
		Gate: false, Directory: "",
		Arguments:   []string{optionSurface, surfaceRelease, optionShapes, shapes, "--file", cleanFile},
		Environment: map[string]string{scannerVariable: program},
	}
}

func untrustedShapes(current *scenario) error {
	program, err := prepare(current.driver, ScannerNormal)
	if err != nil {
		return err
	}
	current.add(shapeCall(program, "absent.txt"), "shape set is absent")
	for index, unusable := range shapeRows() {
		name := fmt.Sprintf("rows-%d.txt", index)
		if written := current.driver.Write(name, unusable.row); written != nil {
			return written
		}
		current.add(shapeCall(program, name), unusable.says)
	}
	if written := current.driver.Write("locked.txt", syntheticShapes()); written != nil {
		return written
	}
	locked, err := current.driver.Lock("locked.txt")
	if err != nil {
		return err
	}
	// A user who reads a locked file anyway cannot make an unreadable set.
	if locked {
		current.add(shapeCall(program, "locked.txt"), "shape set is unreadable")
	}
	return nil
}

func refusedAndNamed(current *scenario) error {
	return current.each(func(ran expectation) error {
		return wantStatus(ran.result, 2, "[public-safety] blocked scan-error ", ran.says)
	})
}

func quotesNoRow(current *scenario) error {
	return current.each(func(ran expectation) error {
		return absent(ran.result.Output(), "[zz-open", "no-such-class", "regex abc", SyntheticName)
	})
}

func literalRow(current *scenario) error {
	program, err := prepare(current.driver, ScannerNormal)
	if err != nil {
		return err
	}
	if err := current.driver.Write("literal.txt", "private-repository literal some-private-name\n"); err != nil {
		return err
	}
	current.add(shapeCall(program, "literal.txt"), "shapes only")
	return nil
}

func statesShapesOnly(current *scenario) error {
	return current.each(func(ran expectation) error {
		if err := wantStatus(ran.result, 2, "states shapes only"); err != nil {
			return err
		}
		return absent(ran.result.Output(), "some-private-name")
	})
}

func failingScanners(current *scenario) error {
	for _, mode := range []string{ScannerError, ScannerGarbage} {
		program, err := prepare(current.driver, mode)
		if err != nil {
			return err
		}
		current.add(screenCall(program, surfaceRelease, "--file", cleanFile), "scan-error")
	}
	return nil
}

func noStream(current *scenario) error {
	return current.each(func(ran expectation) error {
		return absent(ran.result.Output(), "stub: the scan did not complete", "Unexpected")
	})
}

// canaryBindings are the steps of the canary.
func canaryBindings() []vault.Binding {
	return []vault.Binding{
		bind(`^an inert, unissued token-shaped marker assembled at runtime outside the repository$`, inertMarker),
		bind(`^the wrapper runs its canary$`, runPending),
		bind(`^the scanner reports a finding$`, scannerFound),
		bind(`^the canary value appears in no stream and in no retained file$`, canaryUnseen),
		bind(`^the canary directory is removed$`, canaryRemoved),
		bind(`^a canary that detects nothing blocks the repository scan$`, silentBlocks),
		bind(`^no private key is created or read$`, noKey),
		bind(`^a canary scan with missing detection, disclosure, or scanner failure$`, canaryFaults),
		bind(`^it exits 2 before scanning outbound material$`, refusedBeforeScan),
		bind(`^sanitized output contains none of the inert marker$`, noMarker),
		bind(`^temporary canary data is removed, including when the wrapper is interrupted$`, removedWhenInterrupted),
	}
}

func inertMarker(current *scenario) error {
	program, err := prepare(current.driver, ScannerNormal)
	if err != nil {
		return err
	}
	current.add(screenCall(program, surfaceRelease, "--file", cleanFile), "release: clean")
	return nil
}

// scannerFound checks the canary run, which is the first: it found the marker,
// and the run over clean content that followed found nothing.
func scannerFound(current *scenario) error {
	calls, err := current.driver.ScannerCalls()
	if err != nil {
		return err
	}
	if !slices.Equal(calls, []bool{true, false}) {
		return fmt.Errorf("scanner runs found %v, want the canary found and the clean scan empty", calls)
	}
	return current.each(func(ran expectation) error { return wantStatus(ran.result, 0, ran.says) })
}

// retained fails when any file the run could have written holds the payload.
func (current *scenario) retained(payload string) error {
	for _, directory := range []string{TemporaryDirectory, CacheDirectory, HomeDirectory} {
		files, err := current.driver.Tree(directory)
		if err != nil {
			return err
		}
		for name, content := range files {
			if strings.Contains(content, payload) {
				return fmt.Errorf("%s/%s retains the canary value", directory, name)
			}
		}
	}
	return nil
}

func canaryUnseen(current *scenario) error {
	if err := current.retained(canaryPayload()); err != nil {
		return err
	}
	return current.each(func(ran expectation) error { return absent(ran.result.Output(), canaryPayload()) })
}

// leftovers fails when the run left anything in its temporary directory.
func (current *scenario) leftovers() error {
	entries, err := current.driver.Entries(TemporaryDirectory)
	if err != nil {
		return err
	}
	if len(entries) != 0 {
		return fmt.Errorf("the run left %v behind", entries)
	}
	return nil
}

func canaryRemoved(current *scenario) error { return current.leftovers() }

func silentBlocks(current *scenario) error {
	program, err := prepare(current.driver, ScannerSilent)
	if err != nil {
		return err
	}
	result, err := current.driver.Run(screenCall(program, surfaceRelease, "--file", cleanFile))
	if err != nil {
		return err
	}
	if err := wantStatus(result, 2, "canary"); err != nil {
		return err
	}
	return current.leftovers()
}

// noKey checks that nothing the run could have written looks like a key.
func noKey(current *scenario) error {
	attempts, err := current.driver.KeyAttempts()
	if err != nil {
		return err
	}
	if attempts != 0 {
		return fmt.Errorf("%d runs of a key tool", attempts)
	}
	return current.retained(strings.Join([]string{"PRIVATE", "KEY"}, " "))
}

// canaryModes are the ways a canary scan can fail, with the refusal of each.
func canaryModes() []struct{ mode, says string } {
	return []struct{ mode, says string }{
		{ScannerSilent, "the canary produced no detection"},
		{ScannerEmptyReport, canaryIncomplete},
		{ScannerError, canaryIncomplete},
		{ScannerMalformed, canaryIncomplete},
		{ScannerGarbage, canaryIncomplete},
		{ScannerLeakValue, canaryDisclosed},
		{ScannerLeakPayload, canaryDisclosed},
		{ScannerLeakPath, canaryDisclosed},
	}
}

func canaryFaults(current *scenario) error {
	for _, fault := range canaryModes() {
		program, err := prepare(current.driver, fault.mode)
		if err != nil {
			return err
		}
		current.add(screenCall(program, "commit", "--text", "ordinary clean text"), fault.says)
	}
	return nil
}

func refusedBeforeScan(current *scenario) error {
	calls, err := current.driver.ScannerCalls()
	if err != nil {
		return err
	}
	if len(calls) != len(current.results) {
		return fmt.Errorf("%d scanner runs for %d refusals, want only the canary of each", len(calls), len(current.results))
	}
	return current.each(func(ran expectation) error { return wantStatus(ran.result, 2, "scan-error", ran.says) })
}

func noMarker(current *scenario) error {
	return current.each(func(ran expectation) error { return absent(ran.result.Output(), canaryPayload()) })
}

func removedWhenInterrupted(current *scenario) error {
	if err := current.leftovers(); err != nil {
		return err
	}
	program, err := prepare(current.driver, ScannerNormal)
	if err != nil {
		return err
	}
	result, err := current.driver.Interrupt(screenCall(program, "commit", "--text", "ordinary clean text"))
	if err != nil {
		return err
	}
	if err := wantStatus(result, 2, "interrupted before the scan completed"); err != nil {
		return err
	}
	if err := absent(result.Output(), canaryPayload()); err != nil {
		return err
	}
	return current.leftovers()
}

// contentBindings are the steps about what is screened.
func contentBindings() []vault.Binding {
	return []vault.Binding{
		bind(`^outbound content carrying a credential$`, credentialContent),
		bind(`^each diagnostic carries a detector, a screened path, a line, and a status$`, fourFields),
		bind(`^the credential value, the raw JSON, and every scanner stream are absent$`, onlyFields),
		bind(`^outbound content carrying an absolute maintainer home path, Unix or Windows, or a private address$`, privateShapes),
		bind(`^it exits 1 for the shape class that matched$`, blockedByClass),
		bind(`^outbound content carrying nothing prohibited$`, nothingProhibited),
		bind(`^it exits 0 and says which surface was screened$`, namesSurface),
		bind(`^each declared surface in turn$`, everySurface),
		bind(`^the wrapper runs with clean content$`, runPending),
		bind(`^a surface outside the set is a scan error rather than a default$`, outsideSurface),
		bind(`^a surface that derives its inputs from Git, and a Git that cannot list them$`, brokenListing),
		bind(`^it exits 2 and reports the surface as blocked rather than clean$`, blockedNotClean),
		bind(`^a surface that derives its inputs from Git, and a listed file that cannot be read$`, unreadListed),
		bind(`^it prints nothing of the file's content$`, printsNoContent),
		bind(`^a derived surface listing a non-ASCII file name, and that file carries a private shape$`, quotedName),
		bind(`^it exits 1 and names the file and the line$`, namesFileAndLine),
		bind(
			`^outbound content whose private shape shares a file with a NUL byte or an invalid UTF-8 sequence$`,
			uncleanContent),
		bind(`^no finding reproduces what matched$`, reproducesNothing),
		bind(
			`^staged files carrying a private shape that the working tree has since edited out or deleted$`,
			stagedThenDropped),
		bind(`^a value that only the working tree holds is not screened as staged$`, unstagedIsNotStaged),
	}
}

func credentialContent(current *scenario) error {
	program, err := prepare(current.driver, ScannerNormal)
	if err != nil {
		return err
	}
	if err := current.driver.Write(notesFile, "release notes\n"+inertCredential()+"\n"); err != nil {
		return err
	}
	current.add(screenCall(program, surfaceRelease, "--file", notesFile), "blocked")
	return nil
}

func fourFields(current *scenario) error {
	want := "[public-safety] finding Github " + notesFile + ":2\n"
	return current.each(func(ran expectation) error {
		if ran.result.Stdout != want {
			return fmt.Errorf("the diagnostics are %q, want %q", ran.result.Stdout, want)
		}
		summary := "[public-safety] release: blocked, 1 finding(s); publication must not proceed\n"
		if ran.result.Stderr != summary {
			return fmt.Errorf("the status line is %q, want %q", ran.result.Stderr, summary)
		}
		return nil
	})
}

func onlyFields(current *scenario) error {
	return current.each(func(ran expectation) error {
		return absent(ran.result.Output(), inertCredential(), inertPayload(), `"Raw"`,
			"REDACTED-BY-NOBODY", "SourceMetadata")
	})
}

// privateShapes plans one screen per shape, assembled at run time so that no
// tracked file carries the shape it tests.
func privateShapes(current *scenario) error {
	program, err := prepare(current.driver, ScannerNormal)
	if err != nil {
		return err
	}
	if err := current.driver.Write(notesFile, "the build ran from /Users/"+SyntheticName+"/checkout\n"); err != nil {
		return err
	}
	current.add(screenCall(program, pullRequest, "--file", notesFile), "finding maintainer-path "+notesFile+":1")
	current.add(screenCall(program, "commit", "--text", "deployed to synthetic-host-4242.invalid"),
		"finding internal-host <commit-text-1>:1")
	shipped := func(text, says string) {
		current.add(Call{
			Gate: false, Directory: "", Arguments: []string{optionSurface, "commit", "--text", text},
			Environment: map[string]string{scannerVariable: program},
		}, says)
	}
	address := privateAddress()
	shipped("reachable at "+address, "finding private-address <commit-text-1>:1")
	windows := strings.Join([]string{"C:", "Users", SyntheticName, "checkout"}, `\`)
	shipped("built in "+windows, "finding maintainer-path <commit-text-1>:1")
	return nil
}

func blockedByClass(current *scenario) error {
	return current.each(func(ran expectation) error {
		if err := wantStatus(ran.result, 1, ran.says); err != nil {
			return err
		}
		return absent(ran.result.Output(), SyntheticName)
	})
}

func nothingProhibited(current *scenario) error {
	program, err := prepare(current.driver, ScannerNormal)
	if err != nil {
		return err
	}
	current.add(screenCall(program, surfaceRelease, "--file", cleanFile), "release: clean")
	return nil
}

func namesSurface(current *scenario) error {
	return current.each(func(ran expectation) error {
		if ran.result.Stdout != "[public-safety] release: clean\n" {
			return fmt.Errorf("the report is %q", ran.result.Stdout)
		}
		return wantStatus(ran.result, 0)
	})
}

func everySurface(current *scenario) error {
	program, err := prepare(current.driver, ScannerNormal)
	if err != nil {
		return err
	}
	for _, surface := range []string{surfaceBaseline, surfaceDiff, "commit", "ref", pullRequest, surfaceRelease, "logs"} {
		current.add(screenCall(program, surface, "--file", cleanFile), surface+": clean")
	}
	return nil
}

func outsideSurface(current *scenario) error {
	program, err := prepare(current.driver, ScannerNormal)
	if err != nil {
		return err
	}
	result, err := current.driver.Run(screenCall(program, "everything", "--file", cleanFile))
	if err != nil {
		return err
	}
	return wantStatus(result, 2, "unsupported surface")
}

// derivedCall screens a derived surface from inside a repository.
func derivedCall(program, repository, surface string) Call {
	return Call{
		Gate: false, Directory: repository,
		Arguments:   []string{optionSurface, surface, optionShapes, "../" + shapesFile},
		Environment: map[string]string{scannerVariable: program},
	}
}

// derivedRepository prepares a scanner and a repository with staged files.
func (current *scenario) derivedRepository(repository string, files map[string]string) (string, error) {
	program, err := prepare(current.driver, ScannerNormal)
	if err != nil {
		return "", err
	}
	if err := current.driver.Init(repository); err != nil {
		return "", err
	}
	return program, current.driver.Stage(repository, files)
}

// derivedSurfaces plans the two surfaces that derive their own inputs.
func (current *scenario) derivedSurfaces(program, repository, says string) {
	for _, surface := range []string{surfaceBaseline, surfaceDiff} {
		current.add(derivedCall(program, repository, surface), says)
	}
}

func brokenListing(current *scenario) error {
	program, err := current.derivedRepository("repo", map[string]string{"readable.md": clean})
	if err != nil {
		return err
	}
	if err := current.driver.BreakListing("repo"); err != nil {
		return err
	}
	current.derivedSurfaces(program, "repo", "cannot list")
	return nil
}

func blockedNotClean(current *scenario) error {
	return current.each(func(ran expectation) error {
		if strings.Contains(ran.result.Output(), ": clean") {
			return errors.New("the surface reads as clean")
		}
		return wantStatus(ran.result, 2, "[public-safety] blocked scan-error ", ran.says)
	})
}

// unreadContent marks a file that must never be printed.
const unreadContent = "unread-content-" + SyntheticName

// unreadListed builds the ways a listed file cannot be read. The baseline
// reads the working tree, where the file is deleted or locked. The diff reads
// the index, whose object is lost.
func unreadListed(current *scenario) error {
	files := map[string]string{"locked.md": unreadContent + "\n", "readable.md": clean}
	program, err := current.derivedRepository("deleted", files)
	if err != nil {
		return err
	}
	if removed := current.driver.Delete("deleted/locked.md"); removed != nil {
		return removed
	}
	current.add(derivedCall(program, "deleted", surfaceBaseline), "cannot read")
	program, err = current.derivedRepository("forgotten", files)
	if err != nil {
		return err
	}
	if lost := current.driver.Forget("forgotten", "locked.md"); lost != nil {
		return lost
	}
	current.add(derivedCall(program, "forgotten", surfaceDiff), "cannot read")
	program, err = current.derivedRepository("locked", files)
	if err != nil {
		return err
	}
	locked, err := current.driver.Lock("locked/locked.md")
	if err != nil {
		return err
	}
	if locked {
		current.add(derivedCall(program, "locked", surfaceBaseline), "cannot read")
	}
	return nil
}

func printsNoContent(current *scenario) error {
	return current.each(func(ran expectation) error { return absent(ran.result.Output(), unreadContent) })
}

// quotedName stages a name that Git's line output would quote.
func quotedName(current *scenario) error {
	name := "r\xc3\xa9sum\xc3\xa9 notes.md"
	program, err := current.derivedRepository("repo",
		map[string]string{name: "ran from /Users/" + SyntheticName + "/checkout\n"})
	if err != nil {
		return err
	}
	current.derivedSurfaces(program, "repo", "finding maintainer-path "+name+":1\n")
	return nil
}

func namesFileAndLine(current *scenario) error {
	return current.each(func(ran expectation) error { return wantStatus(ran.result, 1, ran.says) })
}

// uncleanContent plans one screen per way a file stops being clean text. A NUL
// byte or a broken sequence makes a text search call a file binary, and the
// last file puts the broken byte where the shipped shape ends.
func uncleanContent(current *scenario) error {
	program, err := prepare(current.driver, ScannerNormal)
	if err != nil {
		return err
	}
	shape := "ran from /Users/" + SyntheticName + "/checkout"
	files := map[string]string{
		"nul.bin":    "header\x00\n" + shape + "\n",
		"broken.txt": shape + " \xff\xfe\n",
	}
	for name, content := range files {
		if err := current.driver.Write(name, content); err != nil {
			return err
		}
	}
	current.add(screenCall(program, surfaceRelease, "--file", "nul.bin"), "finding maintainer-path nul.bin:2")
	current.add(screenCall(program, surfaceRelease, "--file", "broken.txt"), "finding maintainer-path broken.txt:1")
	if err := current.driver.Write("boundary.txt", "reachable at "+privateAddress()+"\xff\n"); err != nil {
		return err
	}
	current.add(Call{
		Gate: false, Directory: "",
		Arguments:   []string{optionSurface, surfaceRelease, "--file", "boundary.txt"},
		Environment: map[string]string{scannerVariable: program},
	}, "finding private-address boundary.txt:1")
	return nil
}

func reproducesNothing(current *scenario) error {
	return current.each(func(ran expectation) error {
		return absent(ran.result.Output(), SyntheticName, privateAddress())
	})
}

// stagedShape is content that the shipped and the synthetic sets block.
const stagedShape = "ran from /Users/" + SyntheticName + "/checkout\n"

// stagedThenDropped stages the shape, and then takes it out of the working
// tree: once by an edit, and once by deleting the file.
func stagedThenDropped(current *scenario) error {
	for repository, drop := range map[string]func() error{
		"edited":  func() error { return current.driver.Write("edited/"+notesFile, clean) },
		"deleted": func() error { return current.driver.Delete("deleted/" + notesFile) },
	} {
		program, err := current.derivedRepository(repository, map[string]string{notesFile: stagedShape})
		if err != nil {
			return err
		}
		if err := drop(); err != nil {
			return err
		}
		current.add(derivedCall(program, repository, surfaceDiff), "finding maintainer-path "+notesFile+":1")
	}
	return nil
}

// unstagedIsNotStaged puts the shape in the working tree alone.
func unstagedIsNotStaged(current *scenario) error {
	program, err := current.derivedRepository("unstaged", map[string]string{notesFile: clean})
	if err != nil {
		return err
	}
	if written := current.driver.Write("unstaged/"+notesFile, stagedShape); written != nil {
		return written
	}
	result, err := current.driver.Run(derivedCall(program, "unstaged", surfaceDiff))
	if err != nil {
		return err
	}
	return wantStatus(result, 0, "diff: clean")
}

// findingOf matches a finding that names a commit, a file, and a line.
func findingOf(commit, name string, line int) *regexp.Regexp {
	return regexp.MustCompile(fmt.Sprintf(`(?m)^\[public-safety\] finding maintainer-path %s/%s:%d$`,
		regexp.QuoteMeta(commit), regexp.QuoteMeta(name), line))
}
