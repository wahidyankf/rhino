// Package config reads repo-config.yml without defaults.
package config

import (
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strings"

	"go.yaml.in/yaml/v3"
)

// Path is the single configuration file this tool reads.
const Path = "repo-config.yml"

// GateInput is one declared typed input with its portable kind: files,
// regular-files, commit-message, commit-range, or repository-state.
type GateInput struct {
	Kind string
}

// GateArg is one argv item: either a literal or a resolved input field with
// its closed expansion mode, single or repeat. A malformed item is kept as
// decoded so dispatch refuses it with the argv shape message.
type GateArg struct {
	Literal    string
	HasLiteral bool
	Input      string
	HasInput   bool
	Expand     string
}

// GateEnv is one environment variable, mapped to one declared input
// field. Values never come from inherited process environment or a shell
// template.
type GateEnv struct {
	Input string
}

// GateBinding is how one surface supplies one declared input: the generic
// source, the explicit range selector where the source needs one, and the
// fallback ref a push-update range resolves for a new ref.
type GateBinding struct {
	Source   string
	Range    string
	Fallback *string
}

// GateRunOn is one surface membership: the at-least reason and the input
// binds the surface supplies.
type GateRunOn struct {
	Reason *string
	Bind   map[string]GateBinding
}

// Gate is one declared lifecycle gate with its typed inputs, launchable
// command, and per-surface binds. The gate run resolves every input at
// dispatch and projects the command from the resolved values.
type Gate struct {
	ID          string
	Kind        string
	Inputs      map[string]GateInput
	RunOn       map[string]GateRunOn
	Executable  string
	Args        []GateArg
	Environment map[string]GateEnv
	Mutation    *MutationContract
}

// MutationContract is the paired behaviour a `type: mutation` gate declares:
// one local index operation and one disposable pull-request replay.
type MutationContract struct {
	Local string
	CI    string
}

// Document is the parsed grouped v0.4 configuration.
type Document struct {
	raw      map[string]any
	policies map[string]any
	gates    []Gate
	hasGates bool
	relation map[string]string
	root     *yaml.Node
}

var ownerPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]*$`)

// Parse validates the configuration text.
func Parse(text string) (*Document, error) {
	var raw map[string]any
	if err := yaml.Unmarshal([]byte(text), &raw); err != nil {
		return nil, reasonError(Path + ": " + strings.TrimSpace(err.Error()))
	}
	if raw == nil {
		raw = map[string]any{}
	}
	if err := checkSchema(text, valueAs[string](raw["schema"])); err != nil {
		return nil, err
	}
	if err := checkCoreKeys(raw); err != nil {
		return nil, err
	}
	restoreDigestText(text, raw)
	document := &Document{raw: raw}
	var root yaml.Node
	if err := yaml.Unmarshal([]byte(text), &root); err == nil {
		document.root = &root
	}
	if policies, ok := raw["policies"].(map[string]any); ok {
		document.policies = policies
	}
	if err := document.checkGates(text); err != nil {
		return nil, err
	}
	return document, nil
}

// checkGates checks the quality-cycle ceiling and the gate shapes, then
// decodes the gates.
func (d *Document) checkGates(text string) error {
	if err := checkQualityCycleCeiling(d.raw); err != nil {
		return err
	}
	if err := strictGateShapes(text); err != nil {
		return err
	}
	gatesRaw, ok := d.raw["gates"].(map[string]any)
	if !ok {
		return nil
	}
	d.hasGates = true
	return d.decodeGates(gatesRaw)
}

// checkSchema accepts only the v2 schema, and names a retired one apart.
func checkSchema(text, schema string) error {
	if strings.TrimSpace(schema) == "" {
		lowered := strings.ToLower(text)
		if strings.Contains(lowered, "rhino/repo-config/v1") || strings.Contains(lowered, "ose/repo-config") {
			return fmt.Errorf("%s: %w", Path, errThisStableBuildNoLonger)
		}
		return fmt.Errorf("%s: %w`", Path, errLine1DeclaresNoSchema)
	}
	if schema != "rhino/repo-config/v2" {
		return fmt.Errorf("%s: unrecognized schema `%s`: %w", Path, schema, errThisStableBuildAcceptsOnly)
	}
	return nil
}

