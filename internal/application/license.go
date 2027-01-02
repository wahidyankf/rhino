// License validation: configured license paths, identifiers, and digests.
//
// A path can require exact identifiers, a SHA-256 digest, or both; omitted
// checks are never supplied here. Exclusions are exact repository-relative
// paths, skipped before any read. A path behind a link is never followed,
// and a path that cannot be read fails the run closed.

package application

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"slices"
	"strings"

	"github.com/wahidyankf/rhino/internal/application/config"
	repository "github.com/wahidyankf/rhino/internal/repository/domain"
)

// licensePath is one declared license file with its optional checks.
type licensePath struct {
	path        string
	identifiers []string
	sha256      *string
	hasDigest   bool
}

// checkLicense reports the configured license paths that miss a declared
// identifier or digest.
func checkLicense(document *config.Document, tree Tree) *Report {
	mapping, ok := document.PolicyGroup("conventions", validatorLicense)
	if !ok {
		return undeclaredReport(validatorLicense, "license file", "policies.conventions.license")
	}
	paths, exclusions, refusal := decodeLicense(mapping)
	if refusal != nil {
		return licenseRefused(repository.ConfigUnusable, refusal.Error())
	}
	if !all(exclusions, licenseExactPath) {
		return licenseRefused(repository.ConfigUnusable,
			"license exclusions must be exact repository-relative paths")
	}
	report := NewReport(validatorLicense, "license file")
	seen := map[string]bool{}
	for i := range paths {
		entry := &paths[i]
		if !licenseExactPath(entry.path) {
			return licenseRefused(repository.ConfigUnusable,
				"license paths must be exact repository-relative paths")
		}
		if seen[entry.path] {
			return licenseRefused(repository.ConfigUnusable, "license paths must not repeat")
		}
		seen[entry.path] = true
		if slices.Contains(exclusions, entry.path) {
			continue
		}
		if code, reason := inspectLicense(tree, entry, report); reason != "" {
			return licenseRefused(code, reason)
		}
	}
	return report
}

// inspectLicense checks one license file's identifiers and digest. A file
// that is absent is a finding; one that cannot be read refuses.
func inspectLicense(tree Tree, entry *licensePath, report *Report) (repository.ErrorCode, string) {
	if entry.hasDigest && !isLicenseDigest(*entry.sha256) {
		return repository.ConfigUnusable, "a license sha256 must be 64 lowercase hexadecimal characters"
	}
	linked := entry.path + ": " + entry.path + " passes through a symbolic link, which RHINO never follows"
	if tree.PassesThroughLink(entry.path) {
		return repository.FileUnreadable, linked
	}
	text, readErr := tree.Read(entry.path)
	if readErr != nil {
		switch readErr.Kind {
		case ReadMissing:
			report.Findings = append(report.Findings,
				NewFinding("missing-license", entry.path, "the configured license file is absent"))
			return repository.FileUnreadable, ""
		case ReadNotText:
			return repository.FileUnreadable, entry.path + ": holds no text"
		case ReadEscapes:
			return repository.FileUnreadable, linked
		default:
			return repository.FileUnreadable, entry.path + ": " + readErr.Reason
		}
	}
	report.Scanned = append(report.Scanned, entry.path)
	report.Inspected++
	report.Findings = append(report.Findings, licenseFindings(entry, text)...)
	return repository.FileUnreadable, ""
}

// licenseFindings reports each configured identifier a license lacks, and a
// digest that does not match.
func licenseFindings(entry *licensePath, text string) []Finding {
	var findings []Finding
	for _, identifier := range entry.identifiers {
		if !strings.Contains(text, identifier) {
			finding := NewFinding("license-identifier-mismatch", entry.path,
				"the configured license identifier is absent")
			finding.Details = append(finding.Details, TextDetail("identifier", identifier))
			findings = append(findings, finding)
		}
	}
	if entry.hasDigest && licenseDigestOf(text) != *entry.sha256 {
		findings = append(findings,
			NewFinding("license-digest-mismatch", entry.path, "the configured license digest does not match"))
	}
	return findings
}

