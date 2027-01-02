package publicsafety

import (
	"context"
	"strings"
)

const (
	errCanaryDirectory scanError = "cannot create the canary directory"
	errCanaryWrite     scanError = "cannot write the inert canary"
	errCanaryScan      scanError = "the canary scan could not complete: the scanner cannot be trusted"
	errCanaryLeak      scanError = "the canary value reached the output: the sanitizer cannot be trusted"
	errCanarySilent    scanError = "the canary produced no detection: the scanner cannot be trusted"
	errCanaryKept      scanError = "the canary directory survived"
)

// canaryValue assembles a locally fabricated, unissued marker, and returns it
// with the part after its prefix. The pinned detector accepts this shape, and
// verification is off. Fragments keep the complete marker out of committed
// sources.
func canaryValue() (string, string) {
	payload := strings.Join([]string{"7mQ2vN9rA", "5xK8bT3wC", "6dR1zH4pF", "0sJ7uL2eV"}, "")
	return strings.Join([]string{"ghp", payload}, "_"), payload
}

// canary proves detection and non-disclosure before any real material is read.
// It keeps its own findings, so a proof never becomes a real finding.
func (s *session) canary(ctx context.Context, program string, shapes []shape) error {
	directory, err := s.Files.MakeTemporary(s.work, "canary.*")
	if err != nil {
		return errCanaryDirectory
	}
	value, payload := canaryValue()
	if err := s.Files.Write(directory+"/canary.txt", []byte(value+"\n")); err != nil {
		return errCanaryWrite
	}
	proof := &screening{Dependencies: s.Dependencies, shapes: shapes, labels: nil, found: ledger{lines: nil}}
	scanErr := proof.credentials(ctx, program, directory)
	removeErr := s.Files.RemoveAll(directory)
	captured := strings.Join(proof.found.lines, "\n")
	switch {
	case scanErr != nil:
		return errCanaryScan
	case strings.Contains(captured, value) || strings.Contains(captured, payload):
		return errCanaryLeak
	case len(proof.found.lines) == 0:
		return errCanarySilent
	case removeErr != nil || s.Files.Exists(directory):
		return errCanaryKept
	default:
		return nil
	}
}
