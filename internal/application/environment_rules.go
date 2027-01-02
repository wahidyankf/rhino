// Environment rules that need no tree.

package application

import (
	"fmt"
	"slices"
	"strings"
)

func compareEnvironmentFindings(left, right EnvironmentFinding) int {
	if left.Rule != right.Rule {
		if left.Rule < right.Rule {
			return -1
		}
		return 1
	}
	if left.Path != right.Path {
		if left.Path < right.Path {
			return -1
		}
		return 1
	}
	switch {
	case left.Key < right.Key:
		return -1
	case left.Key > right.Key:
		return 1
	}
	return 0
}

func allowlisted(policy *environmentPolicy, finding EnvironmentFinding) bool {
	if !finding.HasKey {
		return false
	}
	for _, allow := range policy.allowlists {
		if allow.rule == finding.Rule && allow.path == finding.Path && allow.key == finding.Key {
			return true
		}
	}
	return false
}

// compileStaged checks the staged policy's patterns and returns the forbidden
// patterns, then the allowed ones.
func compileStaged(staged *stagedPolicy) ([]string, []string, error) {
	check := func(patterns []string) ([]string, error) {
		for _, pattern := range patterns {
			if leavesRootPattern(pattern) {
				return nil, fmt.Errorf("path pattern `%s` %w", pattern, errMustBeRelativeToThe)
			}
			if _, matchErr := Match(pattern, pattern); matchErr != nil {
				return nil, fmt.Errorf("%w `%s`: %s", errInvalidPathPattern, pattern, matchErr.Error())
			}
		}
		return patterns, nil
	}
	forbidden, err := check(staged.forbidden)
	if err != nil {
		return nil, nil, err
	}
	allowed, err := check(staged.allowed)
	if err != nil {
		return nil, nil, err
	}
	return forbidden, allowed, nil
}

func leavesRootPattern(pattern string) bool {
	if strings.HasPrefix(pattern, "/") {
		return true
	}
	return slices.Contains(strings.Split(pattern, "/"), "..")
}

func matchAny(patterns []string, path string) bool {
	for _, pattern := range patterns {
		if ok, err := Match(pattern, path); err == nil && ok {
			return true
		}
	}
	return false
}

// validateDetectorPolicy refuses a policy that names no exact checkable
// surface, before any file is opened.
func validateDetectorPolicy(policy *environmentPolicy) error {
	pairs := map[[2]string]bool{}
	for _, contract := range policy.contracts {
		if !isExactPath(contract.path) {
			return errContractPathsMustBeExact
		}
		for _, key := range contract.keys {
			if !isEnvironmentKey(key) || pairs[[2]string{contract.path, key}] {
				return errContractKeysMustBeUnique
			}
			pairs[[2]string{contract.path, key}] = true
		}
	}
	if err := validateDetectorSources(policy.detectors); err != nil {
		return err
	}
	rows := map[[3]string]bool{}
	for _, allow := range policy.allowlists {
		row := [3]string{allow.rule, allow.path, allow.key}
		if !allowlistComplete(&allow) || rows[row] {
			return errAllowlistsRequireUniqueExactRule
		}
		rows[row] = true
	}
	return nil
}

// validateDetectorSources requires each detector to name at least one exact
// source path, no path twice for one language.
func validateDetectorSources(detectors []environmentDetector) error {
	seen := map[[2]string]bool{}
	for _, detector := range detectors {
		if len(detector.paths) == 0 {
			return errEachDetectorRequiresOneOr
		}
		for _, path := range detector.paths {
			if !isExactPath(path) || seen[[2]string{detector.language, path}] {
				return errDetectorSourcePathsMustBe
			}
			seen[[2]string{detector.language, path}] = true
		}
	}
	return nil
}

// allowlistComplete reports whether an allowlist entry names its rule, an
// exact path, a key, a reason, an owner and an ISO expiry date.
func allowlistComplete(allow *environmentAllowlist) bool {
	return strings.TrimSpace(allow.rule) != "" && isExactPath(allow.path) &&
		isEnvironmentKey(allow.key) && strings.TrimSpace(allow.reason) != "" &&
		strings.TrimSpace(allow.owner) != "" && isISODate(allow.expiry)
}

// isRelativeFile answers whether a path names a file inside the root: no
// emptiness, no leading slash, no dot segments, no smuggled separators.
// Unlike an exact path it may carry glob metacharacters; the environment
// leaves never match globs, they only refuse them elsewhere.
func isRelativeFile(path string) bool {
	if strings.TrimSpace(path) == "" || strings.HasPrefix(path, "/") {
		return false
	}
	for part := range strings.SplitSeq(path, "/") {
		if part == "" || part == "." || part == ".." || strings.ContainsRune(part, '\\') {
			return false
		}
	}
	return true
}

func isEnvironmentKey(key string) bool {
	if key == "" || !isKeyHead(key[0]) {
		return false
	}
	for i := 1; i < len(key); i++ {
		if !isKeyHead(key[i]) && (key[i] < '0' || key[i] > '9') {
			return false
		}
	}
	return true
}

// isKeyHead reports whether a byte may open an environment key: an ASCII
// letter or an underscore.
func isKeyHead(c byte) bool {
	return c == '_' || 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z'
}

func backupPath(destination, target string) string {
	trimmed := strings.Trim(destination, "/")
	if trimmed == "" || trimmed == "." {
		return target
	}
	return trimmed + "/" + target
}