// decodeLicense projects the declared license policy. Unknown keys refuse:
// a policy the tool silently ignored would be a check that never ran.
func decodeLicense(mapping map[string]any) ([]licensePath, []string, error) {
	if unknown, stray := unknownKey(mapping, keyPaths, "exclusions"); stray {
		return nil, nil, fmt.Errorf("%w `%s`", errPoliciesConventionsLicenseNamesUnknown, unknown)
	}
	var rawPaths []any
	if mapping[keyPaths] != nil {
		var ok bool
		rawPaths, ok = mapping[keyPaths].([]any)
		if !ok {
			return nil, nil, errLicensePathsNoLicensePaths
		}
	}
	rawExclusions, ok := mapping["exclusions"].([]any)
	if mapping["exclusions"] != nil && !ok {
		return nil, nil, errLicenseExclusionsNoExclusions
	}
	exclusions, ok := textItems(rawExclusions, isNotBlank)
	if !ok {
		return nil, nil, errLicenseExclusionsNoExclusion
	}
	paths := make([]licensePath, 0, len(rawPaths))
	for _, item := range rawPaths {
		path, err := decodeLicensePath(item)
		if err != nil {
			return nil, nil, err
		}
		paths = append(paths, path)
	}
	return paths, exclusions, nil
}

// decodeLicensePath decodes one license path: where it is, the identifiers
// it must hold and its optional digest.
func decodeLicensePath(item any) (licensePath, error) {
	var none licensePath
	entry, ok := item.(map[string]any)
	if !ok {
		return none, errLicensePathsNoLicensePath
	}
	if unknown, stray := unknownKey(entry, keyPath, "identifiers", "sha256"); stray {
		return none, fmt.Errorf("%w `%s`", errLicensePathsUnknownKey, unknown)
	}
	path := valueAs[string](entry[keyPath])
	if strings.TrimSpace(path) == "" {
		return none, errLicensePathsNoLicensePath
	}
	var identifiers []string
	if entry["identifiers"] != nil {
		rawIdentifiers, ok := entry["identifiers"].([]any)
		if !ok {
			return none, errLicensePathsNoLicenseIdentifiers
		}
		if identifiers, ok = textItems(rawIdentifiers, func(identifier string) bool { return identifier != "" }); !ok {
			return none, errLicensePathsNoLicenseIdentifier
		}
	}
	var digest *string
	if entry["sha256"] != nil {
		text, ok := entry["sha256"].(string)
		if !ok {
			return none, errLicensePathsNoLicenseDigest
		}
		digest = &text
	}
	return licensePath{path: path, identifiers: identifiers, sha256: digest, hasDigest: digest != nil}, nil
}

// licenseExactPath answers whether a path names one exact file: no empty
// parts, no climbing, no absolute root, and no glob characters that would
// quietly widen one file into many.
func licenseExactPath(path string) bool {
	if strings.TrimSpace(path) == "" || strings.HasPrefix(path, "/") {
		return false
	}
	for part := range strings.SplitSeq(path, "/") {
		if part == "" || part == "." || part == ".." {
			return false
		}
		if strings.Contains(part, "\\") {
			return false
		}
		if strings.ContainsAny(part, "*?[]{}") {
			return false
		}
	}
	return true
}

// licenseDigestOf hashes file text the way the declared digest was computed.
func licenseDigestOf(text string) string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte(text)))
}

// isLicenseDigest answers whether a value has the shape of a SHA-256 digest:
// 64 lowercase hexadecimal characters, nothing else.
func isLicenseDigest(value string) bool {
	if len(value) != hex.EncodedLen(sha256.Size) {
		return false
	}
	for i := range len(value) {
		char := value[i]
		if (char < '0' || char > '9') && (char < 'a' || char > 'f') {
			return false
		}
	}
	return true
}

// licenseRefused is a license run that did not happen.
func licenseRefused(code repository.ErrorCode, reason string) *Report {
	report := NewReport(validatorLicense, "license file")
	report.Refusal = &reason
	report.RefusalCode = code
	return report
}
