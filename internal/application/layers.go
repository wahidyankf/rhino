// Layers validation: the declared governance layer and category structure.
//
// The root's direct children are the layers: every ordered layer must exist,
// and nothing else may sit beside them. Inside a layer, only directories
// count as categories, so a file at the layer's top level stays silent while
// an undeclared directory is accused. A root behind a link is never read,
// and a malformed declaration fails the run closed.

package application

import (
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/wahidyankf/rhino/internal/application/config"
	"github.com/wahidyankf/rhino/internal/domain"
)

// layerPolicy is the declared directory vocabulary and its required order.
type layerPolicy struct {
	root       string
	order      []string
	categories map[string][]string
}

func layersValidate(document *config.Document, tree Tree, format Format) Outcome {
	mapping, ok := document.PolicyGroup(groupGovernance, validatorLayers)
	if !ok {
		return undeclaredPolicy(validatorLayers, "governance directory", "policies.governance.layers", format)
	}
	policy, refusal := decodeLayers(mapping)
	if refusal != nil {
		return layersRefused(format, domain.ConfigUnusable, refusal.Error())
	}
	if reason := policy.namesReason(); reason != "" {
		return layersRefused(format, domain.ConfigUnusable, reason)
	}
	if tree.PassesThroughLink(policy.root) {
		return layersRefused(format, domain.FileUnreadable,
			policy.root+": passes through a symbolic link, which RHINO never follows")
	}
	report := NewReport(validatorLayers, "governance directory")
	actual := layerChildren(tree, policy.root, false)
	report.Inspected = len(actual)
	declared := map[string]bool{}
	for _, layer := range policy.order {
		declared[layer] = true
		path := policy.root + "/" + layer
		if !actual[layer] {
			report.Findings = append(report.Findings, NewFinding("missing-governance-layer", path,
				"a declared governance layer is absent"))
			continue
		}
		report.Findings = append(report.Findings, layerCategoryFindings(tree, path, policy.categories[layer])...)
	}
	for _, layer := range sortedUnlisted(actual, declared) {
		report.Findings = append(report.Findings, NewFinding("unexpected-governance-layer",
			policy.root+"/"+layer, "the governance layer is not declared"))
	}
	return report.Render(format)
}

// namesReason refuses a root or layer name that is not an exact name, and a
// layer or category declared twice or for no layer.
func (policy *layerPolicy) namesReason() string {
	if !isExactPath(policy.root) || !all(policy.order, isLayerSimpleName) {
		return "a layer root and every layer name must be exact repository-relative names"
	}
	const unique = "layer order and categories must use unique exact simple names"
	seen := map[string]bool{}
	for _, layer := range policy.order {
		if seen[layer] {
			return unique
		}
		seen[layer] = true
	}
	for layer, categories := range policy.categories {
		if !seen[layer] || !all(categories, isLayerSimpleName) {
			return unique
		}
	}
	return ""
}

// all reports whether every item satisfies the predicate.
func all(items []string, predicate func(string) bool) bool {
	return !slices.ContainsFunc(items, func(item string) bool { return !predicate(item) })
}

// layerChildren names the direct children of a path, only directories when
// asked.
func layerChildren(tree Tree, path string, directoriesOnly bool) map[string]bool {
	present := map[string]bool{}
	for _, child := range tree.Children(path) {
		if directoriesOnly && !tree.IsDirectory(child) {
			continue
		}
		if name, ok := strings.CutPrefix(child, path+"/"); ok {
			present[name] = true
		}
	}
	return present
}

// layerCategoryFindings reports each declared category a layer lacks, then
// each category it holds that is not declared.
func layerCategoryFindings(tree Tree, path string, categories []string) []Finding {
	var findings []Finding
	present := layerChildren(tree, path, true)
	for _, category := range categories {
		if !present[category] {
			findings = append(findings, NewFinding("missing-governance-category",
				path+"/"+category, "a declared governance category is absent"))
		}
	}
	declared := map[string]bool{}
	for _, category := range categories {
		declared[category] = true
	}
	for _, category := range sortedUnlisted(present, declared) {
		findings = append(findings, NewFinding("unexpected-governance-category",
			path+"/"+category, "the governance category is not declared for its layer"))
	}
	return findings
}

// sortedUnlisted names, in order, the present names not declared.
func sortedUnlisted(present, declared map[string]bool) []string {
	var unlisted []string
	for name := range present {
		if !declared[name] {
			unlisted = append(unlisted, name)
		}
	}
	sort.Strings(unlisted)
	return unlisted
}

// decodeLayers projects the declared layer vocabulary. Unknown keys refuse:
// a policy the tool silently ignored would be a check that never ran. An
// absent order or category map holds nothing; a present one must hold names.
func decodeLayers(mapping map[string]any) (layerPolicy, error) {
	var policy layerPolicy
	if unknown, stray := unknownKey(mapping, keyRoot, "order", "categories"); stray {
		return layerPolicy{}, fmt.Errorf("%w `%s`", errPoliciesGovernanceLayersNamesUnknown, unknown)
	}
	if mapping[keyRoot] != nil {
		root, ok := mapping[keyRoot].(string)
		if !ok {
			return layerPolicy{}, errLayersRootNamesNoLayer
		}
		policy.root = root
	}
	if mapping["order"] != nil {
		raw, ok := mapping["order"].([]any)
		if !ok {
			return layerPolicy{}, errLayersOrderMissing
		}
		order, ok := textItems(raw, nil)
		if !ok {
			return layerPolicy{}, errLayersOrderNoLayer
		}
		policy.order = order
	}
	categories, err := decodeLayerCategories(mapping["categories"])
	if err != nil {
		return layerPolicy{}, err
	}
	policy.categories = categories
	return policy, nil
}

// decodeLayerCategories decodes each layer's declared categories.
func decodeLayerCategories(value any) (map[string][]string, error) {
	categories := map[string][]string{}
	if value == nil {
		return categories, nil
	}
	raw, ok := value.(map[string]any)
	if !ok {
		return nil, errLayersCategoriesNamesNoCategories
	}
	for layer, listed := range raw {
		items, ok := listed.([]any)
		if listed != nil && !ok {
			return nil, errLayersCategoriesNamesNoCategories
		}
		names, ok := textItems(items, nil)
		if !ok {
			return nil, errLayersCategoriesNamesNoCategory
		}
		categories[layer] = names
	}
	return categories, nil
}

// isLayerSimpleName answers whether a value is a simple name: lowercase
// ASCII letters, digits, and hyphens, nothing else and never empty.
func isLayerSimpleName(value string) bool {
	if value == "" {
		return false
	}
	for _, character := range value {
		lower := character >= 'a' && character <= 'z'
		digit := character >= '0' && character <= '9'
		if !lower && !digit && character != '-' {
			return false
		}
	}
	return true
}

func layersRefused(format Format, code domain.ErrorCode, reason string) Outcome {
	report := NewReport(validatorLayers, "governance directory")
	report.Refusal = &reason
	report.RefusalCode = code
	return report.Render(format)
}
