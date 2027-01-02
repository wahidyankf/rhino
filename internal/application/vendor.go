// Vendor validation: declared portable roots stay free of declared terms.
//
// A root is scanned file by file; files outside every root, and files under
// an excluded binding root, are never read and never accused. An exception
// pairs one term with exact paths, so a broad exception cannot silently
// disable another term or another part of the tree. A root behind a link is
// never followed, and a file that cannot be read fails the run closed.

package application

import (
	"fmt"
	"slices"
	"strings"

	"github.com/wahidyankf/rhino/internal/application/config"
	repository "github.com/wahidyankf/rhino/internal/repository/domain"
)

// vendorException pairs one forbidden term with the exact paths it may appear
// in. The pairing is the rule: an exception never travels to another term.
type vendorException struct {
	term  string
	paths []string
}

// vendorPolicy is the declared portable-source vocabulary.
type vendorPolicy struct {
	roots                []string
	excludedBindingRoots []string
	forbiddenTerms       []string
	vocabularyExceptions []vendorException
}

// CheckVendor reports the declared vendor terms the portable roots hold.
func CheckVendor(document *config.Document, tree Tree) *Report {
	mapping, ok := document.PolicyGroup(groupGovernance, validatorVendor)
	if !ok {
		return undeclaredReport(validatorVendor, subjectFile, "policies.governance.vendor")
	}
	policy, refusal := decodeVendor(mapping)
	if refusal != nil {
		return vendorRefused(repository.ConfigUnusable, refusal.Error())
	}
	if reason := policy.declarationReason(); reason != "" {
		return vendorRefused(repository.ConfigUnusable, reason)
	}
	if linked := slices.IndexFunc(policy.roots, tree.PassesThroughLink); linked >= 0 {
		return vendorRefused(repository.FileUnreadable,
			policy.roots[linked]+": passes through a symbolic link, which RHINO never follows")
	}
	report := NewReport(validatorVendor, subjectFile)
	for _, path := range tree.Files() {
		if !policy.selects(path) {
			continue
		}
		text, absent, unreadable := readSelected(tree, path, path)
		if unreadable != "" {
			return vendorRefused(repository.FileUnreadable, unreadable)
		}
		if absent {
			continue
		}
		report.Scanned = append(report.Scanned, path)
		report.Inspected++
		report.Findings = append(report.Findings, vendorFindings(policy, path, text)...)
	}
	return report
}

// vendorFindings reports each forbidden term a file holds outside its exact
// exception.
func vendorFindings(policy vendorPolicy, path, text string) []Finding {
	var findings []Finding
	for _, term := range policy.forbiddenTerms {
		if strings.Contains(text, term) && !vendorExcepted(policy, path, term) {
			finding := NewFinding("forbidden-vendor-term", path,
				"a configured vendor term appears outside its exact exception")
			finding.Details = append(finding.Details, TextDetail("term", term))
			findings = append(findings, finding)
		}
	}
	return findings
}

// declarationReason refuses roots and exception paths that are not exact,
// and terms that are blank.
func (policy *vendorPolicy) declarationReason() string {
	if !all(policy.roots, isExactPath) || !all(policy.excludedBindingRoots, isExactPath) {
		return "vendor roots and excluded binding roots must be exact repository-relative paths"
	}
	if !all(policy.forbiddenTerms, isNotBlank) {
		return "vendor forbidden terms must not be empty"
	}
	for _, exception := range policy.vocabularyExceptions {
		if !isNotBlank(exception.term) || !all(exception.paths, isExactPath) {
			return "vendor exception terms and paths must be exact repository-relative paths"
		}
	}
	return ""
}

// selects reports whether a path sits under a vendor root and under no
// excluded binding root.
func (policy *vendorPolicy) selects(path string) bool {
	under := func(root string) bool { return vendorUnder(path, root) }
	return slices.ContainsFunc(policy.roots, under) && !slices.ContainsFunc(policy.excludedBindingRoots, under)
}

