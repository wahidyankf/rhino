package cli

import (
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/wahidyankf/rhino/internal/application"
	platformcli "github.com/wahidyankf/rhino/internal/platform/cli"
)

// The ports a command may call, each named after the field of Ports that holds it.
const (
	portLauncher    = "Launcher"
	portEnvironment = "Environment"
	portToolchains  = "Toolchains"
	portAdapters    = "Adapters"
	portModels      = "Models"
	portMutations   = "Mutations"
	portVault       = "Vault"
	portVaultFiles  = "VaultFiles"
)

// portConfiguration declares every policy a command reads, so that no command
// is refused before it reaches the ports it holds.
const portConfiguration = `schema: rhino/repo-config/v2
gates:
  composition:
    pull-request: { relation: at-least }
  wiring:
    hooks: { directory: .husky }
    ci: { directory: .github/workflows }
    local-surfaces: { pre-commit: [passes] }
  entries:
    - id: passes
      type: check
      command: { executable: "true", args: [] }
      run-on:
        pre-commit: { reason: fixture }
        pull-request: { reason: fixture }
    - id: rewrite
      type: mutation
      inputs:
        staged: { kind: files }
      mutation: { local: apply-index, ci: verify-clean }
      command: { executable: rewrite, args: [{ input: staged.paths, expand: repeat }] }
      run-on:
        pre-commit:
          bind:
            staged: { source: git-index }
        pull-request:
          bind:
            staged: { source: explicit-range, range: explicit }
policies:
  behaviour:
    corpus: [specs]
    levels:
      unit: ["checks/unit/**"]
      integration: ["checks/integration/**"]
      e2e: ["checks/e2e/**"]
  governance:
    vendor: { roots: [rules], forbidden-terms: [ExampleVendor] }
    layers:
      root: gov
      order: [principles, workflows]
      categories: { principles: [general] }
    traceability:
      artifacts:
        - { id: why, path: docs/why.md }
        - { id: how, path: docs/how.md }
      relationships:
        - { from: how, to: why }
    quality-gates:
      root: workflows
      agents: agents
      groups: [quality]
      gate-group: quality
      gate-headings: [Verdict]
      verdict-heading: Verdict
      verdicts: [PASS, FAIL]
      propagation-headings: [Contract]
      defaults: { mode: normal, max-cycles: 2 }
    word-budget:
      count: whitespace-separated
      surfaces:
        - { glob: "**/*.md", fail: 400 }
    directory-map:
      trees:
        - { path: docs }
  markdown:
    frontmatter:
      surfaces:
        - { glob: "**/*.md", require: [title] }
    heading-hierarchy:
      surfaces:
        - glob: "**/*.md"
      single-h1: true
      max-level-jump: 1
    internal-link: {}
    mermaid:
      node-label-graphemes: 8
      edge-label-graphemes: 8
      fill-colors: ["#0173B2"]
      edge-colors: ["#000000"]
      text-colors: ["#FFFFFF"]
    metadata:
      surfaces:
        - glob: "agents/*.md"
          schema: agent
    naming:
      surfaces:
        - { glob: "**/*.md", style: kebab-case }
      exempt: ["**/README.md"]
    readme-index:
      trees:
        - { path: docs, require-direct-children: every-directory }
  conventions:
    emoji:
      prohibited:
        - glob: "**/*.json"
    license:
      paths:
        - { path: LICENSE, identifiers: [MIT] }
environment:
  examples:
    - { source: config/app.example, target: config/app.settings }
  contracts:
    - { path: config/app.example, keys: [SERVICE_NAME] }
  detectors:
    - { language: go, paths: [main.go] }
  staged:
    forbidden: ["secret.txt"]
  vault:
    provider: bitwarden
    server: https://vault.example.com
    prefix: example/fixture
    environments: [local]
    patterns: ["config/*.env"]
    entries:
      - { path: config/app.env, class: vault, form: env, app: web, env: local, mode: "0600", keys: [ALPHA_KEY] }
toolchains:
  entries:
    - id: formatter
      executable: fixture-formatter
      probe: [--version]
      parser: first-token
      version: 1.2.3
      required: true
      provision:
        - { platform: linux, executable: fixture-install }
context:
  file: context.local.yml
  example: context.local.example.yml
harness:
  canonical:
    agents:
      name: name
      description: description
      tier: tier
      grants: requires
      denials: denies
      constraints: constraints
    skills: { name: name, description: description }
  requirements:
    capabilities: [read]
    grants: [files-read]
    routes: [canonical-import]
    identities: [reviewer]
  profiles:
    - id: alpha
      supports:
        capabilities: [read]
        grants: [files-read]
        routes: [canonical-import]
        identities: [reviewer]
      instruction-adapter: { path: CLAUDE.md, route: "@{path}" }
      agent-adapter:
        path: adapters/alpha/agents/{name}.md
        format: front-matter
        route-field: body
        route: "Read {path} completely."
        identity: { name: name, description: description }
        tier-fields: { model: model, effort: effort }
      skill-adapter:
        path: adapters/alpha/skills/{name}/SKILL.md
        format: front-matter
        route-field: body
        route: "Read {path} completely."
        identity: { name: name, description: description }
      tiers:
        fast: { model-resolve: { command: [list-models], pattern: "model-*", fallback: model-1 }, effort: low }
`

