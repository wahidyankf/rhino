// Traceability validation: declared artifacts exist and link as declared.
//
// Each artifact pairs a simple identifier with an exact repository-relative
// path, and each relationship names two declared artifacts the source must
// reach by a local link. A name the configuration never declared, or a shape
// the configuration never described, fails the run closed: a check that
// silently ignored what it could not read would be a check that never ran.

package application

import (
	"fmt"
	"sort"

	"github.com/wahidyankf/rhino/internal/application/config"
	repository "github.com/wahidyankf/rhino/internal/repository/domain"
)

// traceabilityArtifact pairs a simple identifier with the exact path it claims.
type traceabilityArtifact struct {
	id   string
	path string
}

// traceabilityRelationship names two declared artifacts the source must link.
type traceabilityRelationship struct {
	from string
	to   string
}

// CheckTraceability reports the declared artifacts that are absent or do not
// link as declared.
func CheckTraceability(document *config.Document, tree Tree) *Report {
	mapping, ok := document.PolicyGroup(groupGovernance, validatorTraceability)
	if !ok {
		return undeclaredReport(validatorTraceability, "artifact", "policies.governance.traceability")
	}
	artifacts, relationships, refusal := decodeTraceability(mapping)
	if refusal != nil {
		return traceabilityRefused(repository.ConfigUnusable, refusal.Error())
	}
	byID, reason := traceabilityArtifacts(artifacts, relationships)
	if reason != "" {
		return traceabilityRefused(repository.ConfigUnusable, reason)
	}
	report := NewReport(validatorTraceability, "artifact")
	contents, unreadable := readTraceabilityArtifacts(tree, byID, report)
	if unreadable != "" {
		return traceabilityRefused(repository.FileUnreadable, unreadable)
	}
	for _, relationship := range relationships {
		source := byID[relationship.from]
		target := byID[relationship.to]
		text, present := contents[relationship.from]
		if !present {
			continue
		}
		// A missing source is already reported as itself: with no text to
		// read, there is no link to accuse, only an artifact to restore.
		if !readmeTargets(source, text)[target] {
			finding := NewFinding("missing-traceability-relationship", source,
				"the declared artifact relationship has no matching local link")
			finding.Details = append(finding.Details, TextDetail("target", target))
			report.Findings = append(report.Findings, finding)
		}
	}
	return report
}

// traceabilityArtifacts indexes the declared artifacts' paths by identifier,
// or returns why the declaration is unusable.
func traceabilityArtifacts(artifacts []traceabilityArtifact, relationships []traceabilityRelationship) (map[string]string, string) {
	byID := make(map[string]string, len(artifacts))
	for _, artifact := range artifacts {
		// The identifier rule is the layer simple-name rule: lowercase
		// ASCII letters, digits, and hyphens, shared so an editor and this
		// check agree on what a name is.
		if !isLayerSimpleName(artifact.id) || !isExactPath(artifact.path) {
			return nil, "traceability artifacts require unique simple identifiers and exact repository-relative paths"
		}
		if _, repeated := byID[artifact.id]; repeated {
			return nil, "traceability artifact identifiers must not repeat"
		}
		byID[artifact.id] = artifact.path
	}
	for _, relationship := range relationships {
		_, fromDeclared := byID[relationship.from]
		_, toDeclared := byID[relationship.to]
		if !fromDeclared || !toDeclared {
			return nil, "every traceability relationship must name declared artifacts"
		}
	}
	return byID, ""
}