// checkCoreKeys refuses an unknown top-level key and an extension owner
// outside the portable namespace, naming the first of each in sorted order.
func checkCoreKeys(raw map[string]any) error {
	known := map[string]bool{
		"schema": true, "repository": true, "scan": true, "harness": true,
		"policies": true, "environment": true, "toolchains": true, "gates": true, "extensions": true,
		"context": true,
	}
	if unknown := keysWhere(raw, func(key string) bool { return !known[key] }); len(unknown) > 0 {
		return fmt.Errorf("%s: %w `%s`", Path, errUnknownCoreKey, unknown[0])
	}
	extensions := valueAs[map[string]any](raw["extensions"])
	if bad := keysWhere(extensions, func(owner string) bool { return !ownerPattern.MatchString(owner) }); len(bad) > 0 {
		return fmt.Errorf("%s: extension owner `%s` %w", Path, bad[0], errIsOutsideThePortableNamespace)
	}
	return nil
}

// keysWhere lists, sorted, the keys of mapping that match.
func keysWhere(mapping map[string]any, match func(string) bool) []string {
	var keys []string
	for key := range mapping {
		if match(key) {
			keys = append(keys, key)
		}
	}
	sort.Strings(keys)
	return keys
}

func (d *Document) decodeGates(gatesRaw map[string]any) error {
	seen := map[string]bool{}
	for index, item := range valueAs[[]any](gatesRaw["entries"]) {
		gate, err := decodeGate(index, item, seen)
		if err != nil {
			return err
		}
		d.gates = append(d.gates, gate)
	}
	d.relation = map[string]string{}
	if composition, ok := gatesRaw["composition"].(map[string]any); ok {
		for surface, item := range composition {
			if relation, ok := valueAs[map[string]any](item)["relation"].(string); ok {
				d.relation[surface] = relation
			}
		}
	}
	return d.checkComposition()
}

// decodeGate decodes and validates one gate entry; an id already seen is a
// duplicate.
func decodeGate(index int, item any, seen map[string]bool) (Gate, error) {
	mapping, ident, err := gateIdentity(item, seen)
	if err != nil {
		return Gate{}, err
	}
	gate := Gate{ID: ident, Kind: valueAs[string](mapping["type"])}
	if err := checkGateKind(gate.Kind); err != nil {
		return Gate{}, err
	}
	if raw, present := mapping[GateKindMutation]; present && raw != nil {
		contract, err := decodeMutationContract(index, raw)
		if err != nil {
			return Gate{}, err
		}
		gate.Mutation = contract
	}
	if inputs, ok := mapping["inputs"].(map[string]any); ok {
		gate.Inputs = decodeGateInputs(inputs)
	}
	if err := decodeRunOnField(&gate, mapping); err != nil {
		return Gate{}, err
	}
	if command, ok := mapping["command"].(map[string]any); ok {
		decodeGateCommand(&gate, command)
	}
	if err := validateMutationContract(gate); err != nil {
		return Gate{}, err
	}
	return gate, validateGateInputs(gate)
}

// decodeRunOnField decodes the surfaces a gate runs on; `ci` is not one.
func decodeRunOnField(gate *Gate, mapping map[string]any) error {
	runOn, ok := mapping["run-on"].(map[string]any)
	if !ok {
		return nil
	}
	if _, ci := runOn["ci"]; ci {
		return fmt.Errorf("%s: %w", Path, errRunOnSurfaceCiIs)
	}
	gate.RunOn = decodeGateRunOn(runOn)
	return nil
}