// portFiles is the repository every command starts in.
func portFiles() map[string]string {
	return map[string]string{
		"repo-config.yml":    portConfiguration,
		"config/app.example": "SERVICE_NAME=example\n",
		"main.go":            "package main\n",
		"LICENSE":            "MIT\n",
		"docs/README.md":     "# Docs\n",
		"AGENTS.md":          "# Instructions\n",
		".agents/agents/reviewer.md": "---\nname: reviewer\ndescription: Review changes.\ntier: fast\n" +
			"requires:\n  - files-read\n---\nReview.\n",
		".agents/skills/tidy/SKILL.md": "---\nname: tidy\ndescription: Tidy files.\n---\nTidy.\n",
		".husky/pre-commit":            "rhino gate run --surface pre-commit\n",
		"specs/demo.feature":           "Feature: Demo\n\n  Scenario: It works\n    Given a thing\n",
	}
}

// portUse is what one command needs to run to its end, and the ports it calls.
type portUse struct {
	flags []string
	files map[string]string
	ports []string
}

// portUses names, for every command, the ports it needs. A command with no
// ports listed must call none. A new command needs an entry here.
func portUses() map[string]portUse {
	held := map[string]string{"config/app.settings": "SERVICE_NAME=kept\n"}
	backedUp := map[string]string{"backup/config/app.settings": "SERVICE_NAME=kept\n"}
	return map[string]portUse{
		"repo-config validate":              {},
		"gate run":                          {flags: []string{"--surface", "pre-commit"}, ports: []string{portLauncher, portMutations}},
		"gate list":                         {},
		"gate validate":                     {},
		"behaviour coverage validate":       {},
		"gate wiring validate":              {},
		"governance vendor validate":        {},
		"governance layers validate":        {},
		"governance traceability validate":  {},
		"governance quality-gates validate": {},
		"governance word-budget validate":   {},
		"governance directory-map validate": {},
		"context list":                      {},
		"harness adapters validate":         {},
		"harness adapters generate":         {ports: []string{portAdapters, portModels}},
		"env backup":                        {flags: []string{"--dir", "backup"}, files: held, ports: []string{portEnvironment}},
		"env validate":                      {},
		"env init":                          {flags: []string{"--apply"}, ports: []string{portEnvironment}},
		"env restore":                       {flags: []string{"--dir", "backup"}, files: backedUp, ports: []string{portEnvironment}},
		"env pull":                          {ports: []string{portVault, portVaultFiles}},
		"env push":                          {ports: []string{portVault}},
		"env diff":                          {ports: []string{portVault}},
		"toolchain validate":                {ports: []string{portToolchains}},
		"toolchain provision":               {flags: []string{"--apply"}, ports: []string{portToolchains}},
		"md frontmatter validate":           {},
		"md heading-hierarchy validate":     {},
		"metadata validate":                 {},
		"md internal-link validate":         {},
		"md mermaid validate":               {},
		"md naming validate":                {},
		"md readme-index validate":          {},
		"convention emoji validate":         {},
		"convention license validate":       {},
		"version":                           {},
	}
}

// Each route closes over the Ports value, so the only evidence of what a command
// can reach is what it calls. Every command therefore runs over ports that
// record their calls, and must run to its end: a refused run proves nothing.
func TestEveryCommandCallsOnlyThePortsItNeeds(t *testing.T) {
	t.Parallel()

	uses := portUses()
	leaves := platformcli.Leaves()
	if len(leaves) != len(uses) {
		t.Errorf("the command table holds %d commands and %d have a port entry", len(leaves), len(uses))
	}
	for _, leaf := range leaves {
		command := strings.Join(leaf.Path, " ")
		use, listed := uses[command]
		if !listed {
			t.Errorf("rhino %s has no port entry; name the ports it needs", command)
			continue
		}
		t.Run(command, func(t *testing.T) {
			t.Parallel()

			called, outcome := runRecordingPorts(t, append(slices.Clone(leaf.Path), use.flags...), use.files)
			if outcome.ExitCode == platformcli.ExitRefused {
				t.Fatalf("the run was refused, so it reached no port: %s%s", outcome.Stdout, outcome.Stderr)
			}
			if want := slices.Sorted(slices.Values(use.ports)); !slices.Equal(called, want) {
				t.Fatalf("called ports %v, want %v", called, want)
			}
		})
	}
}

// The control for the test above: it compares exact calls, so a port that some
// command owns is seen to be recorded. This holds every port to having an owner.
func TestEveryPortHasACommandThatOwnsIt(t *testing.T) {
	t.Parallel()

	owned := map[string]bool{}
	for _, use := range portUses() {
		for _, port := range use.ports {
			owned[port] = true
		}
	}
	var declared []string
	for field := range reflect.TypeFor[Ports]().Fields() {
		if field.Type.Kind() == reflect.Interface {
			declared = append(declared, field.Name)
		}
	}
	slices.Sort(declared)
	if got := slices.Sorted(maps.Keys(owned)); !slices.Equal(got, declared) {
		t.Fatalf("ports with an owning command = %v, want every port of Ports %v", got, declared)
	}
}

