package publicsafety_test

import (
	"context"
	"maps"
	"strings"
	"testing"

	gate "github.com/wahidyankf/rhino/scripts/lib/publicsafety"
	"github.com/wahidyankf/rhino/tests/bdd/publicsafety"
)

const (
	syntheticHost = "synthetic-host-0000.invalid"
	shapeRow      = "internal-host regex synthetic-host-[0-9]{4}[.]invalid\n"
	outboundFile  = "outbound.txt"
	// workDirectory is the first directory a world's run creates.
	workDirectory = "=/world/tmp/rhino-public-safety.1"
)

// bench is one world with a shape set, a clean file, and a working scanner.
type bench struct {
	*world

	program string
}

func newBench(t *testing.T) bench {
	t.Helper()
	made := newWorld()
	mustNot(t, made.Write("shapes.txt", shapeRow))
	mustNot(t, made.Write(outboundFile, "nothing to see\n"))
	program, err := made.Scanner(publicsafety.ScannerNormal)
	mustNot(t, err)
	return bench{world: made, program: program}
}

// leaf is a screen with the bench's shape set.
func (b bench) leaf(arguments ...string) publicsafety.Call {
	return publicsafety.Call{
		Gate: false, Directory: "",
		Arguments:   append([]string{"--shapes", "shapes.txt"}, arguments...),
		Environment: map[string]string{"PUBLIC_SAFETY_SCANNER": b.program},
	}
}

// release screens the clean file.
func (b bench) release() publicsafety.Call {
	return b.leaf("--surface", "release", "--file", outboundFile)
}

// pinned screens the clean file with the pinned scanner.
func (b bench) pinned() publicsafety.Call {
	call := b.release()
	delete(call.Environment, "PUBLIC_SAFETY_SCANNER")
	return call
}

// expect runs a call and checks its status and what it says.
func (b bench) expect(t *testing.T, call publicsafety.Call, status int, says string, changes ...change) {
	t.Helper()
	result := b.run(context.Background(), call, changes...)
	if result.Status != status || !strings.Contains(result.Output(), says) {
		t.Errorf("status %d, want %d saying %q\n%s", result.Status, status, says, result.Output())
	}
}

// fault is one injected failure and what the gate says about it.
type fault struct {
	what    string
	arrange func(bench)
	says    string
}

func failOn(operation, match string) func(bench) {
	return func(b bench) { b.disk.failOn(operation, match) }
}

func refusals(t *testing.T, call func(bench) publicsafety.Call, faults []fault) {
	t.Helper()
	for _, each := range faults {
		t.Run(each.what, func(t *testing.T) {
			t.Parallel()

			current := newBench(t)
			each.arrange(current)
			current.expect(t, call(current), 2, "blocked scan-error "+each.says)
		})
	}
}

func TestEveryFailureOfAScreenBlocks(t *testing.T) {
	t.Parallel()

	refusals(t, bench.release, []fault{
		{"no working directory", failOn("MakeTemporary", "rhino-public-safety."), "cannot create a working directory"},
		{"no cleanup", failOn("RemoveAll", workDirectory), "cannot remove the working directory"},
		{"unreadable shapes", failOn("Readable", "shapes.txt"), "shape set is unreadable"},
		{"shapes that vanish", failOn("Read", "shapes.txt"), "shape set is unreadable"},
		{"no canary directory", failOn("MakeTemporary", "canary."), "cannot create the canary directory"},
		{"no canary", failOn("Write", "canary.txt"), "cannot write the inert canary"},
		{"a kept canary", failOn("RemoveAll", "canary."), "the canary directory survived"},
		{"no input directory", failOn("MakeDirectories", "/inputs"), "cannot stage an outbound input"},
		{"an input that vanishes", failOn("Read", outboundFile), "cannot stage an outbound input"},
		{"no staged copy", failOn("Write", "/inputs/input-"), "cannot stage an outbound input"},
		{"no staged name", failOn("Write", "/name-"), "cannot stage an outbound input"},
		{"a name that cannot be matched", func(b bench) { b.matches = outboundFile }, "cannot screen an outbound input"},
		{"content that cannot be searched", func(b bench) { b.lines = "/input-" }, "cannot screen an outbound input"},
		{"a record path that cannot be matched", func(b bench) {
			b.matches = "zz-elsewhere"
			b.scans.outbound = &answer{records: `{"DetectorName":"X",` +
				`"SourceMetadata":{"Data":{"Filesystem":{"file":"zz-elsewhere"}}}}`, status: 183}
		}, "cannot screen an outbound input"},
		{"a scan that stops", func(b bench) {
			b.scans.outbound = &answer{records: "", status: 7}
		}, "the credential scan did not complete"},
		{"blank records alone", func(b bench) {
			b.scans.outbound = &answer{records: `{"DetectorName":"",` +
				`"SourceMetadata":{"Data":{"Filesystem":{"file":"","line":""}}}}`, status: 183}
		}, "the scanner reported findings it did not describe"},
	})
}

