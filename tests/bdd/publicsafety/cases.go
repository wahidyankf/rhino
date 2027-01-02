package publicsafety

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
	"testing"
)

// Case is one proof that no scenario states on its own. Every level runs them.
type Case struct {
	Name string
	Run  func(Driver) error
}

// RunCases runs every case against the driver open builds.
func RunCases[D Driver](t *testing.T, open func() (D, error)) {
	t.Helper()
	for _, proof := range Cases() {
		t.Run(proof.Name, func(t *testing.T) {
			t.Parallel()

			driver, err := open()
			if err != nil {
				t.Fatal(err)
			}
			runErr := proof.Run(driver)
			if closeErr := driver.Close(); closeErr != nil {
				t.Error(closeErr)
			}
			if runErr != nil {
				t.Fatal(runErr)
			}
		})
	}
}

// Cases lists the proofs.
func Cases() []Case {
	return []Case{
		{"no input is a scan error", noInput},
		{"a repository with nothing listed has nothing outbound", emptyRepository},
		{"a credential shaped pattern is malformed", credentialPatterns},
		{"an unreadable input is a scan error", unreadableInput},
		{"a diff screened from below the root reads the whole index", diffBelowRoot},
		{"an inert marker is detected and not disclosed", inertDetected},
		{"a failed extraction publishes nothing", extractionFaults},
		{"a digest mismatch publishes nothing", digestMismatch},
		{"a stopped first run publishes nothing", stoppedFirstRun},
		{"the gate refuses a surface it does not know", gateSurfaces},
		{"the gate screens each lifecycle surface", gateLifecycle},
		{"a range screens names, renames, binary additions, and resolutions", rangeAdditions},
	}
}

// expect runs a call and checks its status and what it says.
func expect(driver Driver, call Call, status int, says ...string) (Result, error) {
	result, err := driver.Run(call)
	if err != nil {
		return result, err
	}
	return result, wantStatus(result, status, says...)
}

func noInput(driver Driver) error {
	program, err := prepare(driver, ScannerNormal)
	if err != nil {
		return err
	}
	_, err = expect(driver, screenCall(program, "release"), 2, "no outbound input was given")
	return err
}

func emptyRepository(driver Driver) error {
	program, err := prepare(driver, ScannerNormal)
	if err != nil {
		return err
	}
	if err := driver.Init("empty"); err != nil {
		return err
	}
	for _, surface := range []string{surfaceBaseline, surfaceDiff} {
		_, err := expect(driver, derivedCall(program, "empty", surface), 0, surface+": clean, nothing outbound")
		if err != nil {
			return err
		}
	}
	return nil
}

func credentialPatterns(driver Driver) error {
	program, err := prepare(driver, ScannerNormal)
	if err != nil {
		return err
	}
	// Assembled from parts so that no credential-shaped literal is tracked.
	rows := map[string]string{
		"credential prefix": strings.Join([]string{"ghp", "0123456789abcdef0123456789abcdef0123"}, "_"),
		"connection string": "proto://someone:" + SyntheticName + "@host",
	}
	for reason, pattern := range rows {
		if err := driver.Write("credential.txt", "maintainer-path regex "+pattern+"\n"); err != nil {
			return err
		}
		result, err := expect(driver, shapeCall(program, "credential.txt"), 2, reason)
		if err != nil {
			return err
		}
		if err := absent(result.Output(), pattern); err != nil {
			return err
		}
	}
	return nil
}

func unreadableInput(driver Driver) error {
	program, err := prepare(driver, ScannerNormal)
	if err != nil {
		return err
	}
	_, err = expect(driver, screenCall(program, "release", "--file", "absent.txt"), 2, "input file is not readable")
	return err
}