// gateIdentity reads a gate entry's mapping and id; an id already seen is a
// duplicate.
func gateIdentity(item any, seen map[string]bool) (map[string]any, string, error) {
	mapping, ok := item.(map[string]any)
	if !ok {
		return nil, "", fmt.Errorf("%s: %w", Path, errGateEntryNamesNoID)
	}
	ident := valueAs[string](mapping["id"])
	if strings.TrimSpace(ident) == "" {
		return nil, "", fmt.Errorf("%s: %w", Path, errGateEntryNamesNoID)
	}
	if seen[ident] {
		return nil, "", fmt.Errorf("%s: gate id `%s` %w", Path, ident, errIsDuplicated)
	}
	seen[ident] = true
	return mapping, ident, nil
}

// decodeGateCommand reads the typed executable, argv and environment.
func decodeGateCommand(gate *Gate, command map[string]any) {
	gate.Executable = valueAs[string](command["executable"])
	if args, ok := command["args"].([]any); ok {
		gate.Args = decodeGateArgs(args)
	}
	if environment, ok := command["environment"].(map[string]any); ok {
		gate.Environment = decodeGateEnv(environment)
	}
}

// checkComposition checks the pull-request composition. Every local gate must
// compose into the pull-request replay. A pull-request gate that is not local
// is an extra: exact refuses it, and at-least accepts it only with its own
// reason.
func (d *Document) checkComposition() error {
	local, onPR, reasoned := gateSurfaces(d.gates)
	relation, declared := d.relation[SurfacePullRequest]
	if (len(local) > 0 || len(onPR) > 0) && !declared {
		return fmt.Errorf("%s: %w", Path, errMustDeclareThePullRequest)
	}
	switch relation {
	case "", "exact", "at-least":
	default:
		return fmt.Errorf("%s: pull-request relation `%s` %w", Path, relation, errIsNotExactOrAt)
	}
	if missing := absentFrom(local, onPR); len(missing) > 0 {
		return fmt.Errorf("%s: gate `%s` %w", Path, missing[0], errIsMissingFromPullRequest)
	}
	for _, id := range absentFrom(onPR, local) {
		if relation == "exact" {
			return fmt.Errorf("%s: gate `%s` %w", Path, id, errExtraUnderExactComposition)
		}
		if !reasoned[id] {
			return fmt.Errorf("%s: gate `%s` %w", Path, id, errExtraNeedsReason)
		}
	}
	return nil
}

// gateSurfaces sorts the gates by surface: those that run locally, those that
// run on the pull request, and those whose pull-request membership gives a
// reason.
func gateSurfaces(gates []Gate) (map[string]bool, map[string]bool, map[string]bool) {
	local, onPR, reasoned := map[string]bool{}, map[string]bool{}, map[string]bool{}
	for _, gate := range gates {
		for surface, membership := range gate.RunOn {
			if isLocalSurface(surface) {
				local[gate.ID] = true
			}
			if surface != SurfacePullRequest {
				continue
			}
			onPR[gate.ID] = true
			if membership.Reason != nil && strings.TrimSpace(*membership.Reason) != "" {
				reasoned[gate.ID] = true
			}
		}
	}
	return local, onPR, reasoned
}

// absentFrom lists, sorted, the members of set that other lacks.
func absentFrom(set, other map[string]bool) []string {
	var absent []string
	for id := range set {
		if !other[id] {
			absent = append(absent, id)
		}
	}
	sort.Strings(absent)
	return absent
}

// checkGateKind refuses a gate type outside the closed vocabulary. An omitted
// type reads as a check, which is how the port has always read it.
func checkGateKind(kind string) error {
	switch kind {
	case "", "check", GateKindMutation:
		return nil
	}
	return fmt.Errorf("%s: unknown variant `%s`, %w`", Path, kind, errExpectedOneOfCheckMutation)
}

// Mutation contract operations: the one local index operation and the one
// disposable pull-request replay a mutation pairs. Each is named exactly.
const (
	mutationLocalOperation = "apply-index"
	mutationCIOperation    = "verify-clean"
)

