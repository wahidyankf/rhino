package config

import (
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strings"
)

var (
	portableNameRe = regexp.MustCompile(`^[a-z][a-z0-9]*(-[a-z0-9]+)*$`)
	environmentRe  = regexp.MustCompile(`^[A-Z][A-Z0-9_]*$`)
)

// gateInputKinds, gateInputSources, and gateExpansions are the closed
// vocabularies the oracle deserializes into enums. A value outside them is an
// unknown variant, reported before any binding rule is applied.
func gateInputKinds() []string {
	return []string{InputFiles, InputRegularFiles, InputCommitMessage, InputCommitRange, InputRepositoryState}
}

func gateInputSources() []string {
	return []string{SourceGitIndex, SourceHookMessageFile, SourcePushUpdates, SourceExplicitRange, SourceCheckout}
}

func gateExpansions() []string {
	return []string{"single", "repeat"}
}

// sourceAccepts is the oracle's source_accepts table: which generic source
// may supply which input kind.
func sourceAccepts(kind, source string) bool {
	accepted := map[string][]string{
		InputFiles:           {SourceGitIndex, SourceExplicitRange, SourceCheckout},
		InputRegularFiles:    {SourceGitIndex, SourceExplicitRange},
		InputCommitMessage:   {SourceHookMessageFile, SourceExplicitRange},
		InputCommitRange:     {SourcePushUpdates, SourceExplicitRange},
		InputRepositoryState: {SourceCheckout},
	}
	return slices.Contains(accepted[kind], source)
}

// inputHasField is the oracle's input_has_field: the projected fields each
// kind offers to argv and environment.
func inputHasField(kind, field string) bool {
	switch kind {
	case InputFiles, InputRegularFiles:
		return field == "paths"
	case InputCommitMessage:
		return field == "text"
	case InputCommitRange:
		return field == "base" || field == "head"
	case InputRepositoryState:
		return field == "root"
	}
	return false
}

// validateGateInputs applies the oracle's static typed-input rules to one gate,
// in the oracle's order, so a declaration is refused before any child is
// named. It runs after the gate's membership, inputs, and command are decoded.
func validateGateInputs(gate Gate) error {
	inputNames := sortedKeys(gate.Inputs)
	for _, name := range inputNames {
		if !portableNameRe.MatchString(name) {
			return gateFail(name, "is not a portable input name; expected lowercase kebab-case")
		}
		if kind := gate.Inputs[name].Kind; !containsString(gateInputKinds(), kind) {
			return fmt.Errorf("%s: line 1: %s: %w `%s`, expected one of %s", Path, name, errUnknownVariant, kind, quoteList(gateInputKinds()))
		}
	}
	for _, surface := range sortedSurfaces(gate.RunOn) {
		if err := checkSurfaceBindings(gate, surface, inputNames); err != nil {
			return err
		}
	}
	return validateGateCommand(gate)
}

// gateFail refuses a gate declaration, naming its subject.
func gateFail(subject, reason string) error {
	return fmt.Errorf("%s: %w: %s: %s", Path, errLine1, subject, reason)
}

// checkSurfaceBindings checks that one surface binds every declared input,
// and only declared inputs, each from a known and compatible source.
func checkSurfaceBindings(gate Gate, surface string, inputNames []string) error {
	membership := gate.RunOn[surface]
	for _, name := range sortedKeys(membership.Bind) {
		if _, declared := gate.Inputs[name]; !declared {
			return gateFail(name, fmt.Sprintf("binds an input not declared by `%s` at %s", gate.ID, surface))
		}
		if source := membership.Bind[name].Source; !containsString(gateInputSources(), source) {
			return fmt.Errorf("%s: line 1: %s: %w `%s`, expected one of %s", Path, name, errUnknownVariant, source, quoteList(gateInputSources()))
		}
	}
	for _, name := range inputNames {
		binding, bound := membership.Bind[name]
		if !bound {
			return gateFail(name, fmt.Sprintf("has no binding for `%s` at %s", gate.ID, surface))
		}
		if err := checkBinding(name, gate.Inputs[name].Kind, binding); err != nil {
			return err
		}
	}
	return nil
}

// checkBinding checks that one binding's source suits its input kind, and
// that range and fallback appear only with the sources that use them.
func checkBinding(name, kind string, binding GateBinding) error {
	if !sourceAccepts(kind, binding.Source) {
		return gateFail(name, fmt.Sprintf("declares `%s` but %s is not a compatible source", kind, binding.Source))
	}
	if binding.Range != "" && binding.Source != SourceExplicitRange {
		return gateFail(name, "uses `range` with a source other than `explicit-range`")
	}
	if binding.Source == SourceExplicitRange && binding.Range != "explicit" {
		return gateFail(name, "uses `explicit-range` without `range: explicit`")
	}
	if binding.Fallback != nil && binding.Source != SourcePushUpdates {
		return gateFail(name, "uses `fallback` with a source other than `push-updates`")
	}
	if binding.Source != SourcePushUpdates {
		return nil
	}
	return checkPushFallback(name, binding.Fallback)
}

