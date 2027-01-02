package publicsafety

import (
	"bytes"
	"regexp"
	"strconv"
	"strings"
)

// change is one file a commit added, copied, modified, renamed, or type changed.
type change struct {
	from string
	to   string
}

const errTruncated scanError = "a commit's change list is truncated"

// A change record holds one name, or two for a rename or a copy.
const (
	oneName  = 1
	twoNames = 2
)

// parseChanges reads NUL-separated name-status records. A rename or a copy
// holds two names.
func parseChanges(listing []byte) ([]change, error) {
	fields := terminated(listing)
	var changes []change
	for len(fields) > 0 {
		status := fields[0]
		names := oneName
		if strings.HasPrefix(status, "R") || strings.HasPrefix(status, "C") {
			names = twoNames
		}
		if len(fields) <= names {
			return nil, errTruncated
		}
		changes = append(changes, change{from: fields[1], to: fields[names]})
		fields = fields[names+1:]
	}
	return changes, nil
}

// addedLines reads one file's zero-context patch and returns the lines it adds,
// each at the line number it has after the change, with blank lines between, so
// a finding names a real place in that commit's file. It reports true for a
// binary change, whose added content a text patch cannot show.
func addedLines(patch []byte) ([]byte, bool) {
	hunk := regexp.MustCompile(`^@@ -[0-9,]+ \+([0-9]*)`)
	added := map[int]string{}
	line, last, inHunk := 0, 0, false
	for text := range strings.SplitSeq(strings.TrimSuffix(string(patch), "\n"), "\n") {
		switch {
		case strings.HasPrefix(text, "Binary files "):
			return nil, true
		case strings.HasPrefix(text, "@@ "):
			line, inHunk = hunkStart(hunk.FindStringSubmatch(text)), true
		case inHunk && strings.HasPrefix(text, "+"):
			added[line] = text[1:]
			last = max(last, line)
			line++
		}
	}
	var staged bytes.Buffer
	for number := 1; number <= last; number++ {
		staged.WriteString(added[number])
		staged.WriteByte('\n')
	}
	return staged.Bytes(), false
}

// startGroup is the group of a hunk header that holds the first new line.
const startGroup = 1

// hunkStart returns the first new line number of a hunk header, or zero.
func hunkStart(matched []string) int {
	if len(matched) <= startGroup {
		return 0
	}
	start, err := strconv.Atoi(matched[startGroup])
	if err != nil {
		return 0
	}
	return start
}
