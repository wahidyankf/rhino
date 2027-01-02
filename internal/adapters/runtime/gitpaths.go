package runtime

import (
	"fmt"
	"slices"
	"sort"
	"strings"
	"unicode/utf8"
)

// regularFilePaths selects regular-file destinations from Git's raw
// NUL-delimited records. Raw Git metadata decides: destination modes 100644
// and 100755 are included, while symlinks, gitlinks, and deletions are
// excluded, and malformed or unmerged records refuse the whole selection.
func regularFilePaths(raw []byte) ([]string, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	if raw[len(raw)-1] != 0 || len(raw) >= 2 && raw[len(raw)-2] == 0 {
		return nil, errGitReturnedATruncatedRaw
	}
	fields := strings.Split(string(raw[:len(raw)-1]), "\x00")
	var paths []string
	for index := 0; index < len(fields); index += 2 {
		regular, err := regularRecord(fields[index:])
		if err != nil {
			return nil, err
		}
		if regular {
			paths = append(paths, fields[index+1])
		}
	}
	sort.Strings(paths)
	return slices.Compact(paths), nil
}

// regularRecord reads one raw record, and reports whether it leaves a
// regular file at a safe path.
func regularRecord(record []string) (bool, error) {
	if record[0] == "" {
		return false, errGitReturnedAnEmptyRaw
	}
	if len(record) < 2 || record[1] == "" {
		return false, errGitReturnedARawRecord
	}
	header, path := record[0], record[1]
	destinationMode, status, err := parseRawHeader(header)
	if err != nil {
		return false, err
	}
	if !utf8.ValidString(path) {
		return false, errGitUtf8RawPathname
	}
	if !gitRepositoryPath(path) {
		return false, fmt.Errorf("%w `%s`", errGitReturnedAnUnsafeRepository, path)
	}
	return (destinationMode == "100644" || destinationMode == "100755") && status != 'D', nil
}

// rawHeaderFields is how many fields one `git diff --raw` header holds.
const rawHeaderFields = 5

// parseRawHeader reads one `:src dst soid doid status` header and reports
// the destination mode with the change status.
func parseRawHeader(header string) (string, byte, error) {
	if !strings.HasPrefix(header, ":") {
		return "", 0, errGitReturnedAMalformedRaw
	}
	parts := strings.Split(header[1:], " ")
	if len(parts) != rawHeaderFields || slices.Contains(parts, "") {
		return "", 0, errGitReturnedAMalformedRaw
	}
	sourceMode, destinationMode, sourceID, destinationID, status := parts[0], parts[1], parts[2], parts[3], parts[4]
	if !validRawMode(sourceMode) || !validRawMode(destinationMode) {
		return "", 0, errGitRawFileMode
	}
	if !validRawObject(sourceMode, sourceID) || !validRawObject(destinationMode, destinationID) {
		return "", 0, errGitReturnedMalformedRawObject
	}
	code, err := rawStatus(status, sourceMode == "000000", destinationMode == "000000")
	if err != nil {
		return "", 0, err
	}
	return destinationMode, code, nil
}

// validRawObject reports whether an object ID is well formed, and all zero
// exactly when its mode says the side is missing.
func validRawObject(mode, id string) bool {
	return validRawID(id) && (mode == "000000") == allZero(id)
}

// rawStatus reads a one-letter change status, which has to agree with the
// sides that are missing: an add has no source, a delete no destination.
func rawStatus(status string, sourceMissing, destinationMissing bool) (byte, error) {
	if len(status) != 1 {
		return 0, errGitRawChangeStatus
	}
	consistent := map[byte]bool{
		'A': sourceMissing && !destinationMissing,
		'D': !sourceMissing && destinationMissing,
		'M': !sourceMissing && !destinationMissing,
		'T': !sourceMissing && !destinationMissing,
	}
	code := status[0]
	agrees, known := consistent[code]
	if !known {
		return 0, errGitRawChangeStatus
	}
	if !agrees {
		return 0, errGitReturnedInconsistentRawStatus
	}
	return code, nil
}

// validRawMode reports whether mode is a file mode Git records.
func validRawMode(mode string) bool {
	switch mode {
	case "000000", "100644", "100755", "120000", "160000":
		return true
	}
	return false
}

// validRawID reports whether id is a non-empty hexadecimal object ID of at
// most 64 characters: a full SHA-1 or SHA-256, or an abbreviation of one.
func validRawID(id string) bool {
	if id == "" || len(id) > 64 {
		return false
	}
	for i := range len(id) {
		character := id[i]
		if character >= '0' && character <= '9' || character >= 'a' && character <= 'f' || character >= 'A' && character <= 'F' {
			continue
		}
		return false
	}
	return true
}

// allZero reports whether value is an all-zero object ID.
func allZero(value string) bool {
	if value == "" {
		return false
	}
	for i := range len(value) {
		if value[i] != '0' {
			return false
		}
	}
	return true
}

// gitRepositoryPath reports whether a Git-returned path stays inside the
// repository: non-empty, never absolute, and no empty, current, or parent
// segment. A record Git cannot place inside the root is refused rather than
// projected into a child.
func gitRepositoryPath(path string) bool {
	if path == "" || strings.HasPrefix(path, "/") {
		return false
	}
	for segment := range strings.SplitSeq(path, "/") {
		if segment == "" || segment == "." || segment == ".." {
			return false
		}
	}
	return true
}
