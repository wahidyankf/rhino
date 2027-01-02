// Decoding of the mermaid declaration.

package application

import (
	"fmt"
)

// decodeMermaid projects the declared mermaid policy. The required lists
// stay required: a surface that requires nothing and one whose requirements
// were forgotten have to look different in the file.
func decodeMermaid(mapping map[string]any) (mermaidRules, error) {
	var rules mermaidRules
	for key := range mapping {
		switch key {
		case "authoring-rule", "node-label-graphemes", "edge-label-graphemes",
			"fill-colors", "edge-colors", "text-colors", "exclude",
			"require-default-class", "allowed-types", "forbid-theme-overrides",
			"canvas-colors":
		default:
			return rules, fmt.Errorf("%w `%s`", errPoliciesMarkdownMermaidNamesUnknown, key)
		}
	}
	var err error
	if rules.authoring, err = decodeMermaidAuthoring(mapping); err != nil {
		return rules, err
	}
	if err = rules.decodeLimits(mapping); err != nil {
		return rules, err
	}
	if err = rules.decodeSelection(mapping); err != nil {
		return rules, err
	}
	return rules, nil
}

// decodeMermaidAuthoring decodes the optional authoring rule: rendered or
// plain-text.
func decodeMermaidAuthoring(mapping map[string]any) (string, error) {
	raw, present := mapping["authoring-rule"]
	if !present {
		return "", nil
	}
	rule, ok := raw.(string)
	if !ok {
		return "", errMermaidNoAuthoringRule
	}
	if rule != "rendered" && rule != "plain-text" {
		return "", fmt.Errorf("%w `%s`: expected `rendered` or `plain-text`", errMdMermaidAuthoringRuleUnrecognized, rule)
	}
	return rule, nil
}

// decodeLimits decodes the label limits and the colour palettes.
func (rules *mermaidRules) decodeLimits(mapping map[string]any) error {
	var err error
	if rules.nodeLimit, err = mermaidCount(mapping, "node-label-graphemes"); err != nil {
		return err
	}
	if rules.edgeLimit, err = mermaidCount(mapping, "edge-label-graphemes"); err != nil {
		return err
	}
	if rules.fillColors, err = mermaidColors(mapping, "fill-colors"); err != nil {
		return err
	}
	if rules.edgeColors, err = mermaidColors(mapping, "edge-colors"); err != nil {
		return err
	}
	rules.textColors, err = mermaidColors(mapping, "text-colors")
	return err
}

// decodeSelection decodes the exclusions, the default-class and theme
// switches, the allowed types and the canvas colours.
func (rules *mermaidRules) decodeSelection(mapping map[string]any) error {
	var err error
	if raw, present := mapping["exclude"]; present {
		rules.hasExclude = true
		if rules.exclude, err = mermaidTexts(raw, errMdMermaidExcludeNamesNo); err != nil {
			return err
		}
	}
	if rules.requireDefaultClass, err = mermaidFlag(mapping, "require-default-class", errMermaidNoRequireDefaultClass); err != nil {
		return err
	}
	if raw, present := mapping["allowed-types"]; present {
		var declared []string
		if declared, err = mermaidTexts(raw, errMdMermaidAllowedTypesNames); err != nil {
			return err
		}
		declared = append([]string{}, declared...)
		rules.allowedTypes = &declared
	}
	if rules.forbidThemeOverrides, err = mermaidFlag(mapping, "forbid-theme-overrides", errMermaidNoForbidThemeOverrides); err != nil {
		return err
	}
	if raw, present := mapping["canvas-colors"]; present {
		rules.canvasColors, err = mermaidTexts(raw, errMdMermaidCanvasColorsNames)
	}
	return err
}

// mermaidTexts decodes a list whose every item is text; anything else is
// the invalid error.
func mermaidTexts(raw any, invalid error) ([]string, error) {
	items, ok := raw.([]any)
	if !ok {
		return nil, invalid
	}
	var texts []string
	for _, item := range items {
		text, ok := item.(string)
		if !ok {
			return nil, invalid
		}
		texts = append(texts, text)
	}
	return texts, nil
}

// mermaidFlag decodes an optional switch; a value that is not a boolean is
// the invalid error.
func mermaidFlag(mapping map[string]any, key string, invalid error) (bool, error) {
	raw, present := mapping[key]
	if !present {
		return false, nil
	}
	flag, ok := raw.(bool)
	if !ok {
		return false, invalid
	}
	return flag, nil
}

func mermaidCount(mapping map[string]any, key string) (int, error) {
	raw, ok := mapping[key].(int)
	if !ok || raw < 0 {
		return 0, fmt.Errorf("%w %s", errMermaidNamesNo, key)
	}
	return raw, nil
}

func mermaidColors(mapping map[string]any, key string) ([]string, error) {
	raw, ok := mapping[key].([]any)
	if !ok {
		return nil, fmt.Errorf("md-mermaid.%s %w", key, errNamesNoColor)
	}
	colors := make([]string, 0, len(raw))
	for _, item := range raw {
		color, ok := item.(string)
		if !ok {
			return nil, fmt.Errorf("md-mermaid.%s %w", key, errNamesNoColor)
		}
		colors = append(colors, color)
	}
	return colors, nil
}