// decodeMutationContract reads the paired contract the way the oracle's serde
// model does: both halves are required, each names one operation, and any
// other key is an unknown field.
func decodeMutationContract(index int, raw any) (*MutationContract, error) {
	where := fmt.Sprintf("%s: gates.entries[%d].mutation", Path, index)
	mapping, ok := raw.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("%s: %w", where, errInvalidTypeExpectedStructMutationcontract)
	}
	var unknown []string
	for key := range mapping {
		if key != "local" && key != "ci" {
			unknown = append(unknown, key)
		}
	}
	sort.Strings(unknown)
	if len(unknown) > 0 {
		return nil, fmt.Errorf("%s: unknown field `%s`, %w`", where, unknown[0], errExpectedOneOfLocalCi)
	}
	local, err := mutationOperation(where, mapping, "local", mutationLocalOperation)
	if err != nil {
		return nil, err
	}
	replay, err := mutationOperation(where, mapping, "ci", mutationCIOperation)
	if err != nil {
		return nil, err
	}
	return &MutationContract{Local: local, CI: replay}, nil
}

func mutationOperation(where string, mapping map[string]any, key, expected string) (string, error) {
	raw, present := mapping[key]
	if !present {
		return "", fmt.Errorf("%s: %w `%s`", where, errMissingField, key)
	}
	value, ok := raw.(string)
	if !ok || value != expected {
		return "", fmt.Errorf("%s: %w `%v`, expected `%s`", where, errUnknownVariant, raw, expected)
	}
	return value, nil
}

// validateMutationContract applies the pairing rules the oracle applies to each
// gate: a mutation declares its contract and runs on exactly pre-commit and
// pull-request, and a check declares none.
func validateMutationContract(gate Gate) error {
	switch {
	case gate.Kind != GateKindMutation && gate.Mutation == nil:
		return nil
	case gate.Kind != GateKindMutation:
		return fmt.Errorf("%s: line 1: %s: %w`", Path, gate.ID, errIsACheckButDeclares)
	case gate.Mutation == nil:
		return fmt.Errorf("%s: line 1: %s: %w", Path, gate.ID, errIsAMutationButDoes)
	}
	_, hasPreCommit := gate.RunOn[SurfacePreCommit]
	_, hasPullRequest := gate.RunOn[SurfacePullRequest]
	if !hasPreCommit || !hasPullRequest {
		return fmt.Errorf("%s: line 1: %s: %w", Path, gate.ID, errIsAMutationAndMust)
	}
	for surface := range gate.RunOn {
		if surface != SurfacePreCommit && surface != SurfacePullRequest {
			return fmt.Errorf("%s: line 1: %s: %w", Path, gate.ID, errIsAMutationOutsideIts)
		}
	}
	return nil
}

// decodeGateInputs projects the declared typed inputs. The kinds stay raw:
// dispatch resolves only what the run-on binds supply.
func decodeGateInputs(raw map[string]any) map[string]GateInput {
	out := make(map[string]GateInput, len(raw))
	for name, item := range raw {
		mapping := valueAs[map[string]any](item)
		kind := valueAs[string](mapping["kind"])
		out[name] = GateInput{Kind: kind}
	}
	return out
}

// decodeGateArgs projects argv items: a `{literal: ...}` mapping is a
// literal, and an `{input, expand}` mapping is a typed projection.
// Anything else, including a plain string, is kept malformed so dispatch
// refuses it with the argv shape message: the oracle accepts only the
// mapping form.
func decodeGateArgs(raw []any) []GateArg {
	out := make([]GateArg, 0, len(raw))
	for _, item := range raw {
		if _, ok := item.(string); ok {
			out = append(out, GateArg{})
			continue
		}
		mapping, ok := item.(map[string]any)
		if !ok {
			out = append(out, GateArg{})
			continue
		}
		var arg GateArg
		if literal, ok := mapping["literal"].(string); ok {
			arg.Literal, arg.HasLiteral = literal, true
		} else if _, present := mapping["literal"]; present {
			arg.HasLiteral = true
		}
		if input, ok := mapping["input"].(string); ok {
			arg.Input, arg.HasInput = input, true
		} else if _, present := mapping["input"]; present {
			arg.HasInput = true
		}
		if expand, ok := mapping["expand"].(string); ok {
			arg.Expand = expand
		} else if _, present := mapping["expand"]; present {
			arg.Expand = "\x00invalid"
		}
		out = append(out, arg)
	}
	return out
}

