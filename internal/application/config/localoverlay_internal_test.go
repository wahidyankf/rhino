package config

import (
	"strings"
	"testing"
)

func TestDecodeLocalOverlayReadsEveryField(t *testing.T) {
	t.Parallel()

	overlay, err := DecodeLocalOverlay("repo-config.local.yml", []byte(`agent_tiers:
  fast:
    alpha: {model: one, effort: low}
    beta: {model: two, effort: null}
agents:
  builder:
    tier: plan
    alpha: {model: three}
  researcher: {}
`))
	if err != nil {
		t.Fatalf("valid file refused: %v", err)
	}
	first, second := overlay.Tiers["fast"]["alpha"], overlay.Tiers["fast"]["beta"]
	if first.Model != "one" || first.Effort == nil || *first.Effort != "low" || second.Effort != nil {
		t.Fatalf("tier bindings = %+v %+v", first, second)
	}
	if choice := overlay.Agents["builder"]; choice.Tier != "plan" || choice.Profiles["alpha"].Model != "three" {
		t.Fatalf("agent choice = %+v", choice)
	}
}

func TestDecodeLocalOverlayAcceptsAnEmptyFile(t *testing.T) {
	t.Parallel()

	for _, text := range []string{"", "# nothing yet\n", "agent_tiers:\nagents: {}\n"} {
		overlay, err := DecodeLocalOverlay("repo-config.local.yml", []byte(text))
		if err != nil || len(overlay.Tiers) != 0 || len(overlay.Agents) != 0 {
			t.Fatalf("%q = %+v, %v", text, overlay, err)
		}
	}
}

func TestDecodeLocalOverlayRefusesByKeyNeverByValue(t *testing.T) {
	t.Parallel()

	for text, want := range map[string]string{
		"- secret-item":                                       "is not a YAML mapping at line 1",
		"agents: {}\n---\nagents: {}":                         "exactly one YAML document",
		"secret key!: 1":                                      "<unprintable key>: unknown key",
		"agent_tiers: secret-value":                           "agent_tiers: expected a mapping",
		"agent_tiers: {fast: secret-value}":                   "agent_tiers.fast: expected a mapping",
		"agent_tiers: {fast: {alpha: secret-value}}":          "agent_tiers.fast.alpha: expected a mapping",
		"agent_tiers: {fast: {alpha: {effort: secret-e}}}":    "agent_tiers.fast.alpha.model: is required",
		"agents: secret-value":                                "agents: expected a mapping",
		"agents: {builder: secret-value}":                     "agents.builder: expected a mapping",
		"agents: {builder: {tier: 7}}":                        "agents.builder.tier: expected text",
		"agents: {builder: {alpha: secret-value}}":            "agents.builder.alpha: expected a mapping",
		"agents: {builder: {alpha: {model: m, effort: 7}}}":   "agents.builder.alpha.effort: expected text",
		"agents: {builder: {alpha: {model: \"secret\\nb\"}}}": "agents.builder.alpha.model:",
		"agents: {builder: {alpha: {model: \"  \"}}}":         "agents.builder.alpha.model: must not be empty",
	} {
		_, err := DecodeLocalOverlay("repo-config.local.yml", []byte(text))
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: error = %v, want %q", text, err, want)
			continue
		}
		if strings.Contains(err.Error(), "secret-") {
			t.Errorf("%q: error repeats a value: %v", text, err)
		}
	}
}

func TestHarnessLocalFilesReadsTheDeclaredNames(t *testing.T) {
	t.Parallel()

	document, err := Parse("schema: rhino/repo-config/v2\nharness:\n  machine-local: {file: a.local.yml, example: a.example.yml}\n")
	if err != nil {
		t.Fatal(err)
	}
	file, example, declared, err := document.HarnessLocalFiles()
	if err != nil || !declared || file != "a.local.yml" || example != "a.example.yml" {
		t.Fatalf("HarnessLocalFiles = %q %q %v %v", file, example, declared, err)
	}
	document, err = Parse("schema: rhino/repo-config/v2\n")
	if err != nil {
		t.Fatal(err)
	}
	if _, _, declared, err := document.HarnessLocalFiles(); declared || err != nil {
		t.Fatalf("no harness group = %v %v", declared, err)
	}
}
