package publicsafety

import (
	"context"
	"slices"
	"strconv"
	"strings"
)

// The exit statuses of the scanner's --fail contract.
const (
	scannerNothing  = 0
	scannerFindings = 183
)

const (
	errScanIncomplete  scanError = "the credential scan did not complete"
	errScanUndescribed scanError = "the scanner reported findings it did not describe"
)

// stagedPrefix starts the file name of a staged copy of an input.
const stagedPrefix = "/input-"

// screening holds what one pass over a set of inputs needs and finds.
type screening struct {
	Dependencies

	shapes []shape
	labels []string
	found  ledger
}

// path returns the candidate, or a placeholder when it is itself prohibited.
func (s *screening) path(ctx context.Context, candidate string) (string, error) {
	candidate = strings.TrimRight(candidate, "\n")
	for _, row := range s.shapes {
		matched, err := s.Matcher.Matches(ctx, row.pattern, candidate)
		if err != nil {
			return "", errMatch
		}
		if matched {
			return blockedPath, nil
		}
	}
	return candidate, nil
}

// shapesOf records every line of file that matches a shape, under label.
func (s *screening) shapesOf(ctx context.Context, label, file string) error {
	screened, err := s.path(ctx, label)
	if err != nil {
		return err
	}
	for _, row := range s.shapes {
		lines, err := s.Matcher.Lines(ctx, row.pattern, file)
		if err != nil {
			return errMatch
		}
		for _, line := range lines {
			if line != "" {
				s.found.add(row.class, screened, line)
			}
		}
	}
	return nil
}

// named returns the label a staged copy was made from. Another path is returned
// as the scanner read it.
func (s *screening) named(path string) string {
	suffix := path
	if _, after, staged := strings.CutLast(path, stagedPrefix); staged {
		suffix = after
	}
	index, err := strconv.Atoi(suffix)
	if err != nil || index < 0 || index >= len(s.labels) {
		return path
	}
	return s.labels[index]
}

// credentials runs the scanner over directory and records what it reports.
// Only three fields of a record survive.
func (s *screening) credentials(ctx context.Context, program, directory string) error {
	stream, status := s.Scanner.Scan(ctx, program, directory)
	records, err := parseRecords(stream)
	if err != nil {
		return err
	}
	if status != scannerNothing && status != scannerFindings {
		return errScanIncomplete
	}
	// A run that exits on findings and names none is not a clean scan.
	if status == scannerFindings && !slices.ContainsFunc(records, func(r record) bool { return !r.blank() }) {
		return errScanUndescribed
	}
	for _, reported := range records {
		if reported.blank() {
			continue
		}
		screened, err := s.path(ctx, s.named(orUnknown(reported.file)))
		if err != nil {
			return err
		}
		line := reported.line
		if line == "" {
			line = "0"
		}
		s.found.add(orUnknown(reported.detector), screened, line)
	}
	return nil
}

// orUnknown names what a record left empty. Such a record still blocks.
func orUnknown(value string) string {
	if value == "" {
		return unknown
	}
	return value
}