// A staged file is copied out of the index before it is screened.
func TestEveryFailureToTakeAStagedFileBlocks(t *testing.T) {
	t.Parallel()

	staged := func(b bench) publicsafety.Call {
		mustNot(t, b.Init(repo))
		mustNot(t, b.Stage(repo, map[string]string{"a.txt": "staged\n"}))
		call := b.leaf("--surface", "diff")
		call.Directory = repo
		call.Arguments[1] = "../shapes.txt"
		return call
	}
	refusals(t, staged, []fault{
		{"no staged content", func(b bench) { b.git.failures["StagedContent"] = true }, "cannot read a staged file"},
		{"no staged copy", failOn("Write", "/staged-"), "cannot stage an outbound input"},
	})
}

func TestEveryFailureOfTheScannerCacheBlocks(t *testing.T) {
	t.Parallel()

	refusals(t, bench.pinned, []fault{
		{"no cache", failOn("MakeDirectories", "/cache/"), "cannot create the scanner cache"},
		{"no download", failOn("Download", ""), "cannot download the pinned scanner"},
		{"no archive digest", failOn("Digest", "tar.gz"), "cannot digest the downloaded scanner"},
		{"no staging", failOn("MakeTemporary", ".stage."), "cannot create a staging directory for the scanner"},
		{"no mode change", failOn("MakeExecutable", ".stage."), "cannot make the scanner executable"},
		{"not executable", failOn("Executable", ".stage."), "the scanner is not executable after extraction"},
		{"no scanner digest", failOn("Digest", ".stage."), "cannot record what was extracted"},
		{"no stamp", failOn("Write", ".sha256"), "cannot record what was extracted"},
		{"no publish", failOn("Rename", ""), "cannot publish the scanner cache entry"},
		{"an unsupported machine", func(b bench) { b.machine = "riscv64" }, "unsupported platform: refusing to scan"},
		{"a published entry without a scanner", func(b bench) {
			b.disk.put(worldRoot+"/cache/trufflehog/3.97.1/linux_amd64/other", nil, false)
		}, "the scanner cache entry holds no executable scanner"},
	})
}

// seeded places a scanner with its stamp at the cache path.
func seeded(b bench) {
	entry := worldRoot + "/cache/trufflehog/3.97.1/linux_amd64/trufflehog"
	content := []byte("stub:" + publicsafety.ScannerNormal)
	b.disk.put(entry, content, true)
	b.disk.put(entry+".sha256", []byte(digestOf(content)+"\n"), false)
}

func TestACachedScannerIsCheckedBeforeItRuns(t *testing.T) {
	t.Parallel()

	after := func(operation, match string) func(bench) {
		return func(b bench) {
			seeded(b)
			b.disk.failOn(operation, match)
		}
	}
	refusals(t, bench.pinned, []fault{
		{"no digest", after("Digest", "/trufflehog"), "cannot digest the cached scanner"},
		{"no record", after("Read", ".sha256"), "cannot read the record of what was extracted"},
	})
	current := newBench(t)
	seeded(current)
	current.expect(t, current.pinned(), 0, "release: clean")
	current.disk.failOn("Executable", "/stubs/")
	current.expect(t, current.release(), 2, "the named scanner is not executable")
}

// The cache defaults to the user's cache directory, outside the repository.
func TestTheCacheRootFollowsTheEnvironment(t *testing.T) {
	t.Parallel()

	for root, environment := range map[string]map[string]string{
		"/world/xdg/ose-public-safety":         {"XDG_CACHE_HOME": "/world/xdg", "HOME": "/world/home"},
		"/world/home/.cache/ose-public-safety": {"XDG_CACHE_HOME": "", "HOME": "/world/home"},
	} {
		current := newBench(t)
		call := current.pinned()
		call.Environment["PUBLIC_SAFETY_CACHE"] = ""
		maps.Copy(call.Environment, environment)
		current.expect(t, call, 0, "release: clean")
		entries, err := current.Entries(root + "/trufflehog/3.97.1")
		mustNot(t, err)
		if len(entries) != 1 {
			t.Errorf("%s holds %v, want one entry", root, entries)
		}
	}
}

func TestArgumentsAreReadInOrder(t *testing.T) {
	t.Parallel()

	for _, each := range []struct {
		arguments []string
		says      string
	}{
		{[]string{"--verbose"}, "unrecognized argument"},
		{[]string{"--surface"}, "--surface needs a value"},
		{[]string{"--text", "value"}, "--surface is required"},
		{[]string{"--surface", "nonsense", "--text", "value"}, "unsupported surface"},
		{[]string{"--surface", "release", "--file", "absent.txt"}, "input file is not readable"},
		{[]string{"--surface", "release"}, "no outbound input was given"},
	} {
		current := newBench(t)
		current.expect(t, current.leaf(each.arguments...), 2, each.says)
	}
	current := newBench(t)
	current.disk.failOn("Write", "/text-")
	current.expect(t, current.leaf("--surface", "ref", "--text", "value"), 2, "cannot stage an outbound input")
	named := newBench(t)
	named.expect(t, named.leaf("--text", syntheticHost, "--surface", "ref"), 1,
		"finding internal-host <input-text-1>:1")
}