// diffBelowRoot screens from a subdirectory. The names of the index are read
// from the root, whatever the repository configures for its own output.
func diffBelowRoot(driver Driver) error {
	program, err := prepare(driver, ScannerNormal)
	if err != nil {
		return err
	}
	if made := driver.Init("nested"); made != nil {
		return made
	}
	files := map[string]string{sharedFile: stagedShape, "below/" + notesFile: clean}
	if staged := driver.Stage("nested", files); staged != nil {
		return staged
	}
	call := derivedCall(program, "nested/below", surfaceDiff)
	call.Arguments[len(call.Arguments)-1] = "../../" + shapesFile
	_, err = expect(driver, call, 1, "finding maintainer-path "+sharedFile+":1\n")
	return err
}

func inertDetected(driver Driver) error {
	program, err := prepare(driver, ScannerNormal)
	if err != nil {
		return err
	}
	if _, failed := expect(driver, screenCall(program, "commit", "--text", "ordinary clean text"), 0); failed != nil {
		return failed
	}
	if written := driver.Write("inert.txt", inertCredential()+"\n"); written != nil {
		return written
	}
	result, err := expect(driver, screenCall(program, "logs", "--file", "inert.txt"), 1, "finding Github inert.txt:1")
	if err != nil {
		return err
	}
	if disclosed := absent(result.Output(), inertCredential(), inertPayload()); disclosed != nil {
		return disclosed
	}
	current := &scenario{driver: driver}
	if attempted := noKey(current); attempted != nil {
		return attempted
	}
	return current.leftovers()
}

// unpublished checks that the cache holds neither an entry nor a staging
// directory.
func unpublished(driver Driver, cache string) error {
	entries, err := driver.Entries(cache + scannerDir)
	if err != nil {
		return err
	}
	if len(entries) != 0 {
		return fmt.Errorf("the cache %s holds %v", cache, entries)
	}
	return nil
}

func extractionFaults(driver Driver) error {
	if _, err := prepare(driver, ScannerNormal); err != nil {
		return err
	}
	for fault, says := range map[string]string{
		FaultExtraction: "cannot extract the pinned scanner",
		FaultDangling:   "cannot make the scanner executable",
	} {
		driver.Fault(fault)
		if _, err := expect(driver, cacheCall(fault), 2, "scan-error "+says); err != nil {
			return err
		}
		if err := unpublished(driver, fault); err != nil {
			return err
		}
	}
	return nil
}

func digestMismatch(driver Driver) error {
	if _, err := prepare(driver, ScannerNormal); err != nil {
		return err
	}
	driver.Fault(FaultDigest)
	if _, err := expect(driver, cacheCall("mismatch"), 2, "digest mismatch"); err != nil {
		return err
	}
	return unpublished(driver, "mismatch")
}

func stoppedFirstRun(driver Driver) error {
	if _, err := prepare(driver, ScannerNormal); err != nil {
		return err
	}
	held, err := driver.Hold(cacheCall("stopped"))
	if err != nil {
		return err
	}
	result, err := held.Terminate()
	if err != nil {
		return err
	}
	if err := wantStatus(result, 2, "scan-error interrupted"); err != nil {
		return err
	}
	return unpublished(driver, "stopped")
}

func gateSurfaces(driver Driver) error {
	program, err := gateRepository(driver)
	if err != nil {
		return err
	}
	for surface, says := range map[string]string{
		"":          "RHINO_GATE_SURFACE is unset",
		"post-push": "RHINO_GATE_SURFACE is not a known surface",
	} {
		if _, failed := expect(driver, gateCall(program, surface, "", ""), 2, says); failed != nil {
			return failed
		}
	}
	_, err = expect(driver, gateCall(program, "pre-commit", "abcdef0", "abcdef0"), 2, "screens the index, not a range")
	if err != nil {
		return err
	}
	_, err = expect(driver, gateCall(program, prePush, "HEAD~1", "HEAD"), 2, "range input is not a commit ID")
	return err
}

