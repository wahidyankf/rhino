package config

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"

	"go.yaml.in/yaml/v3"
)

// LocalOverlay is one decoded machine-local harness override file. Its shape has been checked; whether its tiers,
// profiles, agents, and efforts exist is the repository's question, which the caller answers.
type LocalOverlay struct {
	Tiers  map[string]map[string]LocalBinding // tier, then profile identifier
	Agents map[string]LocalAgentChoice
}

// LocalBinding is one model a person binds. It replaces the whole committed model and effort pair.
type LocalBinding struct {
	Model  string
	Effort *string // nil when the file names none
}

// LocalAgentChoice is what a person wrote about one agent: another tier, a model per profile, or both.
type LocalAgentChoice struct {
	Tier     string // empty when the agent keeps its own tier
	Profiles map[string]LocalBinding
}

// overlayTierKey is the one key of an agent entry that is not a profile identifier.
const overlayTierKey = "tier"

var overlayKeyPattern = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,64}$`)

// OverlayKey spells one key of the override file for a refusal. A key that does not look like an identifier is
// unvalidated text, so it is not repeated.
func OverlayKey(key string) string {
	if overlayKeyPattern.MatchString(key) {
		return key
	}
	return "<unprintable key>"
}

// DecodeLocalOverlay decodes one machine-local harness override file. A refusal names the file and the key path,
// never a value.
func DecodeLocalOverlay(file string, text []byte) (*LocalOverlay, error) {
	var raw map[string]any
	decoder := yaml.NewDecoder(bytes.NewReader(text))
	if err := decoder.Decode(&raw); err != nil && !errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("%s: %w %s", file, errIsNotAYamlMapping, yamlLine(err))
	}
	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("%s: %w", file, errMustHoldExactlyOneYaml)
	}
	for _, key := range sortedKeys(raw) {
		if key != "agent_tiers" && key != "agents" {
			return nil, fmt.Errorf("%s: %s: %w", file, OverlayKey(key), errUnknownKey)
		}
	}
	tiers, err := overlayTiers(file, raw["agent_tiers"])
	if err != nil {
		return nil, err
	}
	agents, err := overlayAgents(file, raw["agents"])
	if err != nil {
		return nil, err
	}
	return &LocalOverlay{Tiers: tiers, Agents: agents}, nil
}

// overlayTiers decodes agent_tiers: each tier binds profiles to models.
func overlayTiers(file string, raw any) (map[string]map[string]LocalBinding, error) {
	tiers, err := overlayMapping(file, "agent_tiers", raw, true)
	if err != nil {
		return nil, err
	}
	decoded := map[string]map[string]LocalBinding{}
	for _, tier := range sortedKeys(tiers) {
		where := "agent_tiers." + OverlayKey(tier)
		profiles, overlayErr := overlayMapping(file, where, tiers[tier], false)
		if overlayErr != nil {
			return nil, overlayErr
		}
		bindings := map[string]LocalBinding{}
		for _, profile := range sortedKeys(profiles) {
			binding, bindingErr := overlayBinding(file, where+"."+OverlayKey(profile), profiles[profile])
			if bindingErr != nil {
				return nil, bindingErr
			}
			bindings[profile] = binding
		}
		decoded[tier] = bindings
	}
	return decoded, nil
}

// overlayAgents decodes agents: each agent may choose a tier and bind
// profiles of its own.
func overlayAgents(file string, raw any) (map[string]LocalAgentChoice, error) {
	agents, err := overlayMapping(file, "agents", raw, true)
	if err != nil {
		return nil, err
	}
	decoded := map[string]LocalAgentChoice{}
	for _, agent := range sortedKeys(agents) {
		where := "agents." + OverlayKey(agent)
		entry, entryErr := overlayMapping(file, where, agents[agent], false)
		if entryErr != nil {
			return nil, entryErr
		}
		choice, choiceErr := overlayAgentChoice(file, where, entry)
		if choiceErr != nil {
			return nil, choiceErr
		}
		decoded[agent] = choice
	}
	return decoded, nil
}

// overlayAgentChoice decodes one agent's tier and profile bindings.
func overlayAgentChoice(file, where string, entry map[string]any) (LocalAgentChoice, error) {
	choice := LocalAgentChoice{Profiles: map[string]LocalBinding{}}
	for _, key := range sortedKeys(entry) {
		if key == overlayTierKey {
			tier, err := overlayText(file, where+"."+overlayTierKey, entry[key])
			if err != nil {
				return LocalAgentChoice{}, err
			}
			choice.Tier = tier
			continue
		}
		binding, err := overlayBinding(file, where+"."+OverlayKey(key), entry[key])
		if err != nil {
			return LocalAgentChoice{}, err
		}
		choice.Profiles[key] = binding
	}
	return choice, nil
}

// overlayMapping reads one mapping of the file. An optional section may be absent or empty.
func overlayMapping(file, where string, value any, optional bool) (map[string]any, error) {
	if value == nil && optional {
		return nil, nil //nolint:nilnil // An absent optional declaration decodes to nil with no error.
	}
	mapping, ok := value.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("%s: %s: %w", file, where, errExpectedAMapping)
	}
	return mapping, nil
}

// overlayBinding reads one `{model, effort?}` pair.
func overlayBinding(file, where string, value any) (LocalBinding, error) {
	entry, err := overlayMapping(file, where, value, false)
	if err != nil {
		return LocalBinding{}, err
	}
	for _, key := range sortedKeys(entry) {
		if key != "model" && key != "effort" {
			return LocalBinding{}, fmt.Errorf("%s: %s.%s: %w", file, where, OverlayKey(key), errUnknownKey)
		}
	}
	model, err := overlayText(file, where+".model", entry["model"])
	if err != nil {
		return LocalBinding{}, err
	}
	binding := LocalBinding{Model: model}
	if raw := entry["effort"]; raw != nil {
		effort, err := overlayText(file, where+".effort", raw)
		if err != nil {
			return LocalBinding{}, err
		}
		binding.Effort = &effort
	}
	return binding, nil
}

// overlayText reads one required, non-empty, one-line text.
func overlayText(file, where string, value any) (string, error) {
	if value == nil {
		return "", fmt.Errorf("%s: %s: %w", file, where, errIsRequired)
	}
	text, ok := value.(string)
	if !ok {
		return "", fmt.Errorf("%s: %s: %w", file, where, errExpectedText)
	}
	if strings.TrimSpace(text) == "" {
		return "", fmt.Errorf("%s: %s: %w", file, where, errMustNotBeEmpty)
	}
	if reason := oneLineReason(text); reason != "" {
		return "", reasonError(file + ": " + where + ": " + reason)
	}
	return text, nil
}

// HarnessLocalFiles returns the declared root file names of the machine-local harness override, the file and then
// its example, and whether the harness `machine-local` group is declared. An absent or null group is undeclared.
func (d *Document) HarnessLocalFiles() (string, string, bool, error) {
	harness, ok := d.Harness()
	if !ok {
		return "", "", false, nil
	}
	return rootFilePair(harness["machine-local"], "the harness `machine-local` group", "harness.machine-local.")
}