func TestAnUnknownModeIsRefused(t *testing.T) {
	t.Parallel()

	for _, arguments := range [][]string{nil, {"leaf"}, {"other", "/world"}} {
		var stdout, stderr strings.Builder
		status := gate.Main(context.Background(), arguments, gate.Dependencies{Stdout: &stdout, Stderr: &stderr})
		if status != 2 || stderr.String() != "[public-safety] blocked scan-error unrecognized mode\n" {
			t.Errorf("%v: status %d, %q", arguments, status, stderr.String())
		}
	}
}

// closed is a stream that takes nothing.
type closed struct{}

func (closed) Write([]byte) (int, error) { return 0, errFake }

// A verdict that cannot be written is not a clean run, and findings block
// whether or not the working directory could be removed.
func TestAVerdictThatCannotBeSaidIsNotClean(t *testing.T) {
	t.Parallel()

	mute := func(dependencies *gate.Dependencies) { dependencies.Stdout = closed{} }
	current := newBench(t)
	current.expect(t, current.release(), 2, "", mute)
	pin := current.leaf()
	pin.Arguments = []string{"--print-pin"}
	current.expect(t, pin, 2, "", mute)

	kept := newBench(t)
	mustNot(t, kept.Write(outboundFile, syntheticHost+"\n"))
	kept.disk.failOn("RemoveAll", workDirectory)
	kept.expect(t, kept.release(), 1, "blocked, 1 finding(s)")
}

func TestThePlatformIsReportedOrRefused(t *testing.T) {
	t.Parallel()

	current := newBench(t)
	current.expect(t, current.leaf(), 2, "--surface is required")
	call := current.leaf()
	call.Arguments = []string{"--print-platform"}
	current.expect(t, call, 0, "linux_amd64\n")
	current.machine = "riscv64"
	current.expect(t, call, 2, "unsupported platform")

	// With no TMPDIR the working directory goes under /tmp.
	bare := newBench(t)
	bare.disk.makeDirectories("/tmp")
	unset := bare.release()
	unset.Environment["TMPDIR"] = ""
	bare.expect(t, unset, 0, "release: clean")
}

// Only the detector, the screened path, and the line of a record survive, and
// what a record leaves out is said to be unknown.
func TestARecordKeepsOnlyThreeFields(t *testing.T) {
	t.Parallel()

	for records, want := range map[string]string{
		`[1] "text" {"Other":1} {"DetectorName":"A"}`:                       "finding A <unknown>:0",
		`{"DetectorName":true,"SourceMetadata":{"Data":{"Filesystem":{}}}}`: "finding true <unknown>:0",
		`{"DetectorName":null,"SourceMetadata":{"Data":null}}`:              "finding <unknown> <unknown>:0",
		// A record that names nothing at all is dropped beside one that does.
		`{"DetectorName":"","SourceMetadata":{"Data":{"Filesystem":{"file":"","line":""}}}}` +
			`{"DetectorName":"D"}`: "finding D <unknown>:0",
		`{"DetectorName":"a\tb","SourceMetadata":{"Data":{"Filesystem":` +
			`{"file":false,"line":""}}}}`: `finding a\tb <unknown>:0`,
		`{"DetectorName":"B","SourceMetadata":{"Data":{"Filesystem":` +
			`{"file":"/elsewhere/input-7","line":3}}}}`: "finding B /elsewhere/input-7:3",
		`{"DetectorName":"C","SourceMetadata":{"Data":{"Filesystem":` +
			`{"file":"/staged/input-0","line":2}}}}`: "finding C " + outboundFile + ":2",
	} {
		current := newBench(t)
		current.scans.outbound = &answer{records: records, status: 183}
		current.expect(t, current.release(), 1, want)
	}
	for _, records := range []string{
		`{"DetectorName":["A"]}`,
		`{"DetectorName":"A","SourceMetadata":"text"}`,
		`{"DetectorName":"A","SourceMetadata":{"Data":"text"}}`,
		`{"DetectorName":"A","SourceMetadata":{"Data":{"Filesystem":"text"}}}`,
		`{"DetectorName":"A","SourceMetadata":{"Data":{"Filesystem":{"file":{}}}}}`,
		`{"DetectorName":"A","SourceMetadata":{"Data":{"Filesystem":{"line":[]}}}}`,
	} {
		current := newBench(t)
		current.scans.outbound = &answer{records: records, status: 183}
		current.expect(t, current.release(), 2, "did not match the expected record shape")
	}
}