// decodeGateEnv projects environment entries: an `{input: ...}` mapping
// is a projection. Anything else is kept with an empty reference so the
// strict shape check refuses it first; dispatch never sees a literal.
func decodeGateEnv(raw map[string]any) map[string]GateEnv {
	out := make(map[string]GateEnv, len(raw))
	for name, item := range raw {
		mapping := valueAs[map[string]any](item)
		input := valueAs[string](mapping["input"])
		out[name] = GateEnv{Input: input}
	}
	return out
}

// decodeGateRunOn projects the per-surface membership: the at-least reason
// and the input binds the surface supplies.
func decodeGateRunOn(raw map[string]any) map[string]GateRunOn {
	out := make(map[string]GateRunOn, len(raw))
	for surface, item := range raw {
		mapping := valueAs[map[string]any](item)
		entry := GateRunOn{}
		if reason, ok := mapping["reason"].(string); ok {
			entry.Reason = &reason
		}
		if binds, ok := mapping["bind"].(map[string]any); ok {
			entry.Bind = make(map[string]GateBinding, len(binds))
			for name, rawBind := range binds {
				bindMapping := valueAs[map[string]any](rawBind)
				bind := GateBinding{}
				bind.Source = valueAs[string](bindMapping["source"])
				bind.Range = valueAs[string](bindMapping["range"])
				if fallback, ok := bindMapping["fallback"].(string); ok {
					bind.Fallback = &fallback
				}
				entry.Bind[name] = bind
			}
		}
		out[surface] = entry
	}
	return out
}

// isLocalSurface reports whether a surface is one the pull-request replay must
// compose. The oracle's LOCAL set is exactly the three local hook surfaces;
// manual, main, and scheduled gates run outside the hook sequence.
func isLocalSurface(surface string) bool {
	switch surface {
	case SurfacePreCommit, SurfaceCommitMsg, SurfacePrePush:
		return true
	default:
		return false
	}
}

// surfaceOrder matches the oracle's Surface enum order for deterministic
// validation. An unknown surface sorts after every known one.
func surfaceOrder(surface string) int {
	order := []string{SurfacePreCommit, SurfaceCommitMsg, SurfacePrePush, SurfacePullRequest, SurfaceMain, SurfaceScheduled, SurfaceManual}
	if index := slices.Index(order, surface); index >= 0 {
		return index
	}
	return len(order)
}

// containsWhitespace reports whether the fallback holds any whitespace the
// oracle rejects, using Unicode space like Rust's `char::is_whitespace`.
func containsWhitespace(value string) bool {
	for _, character := range value {
		// Space, every C0 control (tab, line breaks, vertical tab and form
		// feed among them), DEL, NEL and the no-break space.
		if character == ' ' || character < 0x20 || character == 0x7f || character == 0x85 || character == 0xa0 {
			return true
		}
	}
	return false
}

// strictGateShapes refuses argv and environment shapes the oracle's serde
// model refuses before its semantic validation: a plain scalar or sequence
// where a struct belongs, an unknown field inside one, or an environment
// mapping missing its `input`. The wording and the line/column match the
// v0.15.0 malformed errors byte for byte.
func strictGateShapes(text string) error {
	var root yaml.Node
	if err := yaml.Unmarshal([]byte(text), &root); err != nil {
		return nil //nolint:nilerr // The caller parsed this text first and reports any parse error itself.
	}
	gates := gateEntriesNodes(&root)
	if err := checkRunOnMembership(gates); err != nil {
		return err
	}
	for index, entry := range gates {
		command := mappingValue(entry, "command")
		if command == nil || command.Kind != yaml.MappingNode {
			continue
		}
		if err := checkArgShapes(index, mappingValue(command, "args")); err != nil {
			return err
		}
		if err := checkEnvironmentShapes(index, mappingValue(command, "environment")); err != nil {
			return err
		}
	}
	return nil
}