// decodeVendor projects the declared vendor vocabulary. Unknown keys refuse:
// a policy the tool silently ignored would be a check that never ran.
func decodeVendor(mapping map[string]any) (vendorPolicy, error) {
	var policy vendorPolicy
	for key := range mapping {
		if key != "roots" && key != "excluded-binding-roots" &&
			key != "forbidden-terms" && key != "vocabulary-exceptions" {
			return vendorPolicy{}, fmt.Errorf("%w `%s`", errPoliciesGovernanceVendorNamesUnknown, key)
		}
	}
	roots, err := decodeVendorStrings(mapping, "roots", "roots")
	if err != nil {
		return vendorPolicy{}, err
	}
	policy.roots = roots
	excluded, err := decodeVendorStrings(mapping, "excluded-binding-roots", "roots")
	if err != nil {
		return vendorPolicy{}, err
	}
	policy.excludedBindingRoots = excluded
	terms, err := decodeVendorStrings(mapping, "forbidden-terms", "terms")
	if err != nil {
		return vendorPolicy{}, err
	}
	policy.forbiddenTerms = terms
	exceptions, err := decodeVendorExceptions(mapping)
	if err != nil {
		return vendorPolicy{}, err
	}
	policy.vocabularyExceptions = exceptions
	return policy, nil
}

// decodeVendorStrings projects one declared string list. An absent key holds
// nothing; a present one must hold strings.
func decodeVendorStrings(mapping map[string]any, key, noun string) ([]string, error) {
	raw, present := mapping[key]
	if !present {
		return nil, nil
	}
	items, ok := raw.([]any)
	if !ok {
		return nil, fmt.Errorf("vendor.%s %w %s", key, errNamesNo, noun)
	}
	values := make([]string, 0, len(items))
	for _, item := range items {
		value, ok := item.(string)
		if !ok {
			return nil, fmt.Errorf("vendor.%s %w %s", key, errNamesNo, noun)
		}
		values = append(values, value)
	}
	return values, nil
}

// decodeVendorExceptions projects the exact term-and-path exceptions.
func decodeVendorExceptions(mapping map[string]any) ([]vendorException, error) {
	raw, present := mapping["vocabulary-exceptions"]
	if !present {
		return nil, nil
	}
	items, ok := raw.([]any)
	if !ok {
		return nil, errVocabularyExceptionsNoExceptions
	}
	exceptions := make([]vendorException, 0, len(items))
	for _, item := range items {
		exception, err := decodeVendorException(item)
		if err != nil {
			return nil, err
		}
		exceptions = append(exceptions, exception)
	}
	return exceptions, nil
}

// decodeVendorException decodes one exception: a term and the exact paths
// that may hold it.
func decodeVendorException(item any) (vendorException, error) {
	var none vendorException
	entry, found := item.(map[string]any)
	if !found {
		return none, errVocabularyExceptionsNoExceptions
	}
	if unknown, stray := unknownKey(entry, "term", keyPaths); stray {
		return none, fmt.Errorf("%w `%s`", errVendorVocabularyExceptionsNameUnknown, unknown)
	}
	term, found := entry["term"].(string)
	if !found {
		return none, errVocabularyExceptionsNoTerm
	}
	var paths []string
	if entry[keyPaths] != nil {
		rawPaths, ok := entry[keyPaths].([]any)
		if !ok {
			return none, errVocabularyExceptionsNoPaths
		}
		if paths, ok = textItems(rawPaths, nil); !ok {
			return none, errVocabularyExceptionsNoPaths
		}
	}
	return vendorException{term: term, paths: paths}, nil
}

// vendorUnder answers whether a path is the root itself or lives under it: a
// name that merely shares the root's prefix is outside it.
func vendorUnder(path, root string) bool {
	return path == root || strings.HasPrefix(path, root+"/")
}

// vendorExcepted answers whether an exact exception covers this term at this
// path. The term and the path must both match; neither travels alone.
func vendorExcepted(policy vendorPolicy, path, term string) bool {
	for _, exception := range policy.vocabularyExceptions {
		if exception.term != term {
			continue
		}
		if slices.Contains(exception.paths, path) {
			return true
		}
	}
	return false
}

// vendorRefused is a vendor run that did not happen.
func vendorRefused(code repository.ErrorCode, reason string) *Report {
	report := NewReport(validatorVendor, subjectFile)
	report.Refusal = &reason
	report.RefusalCode = code
	return report
}