// runRecordingPorts runs one command in an in-memory repository over recording
// ports, and returns the names of the ports it called.
func runRecordingPorts(t *testing.T, args []string, files map[string]string) ([]string, platformcli.Outcome) {
	t.Helper()

	world := newUnitWorld()
	world.ensureGit()
	world.git.setIndex("notes/one.txt", "one\n")
	all := portFiles()
	maps.Copy(all, files)
	for name, content := range all {
		if err := world.writeRepoFile(name, content); err != nil {
			t.Fatal(err)
		}
	}
	calls := &portCalls{called: map[string]bool{}}
	routes := Routes(Ports{
		Launcher:    launcherRecorder{calls},
		Environment: environmentRecorder{calls},
		Toolchains:  toolchainRecorder{calls},
		Adapters:    adapterRecorder{calls},
		Models:      modelRecorder{calls},
		Mutations:   mutationRecorder{calls},
		Vault:       vaultRecorder{calls},
		VaultFiles:  vaultFileRecorder{calls},
		Platform:    "linux",
		Version:     "v0.0.0-test",
		Commit:      "0000000",
	})
	outcome := platformcli.Dispatch(newMemTree(world.files, unitRepo, world.git), args, nil, routes)
	return slices.Sorted(maps.Keys(calls.called)), outcome
}

// portCalls is the ports one run called.
type portCalls struct{ called map[string]bool }

func (c *portCalls) record(port string) { c.called[port] = true }

// Each recorder below records its port and reports success.

type launcherRecorder struct{ calls *portCalls }

func (r launcherRecorder) Launch(application.GateLaunch) application.Launched {
	r.calls.record(portLauncher)
	return application.Launched{}
}

type environmentRecorder struct{ calls *portCalls }

func (r environmentRecorder) Create(string, []application.EnvironmentFile) error {
	r.calls.record(portEnvironment)
	return nil
}

func (r environmentRecorder) Restore(string, []application.EnvironmentRestoreFile) error {
	r.calls.record(portEnvironment)
	return nil
}

type toolchainRecorder struct{ calls *portCalls }

func (r toolchainRecorder) Run(application.ToolchainLaunch) (application.ToolchainResult, error) {
	r.calls.record(portToolchains)
	return application.ToolchainResult{}, nil
}

type adapterRecorder struct{ calls *portCalls }

func (r adapterRecorder) Replace(string, application.AdapterTransaction) error {
	r.calls.record(portAdapters)
	return nil
}

type modelRecorder struct{ calls *portCalls }

func (r modelRecorder) Resolve(application.ModelLaunch) (string, error) {
	r.calls.record(portModels)
	return "model-2\n", nil
}

type mutationRecorder struct{ calls *portCalls }

func (r mutationRecorder) ApplyIndex(application.MutationLaunch) (application.MutationOutcome, error) {
	r.calls.record(portMutations)
	return application.MutationOutcome{}, nil
}

func (r mutationRecorder) VerifyClean(application.MutationLaunch) (application.MutationOutcome, error) {
	r.calls.record(portMutations)
	return application.MutationOutcome{}, nil
}

// vaultRecorder is a provider holding one login for every name asked for.
type vaultRecorder struct{ calls *portCalls }

func (r vaultRecorder) Status(string) *application.VaultFault {
	r.calls.record(portVault)
	return nil
}

func (r vaultRecorder) Find(name string) ([]application.VaultItem, *application.VaultFault) {
	r.calls.record(portVault)
	return []application.VaultItem{{ID: "1", Name: name, Kind: "login", Password: "held"}}, nil
}

func (r vaultRecorder) CreateLogin(string, string) (application.VaultItem, *application.VaultFault) {
	r.calls.record(portVault)
	return application.VaultItem{}, nil
}

func (r vaultRecorder) UpdateLogin(application.VaultItem, string) *application.VaultFault {
	r.calls.record(portVault)
	return nil
}

func (r vaultRecorder) CreateNote(string) (application.VaultItem, *application.VaultFault) {
	r.calls.record(portVault)
	return application.VaultItem{}, nil
}

func (r vaultRecorder) AddAttachment(string, string, []byte) (application.VaultAttachment, *application.VaultFault) {
	r.calls.record(portVault)
	return application.VaultAttachment{}, nil
}

func (r vaultRecorder) ReadAttachment(string, string) ([]byte, *application.VaultFault) {
	r.calls.record(portVault)
	return nil, nil
}

func (r vaultRecorder) DeleteAttachment(string, string) *application.VaultFault {
	r.calls.record(portVault)
	return nil
}

type vaultFileRecorder struct{ calls *portCalls }

func (r vaultFileRecorder) Write(string, application.VaultFile) error {
	r.calls.record(portVaultFiles)
	return nil
}