// checkArgShapes refuses an argv item that is not a mapping of literal,
// input and expand fields.
func checkArgShapes(index int, args *yaml.Node) error {
	if args == nil || args.Kind != yaml.SequenceNode {
		return nil
	}
	for position, item := range args.Content {
		path := fmt.Sprintf("gates.entries[%d].command.args[%d]", index, position)
		if item.Kind != yaml.MappingNode {
			return fmt.Errorf("%s: %s: %s %w %d column %d", Path, path, serdeTypeName(item, "Argument"), errAtLine, item.Line, item.Column)
		}
		for field := 0; field < len(item.Content); field += 2 {
			key := item.Content[field]
			name := key.Value
			if name != "literal" && name != "input" && name != "expand" {
				return fmt.Errorf("%s: %s: unknown field `%s`, %w %d column %d", Path, path, name, errExpectedOneOfLiteralInput, key.Line, key.Column)
			}
		}
	}
	return nil
}

// checkEnvironmentShapes refuses an environment projection that is not a
// mapping holding exactly the input field.
func checkEnvironmentShapes(index int, environment *yaml.Node) error {
	if environment == nil || environment.Kind != yaml.MappingNode {
		return nil
	}
	for field := 0; field < len(environment.Content); field += 2 {
		name := environment.Content[field].Value
		path := fmt.Sprintf("gates.entries[%d].command.environment.%s", index, name)
		if err := checkProjectionShape(path, environment.Content[field+1]); err != nil {
			return err
		}
	}
	return nil
}

// checkProjectionShape refuses one projection whose shape is not {input}.
func checkProjectionShape(path string, valueNode *yaml.Node) error {
	if valueNode.Kind != yaml.MappingNode {
		return fmt.Errorf("%s: %s: %s %w %d column %d", Path, path, serdeTypeName(valueNode, "EnvironmentProjection"), errAtLine, valueNode.Line, valueNode.Column)
	}
	seenInput := false
	for inner := 0; inner < len(valueNode.Content); inner += 2 {
		key := valueNode.Content[inner]
		if key.Value != "input" {
			return fmt.Errorf("%s: %s: unknown field `%s`, %w %d column %d", Path, path, key.Value, errExpectedInputAtLine, key.Line, key.Column)
		}
		seenInput = true
	}
	if !seenInput {
		return fmt.Errorf("%s: %s: %w %d column %d", Path, path, errMissingFieldInputAtLine, valueNode.Line, valueNode.Column)
	}
	return nil
}

// restoreDigestText keeps each license digest as the text the file wrote. YAML
// reads an all-digit scalar as a number and loses its leading zeros, while the
// oracle's serde string field keeps them, so the written text is restored.
func restoreDigestText(text string, raw map[string]any) {
	var root yaml.Node
	if err := yaml.Unmarshal([]byte(text), &root); err != nil || len(root.Content) == 0 {
		return
	}
	paths := mappingValue(mappingValue(mappingValue(mappingValue(root.Content[0], "policies"), "conventions"), "license"), "paths")
	if paths == nil || paths.Kind != yaml.SequenceNode {
		return
	}
	policies := valueAs[map[string]any](raw["policies"])
	conventions := valueAs[map[string]any](policies["conventions"])
	license := valueAs[map[string]any](conventions["license"])
	entries := valueAs[[]any](license["paths"])
	for index, item := range entries {
		entry, ok := item.(map[string]any)
		if !ok || index >= len(paths.Content) {
			continue
		}
		digest := mappingValue(paths.Content[index], "sha256")
		if digest != nil && digest.Kind == yaml.ScalarNode {
			entry["sha256"] = digest.Value
		}
	}
}

