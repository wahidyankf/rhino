package publicsafety

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/wahidyankf/rhino/tests/bdd/vault"
)

const (
	noStamp    = "0000000000000000000000000000000000000000000000000000000000000000"
	scannerDir = "/trufflehog/3.97.1"
)

// pinBindings are the steps of the background, the pin, and the scanner cache.
func pinBindings() []vault.Binding {
	return []vault.Binding{
		bind(`^a repository that publishes its commits, branch names, and pull requests$`, publishingRepository),
		bind(`^the public-safety gate is declared first on the pre-push and pull-request surfaces$`, declaredFirst),
		bind(`^the approved digest table$`, approvedTable),
		bind(`^the wrapper reports its pin$`, reportPin),
		bind(`^it names TruffleHog 3\.97\.1 and this platform's approved digest$`, namesPin),
		bind(`^a platform outside the supported matrix is refused$`, refusesPlatform),
		bind(`^a cached scanner that no longer matches what was extracted is refused$`, refusesDrift),
		bind(`^a first-time run has extracted the pinned scanner but not yet stamped it$`, holdFirstRun),
		bind(`^a second first-time run completes against the same scanner cache$`, secondRun),
		bind(`^no scanner appears at the cache path without its stamp$`, noUnstamped),
		bind(`^both runs exit 0 and the cache holds exactly one published scanner$`, bothPublish),
		bind(`^a run that loses the publish race keeps the winner's entry exactly as published$`, losesRace),
		bind(`^a run killed between extraction and stamping leaves no scanner at the cache path$`, killedRun),
		bind(`^a scanner with no stamp at the cache path is refused with exit 2$`, refusesUnstamped),
	}
}

// publishingRepository gives the screen the shape set the repository ships.
func publishingRepository(current *scenario) error {
	shipped, err := ShippedShapes()
	if err != nil {
		return err
	}
	return current.driver.Write(HomeDirectory+"/"+shapesFile, shipped)
}

func declaredFirst(current *scenario) error { return current.driver.Wiring() }

func approvedTable(*scenario) error {
	if len(pinTable()) != 4 {
		return errors.New("the approved table holds four platforms")
	}
	return nil
}

func reportPin(current *scenario) error {
	current.add(Call{Gate: false, Directory: "", Arguments: []string{"--print-pin"}, Environment: nil}, "")
	return runPending(current)
}

func namesPin(current *scenario) error {
	report := current.results[0].result
	want := append(make([]string, 0, len(pinTable())+1), "trufflehog 3.97.1\n")
	for platform, digest := range pinTable() {
		want = append(want, platform+" "+digest)
	}
	want = append(want, current.driver.Platform()+" "+pinTable()[current.driver.Platform()])
	return wantStatus(report, 0, want...)
}

// cacheCall is a first-time run against the named scanner cache.
func cacheCall(cache string) Call {
	call := screenCall("", "release", "--file", cleanFile)
	call.Environment["PUBLIC_SAFETY_CACHE"] = cache
	return call
}

// entryOf is the cache entry of this platform.
func (current *scenario) entryOf(cache string) string {
	return cache + scannerDir + "/" + current.driver.Platform()
}

func refusesPlatform(current *scenario) error {
	if _, err := prepare(current.driver, ScannerNormal); err != nil {
		return err
	}
	call := cacheCall(CacheDirectory)
	call.Environment["PUBLIC_SAFETY_PLATFORM"] = "plan9_vax"
	result, err := current.driver.Run(call)
	if err != nil {
		return err
	}
	return wantStatus(result, 2, "unsupported platform")
}

// seedScanner places a scanner at a cache path.
func (current *scenario) seedScanner(cache string) error {
	program, err := current.driver.Scanner(ScannerNormal)
	if err != nil {
		return err
	}
	return current.driver.InstallScanner(program, current.entryOf(cache)+"/trufflehog")
}