// checkPushFallback refuses a push-updates binding without a usable fallback
// ref.
func checkPushFallback(name string, fallback *string) error {
	if fallback == nil {
		return gateFail(name, "uses `push-updates` without a declared fallback ref")
	}
	ref := strings.TrimSpace(*fallback)
	if ref == "" || strings.HasPrefix(ref, "-") || containsWhitespace(ref) {
		return gateFail(name, "declares an invalid push-update fallback ref")
	}
	return nil
}

// validateGateCommand checks the typed argv and environment projections: every
// reference names a declared input and one of its fields, and every declared
// input is projected somewhere.
func validateGateCommand(gate Gate) error {
	if gate.Executable == "" {
		if len(gate.Inputs) > 0 {
			return gateFail(gate.ID, "declares typed inputs but no typed executable and argv command")
		}
		return nil
	}
	if strings.TrimSpace(gate.Executable) == "" || strings.ContainsAny(gate.Executable, "\n\r") {
		return gateFail(gate.ID, "has an empty or line-breaking executable")
	}
	projected, err := projectedInputs(gate)
	if err != nil {
		return err
	}
	for _, name := range sortedKeys(gate.Inputs) {
		if !projected[name] {
			return gateFail(name, "is declared but never projected through typed argv or environment")
		}
	}
	return nil
}

// projectedInputs checks the argv items and environment projections, and
// returns the inputs they project.
func projectedInputs(gate Gate) (map[string]bool, error) {
	projected := map[string]bool{}
	for _, arg := range gate.Args {
		name, err := checkGateArg(gate, arg)
		if err != nil {
			return nil, err
		}
		if name != "" {
			projected[name] = true
		}
	}
	for _, name := range sortedKeys(gate.Environment) {
		if !environmentRe.MatchString(name) {
			return nil, gateFail(name, "is not an uppercase environment projection name")
		}
		input, _, _, err := resolveGateReference(gate, gate.Environment[name].Input)
		if err != nil {
			return nil, err
		}
		projected[input] = true
	}
	return projected, nil
}

// checkGateArg checks one argv item and returns the input it projects, if any.
func checkGateArg(gate Gate, arg GateArg) (string, error) {
	if arg.HasLiteral == arg.HasInput {
		return "", gateFail("args", "must hold exactly one literal or typed input argv item")
	}
	if arg.HasLiteral {
		if arg.Expand != "" {
			return "", gateFail("args", "adds `expand` to a literal argv item")
		}
		return "", nil
	}
	if arg.Expand == "" {
		return "", gateFail("args", "omits the closed expansion mode from an input argv item")
	}
	if !containsString(gateExpansions(), arg.Expand) {
		return "", fmt.Errorf("%s: line 1: %s: %w `%s`, expected one of %s", Path, gate.ID, errUnknownVariant, arg.Expand, quoteList(gateExpansions()))
	}
	name, kind, field, err := resolveGateReference(gate, arg.Input)
	if err != nil {
		return "", err
	}
	if arg.Expand == "repeat" && !isFilePaths(kind, field) {
		return "", gateFail(arg.Input, "uses `expand: repeat` for a field that is not a file-path sequence")
	}
	return name, nil
}

// isFilePaths reports whether an input field is a file-path sequence.
func isFilePaths(kind, field string) bool {
	return (kind == InputFiles || kind == InputRegularFiles) && field == "paths"
}

// resolveGateReference splits an `input.field` reference and checks both
// halves against the gate's declared inputs.
func resolveGateReference(gate Gate, reference string) (string, string, string, error) {
	name, field, found := strings.Cut(reference, ".")
	if !found || name == "" || field == "" || strings.Contains(field, ".") {
		return "", "", "", fmt.Errorf("%s: line 1: %s: %w", Path, reference, errIsNotAnInputField)
	}
	input, declared := gate.Inputs[name]
	if !declared {
		return "", "", "", fmt.Errorf("%s: line 1: %s: %w", Path, reference, errNamesAnInputThisGate)
	}
	if !inputHasField(input.Kind, field) {
		return "", "", "", fmt.Errorf("%s: line 1: %s: %w %s input", Path, reference, errDoesNotNameAField, input.Kind)
	}
	return name, input.Kind, field, nil
}

// sortedSurfaces lists a gate's surfaces in lifecycle order, so composition and
// validation visit them the same way.
func sortedSurfaces(runOn map[string]GateRunOn) []string {
	surfaces := make([]string, 0, len(runOn))
	for surface := range runOn {
		surfaces = append(surfaces, surface)
	}
	sort.Slice(surfaces, func(left, right int) bool {
		return surfaceOrder(surfaces[left]) < surfaceOrder(surfaces[right])
	})
	return surfaces
}

// sortedKeys returns a map's keys in lexical order, so validation is
// deterministic. It serves the input, bind, and environment maps alike.
func sortedKeys[V any](items map[string]V) []string {
	keys := make([]string, 0, len(items))
	for key := range items {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

func containsString(list []string, value string) bool {
	return slices.Contains(list, value)
}

// quoteList renders a closed vocabulary the way serde lists expected variants.
func quoteList(values []string) string {
	quoted := make([]string, len(values))
	for i, value := range values {
		quoted[i] = "`" + value + "`"
	}
	return strings.Join(quoted, ", ")
}
