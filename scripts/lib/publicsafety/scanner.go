package publicsafety

import (
	"context"
	"strings"
)

const (
	errNamedScanner   scanError = "the named scanner is not executable"
	errPlatform       scanError = "unsupported platform: refusing to scan"
	errNoDigest       scanError = "unsupported platform: no approved digest"
	errNoCache        scanError = "cannot create the scanner cache"
	errDownload       scanError = "cannot download the pinned scanner"
	errDownloadDigest scanError = "cannot digest the downloaded scanner"
	errDigestMismatch scanError = "scanner digest mismatch: refusing to extract"
	errNoStage        scanError = "cannot create a staging directory for the scanner"
	errExtract        scanError = "cannot extract the pinned scanner"
	errMakeExecutable scanError = "cannot make the scanner executable"
	errNotExecutable  scanError = "the scanner is not executable after extraction"
	errRecord         scanError = "cannot record what was extracted"
	errPublish        scanError = "cannot publish the scanner cache entry"
	errCacheNoScanner scanError = "the scanner cache entry holds no executable scanner: remove the scanner cache directory and run again"
	errCacheNoStamp   scanError = "the cached scanner carries no record of what was extracted: remove the scanner cache directory and run again"
	errCacheDigest    scanError = "cannot digest the cached scanner"
	errCacheStamp     scanError = "cannot read the record of what was extracted"
	errCacheMismatch  scanError = "the cached scanner does not match what was extracted: refusing to run it"
)

// stampSuffix names the record of what was extracted, beside the scanner.
const stampSuffix = ".sha256"

// cacheRoot is the scanner cache, outside the repository.
func cacheRoot(getenv func(string) string) string {
	if directory := getenv("PUBLIC_SAFETY_CACHE"); directory != "" {
		return directory
	}
	base := getenv("XDG_CACHE_HOME")
	if base == "" {
		base = getenv("HOME") + "/.cache"
	}
	return base + "/ose-public-safety"
}

// verify checks a cache entry instead of trusting it. The archive digest is
// checked once, at download; the stamp carries that check forward. It fails
// closed rather than downloading again, and prints no path.
func (s *session) verify(ctx context.Context, program string) error {
	stamp := program + stampSuffix
	if !s.Files.Executable(program) {
		return errCacheNoScanner
	}
	if !s.Files.Readable(stamp) {
		return errCacheNoStamp
	}
	actual, err := s.Tools.Digest(ctx, program)
	if err != nil {
		return errCacheDigest
	}
	recorded, err := s.Files.Read(stamp)
	if err != nil {
		return errCacheStamp
	}
	if actual != strings.TrimRight(string(recorded), "\n") {
		return errCacheMismatch
	}
	return nil
}

// resolveScanner returns the scanner to run. A named scanner is not a bypass:
// it has to pass the canary.
func (s *session) resolveScanner(ctx context.Context) (string, error) {
	if named := s.Getenv("PUBLIC_SAFETY_SCANNER"); named != "" {
		if !s.Files.Executable(named) {
			return "", errNamedScanner
		}
		return named, nil
	}
	platform, ok := platformName(s.Dependencies)
	if !ok {
		return "", errPlatform
	}
	want, ok := approvedDigest(platform)
	if !ok {
		return "", errNoDigest
	}
	parent := cacheRoot(s.Getenv) + "/" + scannerName + "/" + scannerVersion
	entry := parent + "/" + platform
	program := entry + "/" + scannerName
	if s.Files.Executable(program) {
		return program, s.verify(ctx, program)
	}
	if err := s.bootstrap(ctx, parent, platform, want); err != nil {
		return "", err
	}
	return program, s.publish(ctx, entry)
}

// bootstrap downloads the pinned archive, checks its digest, and unpacks it
// with its stamp into a staging directory beside the cache entry. This is the
// only network access of the gate.
func (s *session) bootstrap(ctx context.Context, parent, platform, want string) error {
	if err := s.Files.MakeDirectories(parent); err != nil {
		return errNoCache
	}
	archive := s.work + "/" + scannerName + ".tar.gz"
	url := releaseURL + scannerVersion + "/" + scannerName + "_" + scannerVersion + "_" + platform + ".tar.gz"
	if err := s.Tools.Download(ctx, url, archive); err != nil {
		return errDownload
	}
	actual, err := s.Tools.Digest(ctx, archive)
	if err != nil {
		return errDownloadDigest
	}
	if actual != want {
		return errDigestMismatch
	}
	stage, err := s.Files.MakeTemporary(parent, ".stage.*")
	if err != nil {
		return errNoStage
	}
	s.stage = stage
	return s.unpack(ctx, archive, stage+"/"+scannerName)
}

// unpack extracts the scanner into the staging directory and stamps it.
func (s *session) unpack(ctx context.Context, archive, program string) error {
	if err := s.Tools.Extract(ctx, archive, s.stage); err != nil {
		return errExtract
	}
	if err := s.Files.MakeExecutable(program); err != nil {
		return errMakeExecutable
	}
	if !s.Files.Executable(program) {
		return errNotExecutable
	}
	digest, err := s.Tools.Digest(ctx, program)
	if err != nil {
		return errRecord
	}
	if err := s.Files.Write(program+stampSuffix, []byte(digest+"\n")); err != nil {
		return errRecord
	}
	return s.verify(ctx, program)
}

// publish renames the whole staged entry into place in one step, so no run
// sees a scanner without its stamp. A run that loses the race finds the entry
// there, keeps it, and discards its own.
func (s *session) publish(ctx context.Context, entry string) error {
	// An empty entry left by an earlier run is cleared first. A published one
	// holds two files, so this cannot remove a winner's.
	s.Files.ClearEmpty(entry)
	if !s.Files.Exists(entry) {
		if s.Files.Rename(s.stage, entry) == nil {
			s.stage = ""
			return nil
		}
		// Another run may have published between the test and the rename.
		if !s.Files.Exists(entry) {
			return errPublish
		}
	}
	// A staging directory that stays is removed on exit; no run reads one.
	if s.Files.RemoveAll(s.stage) == nil {
		s.stage = ""
	}
	return s.verify(ctx, entry+"/"+scannerName)
}