func refusesDrift(current *scenario) error {
	if err := current.seedScanner("tampered"); err != nil {
		return err
	}
	if err := current.driver.Write(current.entryOf("tampered")+"/trufflehog.sha256", noStamp+"\n"); err != nil {
		return err
	}
	result, err := current.driver.Run(cacheCall("tampered"))
	if err != nil {
		return err
	}
	return wantStatus(result, 2, "does not match")
}

func holdFirstRun(current *scenario) error {
	if _, err := prepare(current.driver, ScannerNormal); err != nil {
		return err
	}
	held, err := current.driver.Hold(cacheCall(CacheDirectory))
	current.held = held
	return err
}

func secondRun(current *scenario) error {
	result, err := current.driver.Run(cacheCall(CacheDirectory))
	current.second = result
	return err
}

// exposed fails when a cache entry holds a scanner without its stamp.
func (current *scenario) exposed(cache string) error {
	entry, err := current.driver.Tree(current.entryOf(cache))
	if err != nil {
		return err
	}
	_, scanner := entry["trufflehog"]
	if _, stamp := entry["trufflehog.sha256"]; scanner && !stamp {
		return fmt.Errorf("a scanner is at the cache path %s without its stamp", cache)
	}
	return nil
}

func noUnstamped(current *scenario) error { return current.exposed(CacheDirectory) }

// published checks that the cache holds one scanner with the stamp of its own
// content, and nothing else.
func (current *scenario) published(cache string) error {
	versions, err := current.driver.Entries(cache + scannerDir)
	if err != nil {
		return err
	}
	if !slices.Equal(versions, []string{current.driver.Platform()}) {
		return fmt.Errorf("the version directory holds %v, want the one published entry", versions)
	}
	return current.stamped(cache)
}

// stamped checks that the cache entry holds one scanner with the stamp of its
// own content, and nothing else.
func (current *scenario) stamped(cache string) error {
	entry, err := current.driver.Tree(current.entryOf(cache))
	if err != nil {
		return err
	}
	if len(entry) != 2 {
		return fmt.Errorf("the entry holds %d files, want the scanner and its stamp", len(entry))
	}
	if strings.TrimRight(entry["trufflehog.sha256"], "\n") != digestOf(entry["trufflehog"]) {
		return errors.New("the stamp does not match the published scanner")
	}
	return nil
}

func bothPublish(current *scenario) error {
	if err := wantStatus(current.second, 0, "release: clean"); err != nil {
		return err
	}
	first, err := current.held.Release()
	if err != nil {
		return err
	}
	if err := wantStatus(first, 0, "release: clean"); err != nil {
		return err
	}
	return current.published(CacheDirectory)
}

func losesRace(current *scenario) error {
	loser, winner, err := current.driver.Race(cacheCall("race"))
	if err != nil {
		return err
	}
	if err := wantStatus(winner, 0); err != nil {
		return err
	}
	if err := wantStatus(loser, 0); err != nil {
		return err
	}
	return current.published("race")
}

func killedRun(current *scenario) error {
	held, err := current.driver.Hold(cacheCall("killed"))
	if err != nil {
		return err
	}
	if killed := held.Kill(); killed != nil {
		return killed
	}
	if exposed := current.exposed("killed"); exposed != nil {
		return exposed
	}
	if entry, listed := current.driver.Tree(current.entryOf("killed")); listed != nil || len(entry) != 0 {
		return fmt.Errorf("a killed run left files at the cache path: %v %w", entry, listed)
	}
	fresh, err := current.driver.Run(cacheCall("killed"))
	if err != nil {
		return err
	}
	if err := wantStatus(fresh, 0); err != nil {
		return err
	}
	return current.stamped("killed")
}

func refusesUnstamped(current *scenario) error {
	if err := current.seedScanner("unstamped"); err != nil {
		return err
	}
	before, err := current.driver.Downloads()
	if err != nil {
		return err
	}
	result, err := current.driver.Run(cacheCall("unstamped"))
	if err != nil {
		return err
	}
	after, err := current.driver.Downloads()
	if err != nil {
		return err
	}
	if after != before {
		return errors.New("an unstamped scanner sent the run to the network")
	}
	return wantStatus(result, 2, "carries no record")
}
