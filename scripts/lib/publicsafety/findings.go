package publicsafety

import (
	"slices"
	"strings"
)

// ledger holds the findings of one screen, one printed line per entry.
type ledger struct {
	lines []string
}

// add records one finding. A name that holds a line break makes more than one
// line, and each is kept and counted.
func (l *ledger) add(detector, screened, line string) {
	finding := "[public-safety] finding " + detector + " " + screened + ":" + line
	l.lines = append(l.lines, strings.Split(finding, "\n")...)
}

// unique returns the recorded lines in byte order, each once.
func (l *ledger) unique() []string {
	sorted := slices.Clone(l.lines)
	slices.Sort(sorted)
	return slices.Compact(sorted)
}