// checkRunOnMembership refuses a surface membership that names a field outside
// `reason` and `bind`, the only fields the oracle's GateMembership accepts. A
// gate's command belongs to the gate, never to one surface.
func checkRunOnMembership(gates []*yaml.Node) error {
	for index, entry := range gates {
		runOn := mappingValue(entry, "run-on")
		if runOn == nil || runOn.Kind != yaml.MappingNode {
			continue
		}
		for surface := 0; surface < len(runOn.Content); surface += 2 {
			surfaceName := runOn.Content[surface].Value
			membership := runOn.Content[surface+1]
			if membership.Kind != yaml.MappingNode {
				continue
			}
			for field := 0; field < len(membership.Content); field += 2 {
				key := membership.Content[field]
				if key.Value != "reason" && key.Value != "bind" {
					return fmt.Errorf("%s: gates.entries[%d].run-on.%s: unknown field `%s`, %w %d column %d", Path, index, surfaceName, key.Value, errExpectedOneOfReasonBind, key.Line, key.Column)
				}
			}
		}
	}
	return nil
}

// gateEntriesNodes locates the gates.entries sequence in document order.
func gateEntriesNodes(root *yaml.Node) []*yaml.Node {
	document := root
	if root.Kind == yaml.DocumentNode && len(root.Content) > 0 {
		document = root.Content[0]
	}
	gates := mappingValue(document, "gates")
	if gates == nil || gates.Kind != yaml.MappingNode {
		return nil
	}
	entries := mappingValue(gates, "entries")
	if entries == nil || entries.Kind != yaml.SequenceNode {
		return nil
	}
	return entries.Content
}

// mappingValue returns the value for one mapping key, or nil.
func mappingValue(node *yaml.Node, key string) *yaml.Node {
	if node == nil || node.Kind != yaml.MappingNode {
		return nil
	}
	for index := 0; index < len(node.Content); index += 2 {
		if node.Content[index].Value == key {
			return node.Content[index+1]
		}
	}
	return nil
}

// serdeTypeName renders one non-struct YAML node the way serde_yaml names
// the mismatched type in its malformed errors.
func serdeTypeName(node *yaml.Node, structure string) string {
	switch node.Kind {
	case yaml.SequenceNode, yaml.AliasNode:
		return "invalid type: sequence, expected struct " + structure
	case yaml.DocumentNode, yaml.MappingNode, yaml.ScalarNode:
		fallthrough
	default:
		switch node.Tag {
		case "!!int":
			return fmt.Sprintf("invalid type: integer `%s`, expected struct %s", node.Value, structure)
		case "!!float":
			return fmt.Sprintf("invalid type: floating point `%s`, expected struct %s", node.Value, structure)
		case "!!bool":
			return fmt.Sprintf("invalid type: boolean `%s`, expected struct %s", node.Value, structure)
		case "!!null":
			return "invalid type: unit value, expected struct " + structure
		default:
			return fmt.Sprintf("invalid type: string %s, expected struct %s", quoteSerdeString(node.Value), structure)
		}
	}
}

// quoteSerdeString renders a YAML string the way Rust's debug format does
// for serde's `string "..."` invalid-type message.
func quoteSerdeString(value string) string {
	var out strings.Builder
	out.WriteByte('"')
	for _, character := range value {
		switch character {
		case '"':
			out.WriteString("\\\"")
		case '\\':
			out.WriteString("\\\\")
		case '\n':
			out.WriteString("\\n")
		case '\r':
			out.WriteString("\\r")
		case '\t':
			out.WriteString("\\t")
		default:
			if character < ' ' || character == 0x7f {
				fmt.Fprintf(&out, "\\u{%x}", character)
			} else {
				out.WriteRune(character)
			}
		}
	}
	out.WriteByte('"')
	return out.String()
}

// checkQualityCycleCeiling refuses a configured gate cycle ceiling outside
// 1 to 3 while the configuration is read, the way the oracle has since the
// key was added: a gate never runs more than three cycles, and neither does
// the default a gate run reads.
func checkQualityCycleCeiling(raw map[string]any) error {
	policies := valueAs[map[string]any](raw["policies"])
	governance := valueAs[map[string]any](policies["governance"])
	gates := valueAs[map[string]any](governance["quality-gates"])
	defaults := valueAs[map[string]any](gates["defaults"])
	ceiling, present := defaults["max-cycles"]
	if !present || ceiling == nil {
		return nil
	}
	cycles, ok := ceiling.(int)
	if !ok || cycles < 1 || cycles > 3 {
		return fmt.Errorf("%s: %w", Path, errLine1PoliciesGovernanceQuality)
	}
	return nil
}