func gateLifecycle(driver Driver) error {
	program, err := gateRepository(driver)
	if err != nil {
		return err
	}
	if _, committed := driver.Commit(rangeRepository, "base", map[string]string{"a.md": clean}); committed != nil {
		return committed
	}
	surfaces := map[string][]string{
		"pre-commit": {"diff: clean, nothing outbound", "pre-commit: clean"},
		prePush:      {"baseline: clean", "ref: clean", "pre-push: clean"},
		pullRequest:  {"baseline: clean", "pull-request: clean"},
	}
	for surface, says := range surfaces {
		if _, failed := expect(driver, gateCall(program, surface, "", ""), 0, says...); failed != nil {
			return failed
		}
	}
	staged := map[string]string{"staged.md": "ran from " + homePath() + "\n"}
	if added := driver.Stage(rangeRepository, staged); added != nil {
		return added
	}
	_, err = expect(driver, gateCall(program, "pre-commit", "", ""), 1, "finding maintainer-path staged.md:1")
	return err
}

// rangeStep is one commit of a range and the finding it must produce.
type rangeStep struct {
	what string
	make func() (string, error)
	says string
}

// rangeAdditions screens one commit at a time, so that each kind of addition
// proves itself.
func rangeAdditions(driver Driver) error {
	program, err := gateRepository(driver)
	if err != nil {
		return err
	}
	files := map[string]string{"moved.md": "one\ntwo\nthree\n", sharedFile: "start\n"}
	base, err := driver.Commit(rangeRepository, "base", files)
	if err != nil {
		return err
	}
	// The name is prohibited by the shipped set, and is assembled here.
	host := "printer." + "lan"
	commit := func(files map[string]string) func() (string, error) {
		return func() (string, error) { return driver.Commit(rangeRepository, "change", files) }
	}
	steps := []rangeStep{
		{"a rename to a prohibited name", func() (string, error) {
			if err := driver.Delete(rangeRepository + "/moved.md"); err != nil {
				return "", err
			}
			return driver.Commit(rangeRepository, "rename", map[string]string{host: "one\ntwo\nthree\n"})
		}, "finding internal-host <blocked-path>:1"},
		{
			"an empty file with a prohibited name", commit(map[string]string{"empty-" + host: ""}),
			"finding internal-host <blocked-path>:1",
		},
		{
			"a binary addition", commit(map[string]string{"image.bin": "\x00\x01\n" + inertCredential() + "\n"}),
			"/image.bin:2",
		},
		{
			"a binary addition that carries a shape",
			commit(map[string]string{"shape.bin": "\x00\x01\n" + homePath() + "\n"}),
			"/shape.bin:2",
		},
		{"a conflict resolution", func() (string, error) {
			side, err := driver.Commit(rangeRepository, "fork", map[string]string{"other.md": clean})
			if err != nil {
				return "", err
			}
			if _, err := driver.Commit(rangeRepository, "ours", map[string]string{sharedFile: "ours\n"}); err != nil {
				return "", err
			}
			return driver.Merge(rangeRepository, side, map[string]string{sharedFile: "theirs\n"},
				map[string]string{sharedFile: "resolved at " + homePath() + "\n"})
		}, "/shared.md:1"},
	}
	for _, step := range steps {
		head, err := step.make()
		if err != nil {
			return err
		}
		result, err := expect(driver, gateCall(program, prePush, base, head), 1, step.says)
		if err != nil {
			return fmt.Errorf("%s: %w", step.what, err)
		}
		if err := absent(result.Output(), host, inertPayload(), SyntheticName); err != nil {
			return fmt.Errorf("%s: %w", step.what, err)
		}
		base = head
	}
	return rangeUnchanged(driver, program, base)
}

// rangeUnchanged checks that a range that adds nothing is clean.
func rangeUnchanged(driver Driver, program, head string) error {
	result, err := expect(driver, gateCall(program, pullRequest, head, head), 0, "pull-request range: clean")
	if err != nil {
		return err
	}
	if regexp.MustCompile(`(?m)^\[public-safety\] finding `).MatchString(result.Output()) {
		return errors.New("an empty range reports a finding")
	}
	return nil
}