// readTraceabilityArtifacts reads every declared artifact in identifier order,
// so two runs produce byte-identical output. A missing artifact is a finding;
// one that cannot be read refuses the run with the returned reason.
func readTraceabilityArtifacts(tree Tree, byID map[string]string, report *Report) (map[string]string, string) {
	contents := make(map[string]string, len(byID))
	ids := make([]string, 0, len(byID))
	for id := range byID {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, ident := range ids {
		path := byID[ident]
		text, missing, refusal := readSelected(tree, path, path)
		if refusal != "" {
			return nil, refusal
		}
		if missing {
			report.Findings = append(report.Findings, NewFinding("missing-traceability-artifact", path,
				"the declared traceability artifact is absent"))
			continue
		}
		report.Scanned = append(report.Scanned, path)
		report.Inspected++
		contents[ident] = text
	}
	return contents, ""
}

// decodeTraceability projects the declared artifact vocabulary. Unknown keys
// refuse: a policy the tool silently ignored would be a check that never ran.
// An absent list holds nothing; a present one must hold mappings.
func decodeTraceability(mapping map[string]any) ([]traceabilityArtifact, []traceabilityRelationship, error) {
	if unknown, stray := unknownKey(mapping, "artifacts", "relationships"); stray {
		return nil, nil, fmt.Errorf("%w `%s`", errPoliciesGovernanceTraceabilityNamesUnknown, unknown)
	}
	artifacts, err := decodeTraceabilityArtifacts(mapping)
	if err != nil {
		return nil, nil, err
	}
	relationships, err := decodeTraceabilityRelationships(mapping)
	if err != nil {
		return nil, nil, err
	}
	return artifacts, relationships, nil
}

// decodeTraceabilityArtifacts projects the declared artifacts. An entry that
// is not a mapping, or that names no identifier or path, reads as empty and
// fails the semantic check below: the run still refuses, with the one
// message that describes what an artifact has to be.
func decodeTraceabilityArtifacts(mapping map[string]any) ([]traceabilityArtifact, error) {
	raw, present := mapping["artifacts"]
	if !present || raw == nil {
		return nil, nil
	}
	items, ok := raw.([]any)
	if !ok {
		return nil, errTraceabilityArtifactsNamesNoArtifacts
	}
	artifacts := make([]traceabilityArtifact, 0, len(items))
	for _, item := range items {
		entry, ok := item.(map[string]any)
		if !ok {
			artifacts = append(artifacts, traceabilityArtifact{})
			continue
		}
		if unknown, stray := unknownKey(entry, "id", keyPath); stray {
			return nil, fmt.Errorf("%w `%s`", errTraceabilityArtifactsNameUnknownKey, unknown)
		}
		id := valueAs[string](entry["id"])
		path := valueAs[string](entry[keyPath])
		artifacts = append(artifacts, traceabilityArtifact{id: id, path: path})
	}
	return artifacts, nil
}

// decodeTraceabilityRelationships projects the declared relationships. A
// relationship naming nothing declared reads as empty and fails the declared
// check below, the same way an unshaped artifact does.
func decodeTraceabilityRelationships(mapping map[string]any) ([]traceabilityRelationship, error) {
	raw, present := mapping["relationships"]
	if !present || raw == nil {
		return nil, nil
	}
	items, ok := raw.([]any)
	if !ok {
		return nil, errTraceabilityRelationshipsNamesNoRelationships
	}
	relationships := make([]traceabilityRelationship, 0, len(items))
	for _, item := range items {
		entry, ok := item.(map[string]any)
		if !ok {
			relationships = append(relationships, traceabilityRelationship{})
			continue
		}
		if unknown, stray := unknownKey(entry, "from", "to"); stray {
			return nil, fmt.Errorf("%w `%s`", errTraceabilityRelationshipsNameUnknownKey, unknown)
		}
		from := valueAs[string](entry["from"])
		to := valueAs[string](entry["to"])
		relationships = append(relationships, traceabilityRelationship{from: from, to: to})
	}
	return relationships, nil
}

// traceabilityRefused is a traceability run that did not happen.
func traceabilityRefused(code repository.ErrorCode, reason string) *Report {
	report := NewReport(validatorTraceability, "artifact")
	report.Refusal = &reason
	report.RefusalCode = code
	return report
}