// Environment returns the raw top-level environment group. An absent or null
// group is undeclared; an explicitly empty mapping is a declared empty
// policy, which plans and zero-count operations accept.
func (d *Document) Environment() (map[string]any, bool) {
	raw, present := d.raw["environment"]
	if !present || raw == nil {
		return nil, false
	}
	mapping, ok := raw.(map[string]any)
	if !ok {
		return nil, false
	}
	return mapping, true
}

// Harness returns the raw top-level harness group. An absent or null group
// is undeclared; an explicitly empty mapping is a declared empty policy,
// which the planner refuses with its own reason.
func (d *Document) Harness() (map[string]any, bool) {
	raw, present := d.raw["harness"]
	if !present || raw == nil {
		return nil, false
	}
	mapping, ok := raw.(map[string]any)
	if !ok {
		return nil, false
	}
	return mapping, true
}

// Toolchains returns the raw top-level toolchains group. An absent or null
// group is undeclared; an explicitly empty mapping is a declared empty
// policy, which plans and zero-count operations accept.
func (d *Document) Toolchains() (map[string]any, bool) {
	raw, present := d.raw["toolchains"]
	if !present || raw == nil {
		return nil, false
	}
	mapping, ok := raw.(map[string]any)
	if !ok {
		return nil, false
	}
	return mapping, true
}

// PolicyGroup returns the raw mapping for a policy group.
func (d *Document) PolicyGroup(group, name string) (map[string]any, bool) {
	policies, ok := d.policies[group].(map[string]any)
	if !ok {
		return nil, false
	}
	mapping, ok := policies[name].(map[string]any)
	return mapping, ok
}

// ScanExcludeDirectories returns the directory names excluded from every
// tree walk. An omitted scan section excludes nothing; a malformed one is
// refused rather than read as an empty list.
func (d *Document) ScanExcludeDirectories() ([]string, error) {
	raw, present := d.raw["scan"]
	if !present {
		return nil, nil
	}
	section, found := raw.(map[string]any)
	if !found {
		return nil, fmt.Errorf("%s: %w", Path, errScanExcludeDirectoriesNamesNo)
	}
	for key := range section {
		if key != "exclude-directories" {
			return nil, fmt.Errorf("%s: %w `%s`", Path, errScanNamesUnknownKey, key)
		}
	}
	list, present := section["exclude-directories"]
	if !present {
		return nil, nil
	}
	items, found := list.([]any)
	if !found {
		return nil, fmt.Errorf("%s: %w", Path, errScanExcludeDirectoriesNamesNo)
	}
	var excluded []string
	for _, item := range items {
		name, ok := item.(string)
		if !ok {
			return nil, fmt.Errorf("%s: %w", Path, errScanExcludeDirectoriesNamesNo)
		}
		excluded = append(excluded, name)
	}
	return excluded, nil
}

// HasGates reports whether the gates group is declared. An omitted group is
// refused, never read as an empty lifecycle.
func (d *Document) HasGates() bool { return d.hasGates }

// GateIDsOn lists gate ids running on one surface, in declaration order.
func (d *Document) GateIDsOn(surface string) []string {
	var ids []string
	for _, gate := range d.gates {
		if gate.RunOn == nil {
			continue
		}
		if _, ok := gate.RunOn[surface]; ok {
			ids = append(ids, gate.ID)
		}
	}
	return ids
}

// GatesOn returns the gates running on one surface.
func (d *Document) GatesOn(surface string) []Gate {
	var selected []Gate
	for _, gate := range d.gates {
		if gate.RunOn == nil {
			continue
		}
		if _, ok := gate.RunOn[surface]; ok {
			selected = append(selected, gate)
		}
	}
	return selected
}
