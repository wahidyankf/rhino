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
	if len(raw) < 1 || raw[len(raw)-1] != 0 || len(raw) >= 2 && raw[len(raw)-1] == 0 && raw[len(raw)-2] == 0 {
		return nil, errGitReturnedATruncatedRaw
	}
	fields := strings.Split(string(raw[:len(raw)-1]), "\x00")
	var paths []string
	for index := 0; index < len(fields); index += 2 {
		header := fields[index]
		if header == "" {
			return nil, errGitReturnedAnEmptyRaw
		}
		if index+1 >= len(fields) || fields[index+1] == "" {
			return nil, errGitReturnedARawRecord
		}
		path := fields[index+1]
		destinationMode, status, err := parseRawHeader(header)
		if err != nil {
			return nil, err
		}
		if !utf8.ValidString(path) {
			return nil, errGitUtf8RawPathname
		}
		if !gitRepositoryPath(path) {
			return nil, fmt.Errorf("%w `%s`", errGitReturnedAnUnsafeRepository, path)
		}
		if (destinationMode == "100644" || destinationMode == "100755") && status != 'D' {
			paths = append(paths, path)
		}
	}
	sort.Strings(paths)
	out := paths[:0]
	for _, path := range paths {
		if len(out) == 0 || out[len(out)-1] != path {
			out = append(out, path)
		}
	}
	return out, nil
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
	if len(parts) != rawHeaderFields {
		return "", 0, errGitReturnedAMalformedRaw
	}
	if slices.Contains(parts, "") {
		return "", 0, errGitReturnedAMalformedRaw
	}
	sourceMode, destinationMode, sourceID, destinationID, status := parts[0], parts[1], parts[2], parts[3], parts[4]
	if !validRawMode(sourceMode) || !validRawMode(destinationMode) {
		return "", 0, errGitRawFileMode
	}
	if !validRawID(sourceID) || !validRawID(destinationID) ||
		(sourceMode == "000000") != allZero(sourceID) ||
		(destinationMode == "000000") != allZero(destinationID) {
		return "", 0, errGitReturnedMalformedRawObject
	}
	if len(status) != 1 {
		return "", 0, errGitRawChangeStatus
	}
	code := status[0]
	if code >= '0' && code <= '9' || code != 'A' && code != 'D' && code != 'M' && code != 'T' {
		return "", 0, errGitRawChangeStatus
	}
	sourceMissing := sourceMode == "000000"
	destinationMissing := destinationMode == "000000"
	inconsistent := false
	switch code {
	case 'A':
		inconsistent = !sourceMissing || destinationMissing
	case 'D':
		inconsistent = sourceMissing || !destinationMissing
	case 'M', 'T':
		inconsistent = sourceMissing || destinationMissing
	}
	if inconsistent {
		return "", 0, errGitReturnedInconsistentRawStatus
	}
	return destinationMode, code, nil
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
