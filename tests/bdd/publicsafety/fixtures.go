package publicsafety

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"strings"
)

// The places of the feature and the shipped shape set, relative to a test
// package three levels below the module root.
const (
	FeaturePath = "../../../specs/behaviours/public-safety.feature"
	shippedPath = "../../../scripts/public-safety/shapes.txt"
)

// The directories of a scenario.
const (
	// HomeDirectory holds the shape set the screen reads by default.
	HomeDirectory = "home"
	// TemporaryDirectory is the run's TMPDIR.
	TemporaryDirectory = "tmp"
	// CacheDirectory is the default scanner cache.
	CacheDirectory = "cache"
)

const (
	shapesFile = "shapes.txt"
	cleanFile  = "clean.txt"
	notesFile  = "notes.txt"
	clean      = "nothing to see\n"
)

// The literals the steps and cases repeat.
const (
	prePush          = "pre-push"
	pullRequest      = "pull-request"
	surfaceBaseline  = "baseline"
	surfaceDiff      = "diff"
	surfaceRelease   = "release"
	optionSurface    = "--surface"
	optionShapes     = "--shapes"
	scannerVariable  = "PUBLIC_SAFETY_SCANNER"
	sharedFile       = "shared.md"
	scratchFile      = "new.md"
	canaryIncomplete = "the canary scan could not complete"
	canaryDisclosed  = "the canary value reached the output"
)

// SyntheticName is an account name that belongs to nobody.
const SyntheticName = "zz-synthetic-31415"

// privateAddress is assembled at run time so that no tracked file carries it.
func privateAddress() string { return strings.Join([]string{"10", "1", "2", "3"}, ".") }

// digestOf is the SHA-256 digest of content, in hexadecimal.
func digestOf(content string) string {
	sum := sha256.Sum256([]byte(content))
	return hex.EncodeToString(sum[:])
}

// ShippedShapes reads the shape set the repository ships.
func ShippedShapes() (string, error) {
	content, err := os.ReadFile(shippedPath)
	if err != nil {
		return "", fmt.Errorf("read the shipped shape set: %w", err)
	}
	return string(content), nil
}

// syntheticShapes names nothing real. The shipped set is generic by contract,
// and a private term in a test would be the leak it screens for.
func syntheticShapes() string {
	return "# synthetic shape set\n" +
		"maintainer-path regex /Users/" + SyntheticName + "(/|$)\n" +
		"internal-host regex synthetic-host-[0-9]{4}[.]invalid\n"
}

// inertPayload and inertCredential assemble a locally fabricated, unissued
// marker only at run time.
func inertPayload() string {
	return strings.Join([]string{"8nW3cP6aB", "4yL9dU2xD", "7eS0qJ5rG", "1tM8vK3fZ"}, "")
}

func inertCredential() string {
	return strings.Join([]string{"ghp", inertPayload()}, "_")
}

// canaryPayload is the part of the program's own canary after its prefix.
func canaryPayload() string {
	return strings.Join([]string{"7mQ2vN9rA", "5xK8bT3wC", "6dR1zH4pF", "0sJ7uL2eV"}, "")
}

// pinTable is the approved digest table, copied from the release assets.
func pinTable() map[string]string {
	return map[string]string{
		"darwin_amd64": "1515710bb16be5653ca9986c27ecd1a0e7536fc6e53ad46f7100992692f6a05f",
		"darwin_arm64": "1af86cf30c1cc5c1735ec6af9292b399ec9bed3ff1b30be13fcbfd4a30ab449a",
		"linux_amd64":  "f863ea3a8d786f7d097870496c977944cce7372a2fe1e56707d965016e543ece",
		"linux_arm64":  "57bfcc0988aae3f2ef97e74abe1138cf37a8fbd84dd26299062c77a6a6b125dd",
	}
}

// ApprovedDigest is the digest the table approves for platform.
func ApprovedDigest(platform string) string { return pinTable()[platform] }

// screenCall is a screen of the named surface over the synthetic shape set,
// run from the scenario's root with relative paths.
func screenCall(program, surface string, arguments ...string) Call {
	return Call{
		Gate:        false,
		Directory:   "",
		Arguments:   append([]string{optionSurface, surface, optionShapes, shapesFile}, arguments...),
		Environment: map[string]string{scannerVariable: program},
	}
}

// prepare writes the synthetic shape set and a clean file, and installs a
// scanner with the given behaviour.
func prepare(driver Driver, mode string) (string, error) {
	if err := driver.Write(shapesFile, syntheticShapes()); err != nil {
		return "", err
	}
	if err := driver.Write(cleanFile, clean); err != nil {
		return "", err
	}
	return driver.Scanner(mode)
}
