// Stale and drifted harness adapter detection.

package application

import (
	"slices"
	"sort"
	"strings"

	"github.com/wahidyankf/rhino/internal/domain"
)

// Every declared marker-surface file that claims RHINO generation and that
// generation does not write, as `stale-marker` findings.
//
// A file generation owns -- one it writes, or any file under a family root
// or at an exact adapter path -- is never a stale marker: the adapter
// comparison already reports it.
func harnessStaleMarkers(decoded *harnessConfig, tree Tree, plan *harnessPlanResult, excluded []string, format Format) ([]string, Outcome, bool) {
	if len(decoded.markerSurfaces) == 0 {
		return nil, Outcome{}, false
	}
	for _, pattern := range decoded.markerSurfaces {
		if _, err := Match(pattern, "probe"); err != nil {
			return nil, reportRefused("harness-adapters", format,
				"harness.marker-surfaces: "+err.Error()), true
		}
	}
	var stale []string
	for _, path := range harnessMarkerCandidates(decoded, tree, plan, excluded) {
		marked, reason, failed := harnessHoldsMarker(tree, path)
		if failed {
			return nil, RefuseWith(format, domain.FileUnreadable,
				"[harness-adapters] "+path+": "+reason), true
		}
		if marked {
			stale = append(stale, path+": stale-marker")
		}
	}
	return stale, Outcome{}, false
}

// harnessMarkerCandidates lists, sorted, the files a marker surface governs
// that generation neither writes nor owns, nor the scan leaves alone.
func harnessMarkerCandidates(decoded *harnessConfig, tree Tree, plan *harnessPlanResult, excluded []string) []string {
	var local machineLocalPaths
	if decoded.localFiles != nil {
		local = harnessMachineLocalPaths(decoded)
	}
	unscanned := harnessFolded(decoded.unscanned)
	var candidates []string
	for _, path := range tree.Files() {
		if harnessExcluded(path, excluded) || local.holds(path) || unscanned[harnessFold(path)] || harnessGoverned(decoded.markerSurfaces, path) < 0 {
			continue
		}
		if _, present := plan.desired[path]; present || harnessUnderRoots(path, plan.transaction.Roots) {
			continue
		}
		candidates = append(candidates, path)
	}
	sort.Strings(candidates)
	return candidates
}

// harnessHoldsMarker reports whether a file holds the generated marker on any
// line, and refuses a file it cannot read.
func harnessHoldsMarker(tree Tree, path string) (bool, string, bool) {
	text, readErr := tree.Read(path)
	if readErr != nil {
		// Gone since the walk, or not text: neither can carry a marker.
		if readErr.Kind == ReadMissing || readErr.Kind == ReadNotText {
			return false, "", false
		}
		return false, readErr.Reason, true
	}
	for line := range strings.SplitSeq(text, "\n") {
		if strings.Contains(strings.ToLower(line), harnessGeneratedMarker) {
			return true, "", false
		}
	}
	return false, "", false
}

// harnessGoverned reports the index of the last surface covering a path, or
// -1 when no declared surface covers it. The last match rather than the
// first: where two surfaces cover one file, the later declaration is the
// more specific intent.
func harnessGoverned(patterns []string, path string) int {
	governed := -1
	for i, pattern := range patterns {
		if ok, err := Match(pattern, path); err == nil && ok {
			governed = i
		}
	}
	return governed
}

// harnessExcluded reports whether any directory on the way to a file is one
// the repository excludes. The file's own name is never tested.
func harnessExcluded(path string, excluded []string) bool {
	segments := strings.Split(path, "/")
	for _, segment := range segments[:len(segments)-1] {
		if slices.Contains(excluded, segment) {
			return true
		}
	}
	return false
}

// Compare every currently visible adapter against the complete desired
// model. It deliberately has no write port, so validation cannot repair
// drift.
func harnessDifferences(tree Tree, plan *harnessPlanResult) []string {
	var differences []string
	for _, path := range sortedHarnessMapKeys(plan.desired) {
		if difference := harnessReadDifference(tree, path, plan.desired[path]); difference != "" {
			differences = append(differences, path+": "+difference)
		}
	}
	for _, path := range tree.Files() {
		if _, present := plan.desired[path]; !present && harnessUnderRoots(path, plan.transaction.Roots) {
			differences = append(differences, path+": stale-adapter")
		}
	}
	sort.Strings(differences)
	return differences
}

// harnessReadDifference names how an adapter on disk differs from the one
// generation would write, or returns "" when it matches.
func harnessReadDifference(tree Tree, path, desired string) string {
	current, readErr := tree.Read(path)
	switch {
	case readErr == nil && current == desired:
		return ""
	case readErr == nil:
		return "divergent-adapter"
	case readErr.Kind == ReadMissing:
		return "missing-adapter"
	case readErr.Kind == ReadNotText:
		return "non-text-adapter"
	default:
		return "unreadable-adapter: " + readErr.Reason
	}
}
