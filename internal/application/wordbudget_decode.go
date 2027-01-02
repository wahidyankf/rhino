// Decoding of the word-budget declaration.

package application

import (
	"fmt"
)

// decodeWordBudget projects the declared word budget the split-workflow
// check measures against. Unknown keys refuse, as they do everywhere else.
func decodeWordBudget(mapping map[string]any) (*wordBudget, error) {
	if unknown, stray := unknownKey(mapping, "count", keySurfaces); stray {
		return nil, fmt.Errorf("%w `%s`", errPoliciesGovernanceWordBudgetNames, unknown)
	}
	budget := &wordBudget{}
	switch rule := valueAs[string](mapping["count"]); rule {
	case "letters-and-digits":
		budget.rule = wordsLettersDigits
	case "whitespace-separated":
		budget.rule = wordsWhitespace
	default:
		return nil, errWordBudgetCountNamesNo
	}
	if err := budget.decodeSurfaces(mapping[keySurfaces]); err != nil {
		return nil, err
	}
	return budget, nil
}

// decodeSurfaces decodes the optional surfaces, each validated against a
// probe path: a pattern this check cannot compile would otherwise quietly
// govern nothing.
func (b *wordBudget) decodeSurfaces(raw any) error {
	if raw == nil {
		return nil
	}
	items, ok := raw.([]any)
	if !ok {
		return errWordBudgetSurfacesNamesNo
	}
	for _, item := range items {
		surface, err := decodeWordBudgetSurface(item)
		if err != nil {
			return err
		}
		b.surfaces = append(b.surfaces, surface)
	}
	for _, surface := range b.surfaces {
		if _, err := Match(surface.glob, "probe"); err != nil {
			return fmt.Errorf("%w: %s", errGovernanceWordBudgetSurfaces, err.Error())
		}
	}
	return nil
}

// decodeWordBudgetSurface decodes one budget surface: its glob and its fail
// limit.
func decodeWordBudgetSurface(item any) (wordBudgetSurface, error) {
	var none wordBudgetSurface
	entry, found := item.(map[string]any)
	if !found {
		return none, errWordBudgetSurfacesNamesNo
	}
	if unknown, stray := unknownKey(entry, keyGlob, "fail", "warn", "target"); stray {
		return none, fmt.Errorf("%w `%s`", errWordBudgetSurfacesNameUnknown, unknown)
	}
	glob, found := entry[keyGlob].(string)
	if !found {
		return none, errWordBudgetSurfacesNamesNo
	}
	fail, found := entry["fail"].(int)
	if !found {
		return none, errWordBudgetSurfacesNamesNo
	}
	return wordBudgetSurface{glob: glob, fail: fail}, nil
}
