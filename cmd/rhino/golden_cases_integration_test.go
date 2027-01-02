// Integration level: this file reaches the real host, so the default build omits it (see .golangci.yml).

//go:build integration

package main

import (
	"maps"
	"slices"
	"strings"

	"github.com/wahidyankf/rhino/tests/bdd/vault/fakebw"
)

// The synthetic repositories the golden outputs are captured from. Every name
// and value here is invented for the fixture.

// goldenLeaves lists every leaf command, in the order the root help prints
// them. The group of a leaf is its path joined with hyphens.
func goldenLeaves() []string {
	return []string{
		"repo-config validate", "gate run", "gate list", "gate validate", "behaviour coverage validate",
		"gate wiring validate", "governance vendor validate", "governance layers validate",
		"governance traceability validate", "governance quality-gates validate",
		"governance word-budget validate", "governance directory-map validate", "context list",
		"harness adapters validate", "harness adapters generate", "env backup", "env validate", "env init",
		"env restore", "env pull", "env push", "env diff", "toolchain validate", "toolchain provision",
		"md frontmatter validate", "md heading-hierarchy validate", "metadata validate",
		"md internal-link validate", "md mermaid validate", "md naming validate", "md readme-index validate",
		"convention emoji validate", "convention license validate", "version",
	}
}

// goldenGroups is every golden file: one per leaf, then help and refusals.
func goldenGroups() []goldenGroup {
	var groups []goldenGroup
	for _, leaves := range []map[string][]goldenScenario{
		{
			"repo-config validate": repoConfigCases(), "gate run": gateRunCases(), "gate list": gateListCases(),
			"gate validate": gateValidateCases(), "behaviour coverage validate": behaviourCases(),
			"gate wiring validate": wiringCases(),
		},
		{
			"governance vendor validate": vendorCases(), "governance layers validate": layersCases(),
			"governance traceability validate":  traceabilityCases(),
			"governance quality-gates validate": qualityGatesCases(),
			"governance word-budget validate":   wordBudgetCases(),
			"governance directory-map validate": directoryMapCases(),
		},
		{
			"context list": contextCases(), "harness adapters validate": harnessValidateCases(),
			"harness adapters generate": harnessGenerateCases(),
		},
		{
			"env backup": environmentBackupCases(), "env validate": environmentValidateCases(),
			"env init": environmentInitCases(), "env restore": environmentRestoreCases(),
			"env pull": environmentPullCases(), "env push": environmentPushCases(), "env diff": environmentDiffCases(),
			"toolchain validate": toolchainValidateCases(), "toolchain provision": toolchainProvisionCases(),
		},
		{
			"md frontmatter validate": frontmatterCases(), "md heading-hierarchy validate": headingCases(),
			"metadata validate": metadataCases(), "md internal-link validate": internalLinkCases(),
			"md mermaid validate": mermaidCases(), "md naming validate": namingCases(),
			"md readme-index validate": readmeIndexCases(), "convention emoji validate": emojiCases(),
			"convention license validate": licenseCases(), "version": versionCases(),
		},
	} {
		for _, leaf := range slices.Sorted(maps.Keys(leaves)) {
			groups = append(groups, goldenGroup{
				name: strings.ReplaceAll(leaf, " ", "-"), twoFormats: true, scenarios: leaves[leaf],
			})
		}
	}
	return append(groups,
		goldenGroup{name: "help", scenarios: helpCases()},
		goldenGroup{name: "refusals", scenarios: refusalCases()})
}

// repository is a scenario that runs line, split at spaces, in a repository
// whose repo-config.yml declares body. files holds path and content pairs.
func repository(name, line, body string, files ...string) goldenScenario {
	held := map[string]string{"repo-config.yml": "schema: rhino/repo-config/v2\n" + body}
	for i := 0; i+1 < len(files); i += 2 {
		held[files[i]] = files[i+1]
	}
	return goldenScenario{name: name, args: strings.Fields(line), files: held}
}

// undeclared is the refusal of a repository that declares no policy at all.
func undeclared(line string) goldenScenario { return repository("undeclared", line, "") }

func repoConfigCases() []goldenScenario {
	const line = "repo-config validate"
	return []goldenScenario{
		repository("clean", line, ""),
		repository("unknown top-level key", line, "surprise: {}\n"),
		repository("unreadable yaml", line, "policies: [\n"),
		{name: "no configuration file", args: strings.Fields(line)},
	}
}

const goldenGates = `gates:
  composition:
    pull-request: { relation: at-least }
  entries:
    - id: passes
      type: check
      command: { executable: "true", args: [] }
      run-on:
        pre-commit: { reason: fixture }
        pull-request: { reason: fixture }
        manual: { reason: fixture }
    - id: fails
      type: check
      command: { executable: "false", args: [] }
      run-on:
        manual: { reason: fixture }
    - id: speaks
      type: check
      command: { executable: sh, args: [{ literal: scripts/speak.sh }] }
      run-on:
        manual: { reason: fixture }
    - id: absent
      type: check
      command: { executable: golden-absent-tool, args: [] }
      run-on:
        manual: { reason: fixture }
    - id: inert
      type: check
      command: { executable: ./scripts/inert.sh, args: [] }
      run-on:
        manual: { reason: fixture }
    - id: killed
      type: check
      command: { executable: sh, args: [{ literal: scripts/killed.sh }] }
      run-on:
        manual: { reason: fixture }
`

// gateScenario runs line in a repository holding the fixture gates and the
// children they start.
func gateScenario(name, line string) goldenScenario {
	return repository(name, line, goldenGates,
		"scripts/speak.sh", "echo child standard output\necho child standard error >&2\n",
		"scripts/inert.sh", "#!/bin/sh\n",
		"scripts/killed.sh", "kill -TERM $$\n")
}

const goldenMutation = `gates:
  composition:
    pull-request: { relation: at-least }
  entries:
    - id: rewrite
      type: mutation
      inputs:
        staged: { kind: files }
      mutation: { local: apply-index, ci: verify-clean }
      command: { executable: sh, args: [{ literal: scripts/rewrite.sh }, { input: staged.paths, expand: repeat }] }
      run-on:
        pre-commit:
          bind:
            staged: { source: git-index }
        pull-request:
          bind:
            staged: { source: explicit-range, range: explicit }
`

func gateRunCases() []goldenScenario {
	mutation := repository("mutation rewrites the index", "gate run --surface pre-commit", goldenMutation,
		"scripts/rewrite.sh", "for path in \"$@\"; do\n  case $path in notes/*) echo rewritten >>\"$path\" ;; esac\ndone\n")
	mutation.git, mutation.commit = true, true
	mutation.staged = map[string]string{"notes/one.txt": "one\n"}
	return []goldenScenario{
		gateScenario("passing gate", "gate run --surface manual --entry passes"),
		gateScenario("failing gate", "gate run --surface manual --entry passes --entry fails"),
		gateScenario("child output", "gate run --surface manual --entry speaks"),
		gateScenario("child not found", "gate run --surface manual --entry absent"),
		gateScenario("child not executable", "gate run --surface manual --entry inert"),
		gateScenario("child ended by a signal", "gate run --surface manual --entry killed"),
		gateScenario("surface with no gate", "gate run --surface main"),
		gateScenario("no surface", "gate run"),
		gateScenario("unknown surface", "gate run --surface nowhere"),
		gateScenario("unknown entry", "gate run --surface manual --entry nothing"),
		mutation,
		undeclared("gate run --surface manual"),
	}
}

func gateListCases() []goldenScenario {
	return []goldenScenario{gateScenario("declared", "gate list"), undeclared("gate list")}
}

func gateValidateCases() []goldenScenario {
	const line = "gate validate"
	return []goldenScenario{
		gateScenario("valid", line),
		repository("unknown surface", line, "gates:\n  composition:\n    pull-request: { relation: at-least }\n"+
			"  entries:\n    - id: odd\n      type: check\n      command: { executable: \"true\", args: [] }\n"+
			"      run-on:\n        ci: { reason: fixture }\n"),
		undeclared(line),
	}
}

const goldenBehaviour = `policies:
  behaviour:
    corpus: [specs]
    levels:
      unit: ["checks/unit/**"]
      integration: ["checks/integration/**"]
      e2e: ["checks/e2e/**"]
`

const goldenFeature = "Feature: Demo\n\n  Scenario: It works\n    Given a thing\n    When it runs\n    Then it ends\n"

// goldenBinding is one test file that covers the fixture scenario.
const goldenReference = "specs/demo.feature: It works"

const goldenBinding = "// @scenario " + goldenReference + "\n"

func behaviourCases() []goldenScenario {
	const line = "behaviour coverage validate"
	bound := []string{
		"specs/demo.feature", goldenFeature, "checks/unit/demo.txt", goldenBinding,
		"checks/integration/demo.txt", goldenBinding, "checks/e2e/demo.txt", goldenBinding,
	}
	return []goldenScenario{
		repository("covered", line, goldenBehaviour, bound...),
		repository("uncovered", line, goldenBehaviour, "specs/demo.feature", goldenFeature, "checks/unit/demo.txt", goldenBinding),
		repository("one rule", line+" --rules B04", goldenBehaviour, bound...),
		repository("unknown rule", line+" --rules B99", goldenBehaviour, bound...),
		undeclared(line),
	}
}

const goldenWiring = `gates:
  composition:
    pull-request: { relation: at-least }
  wiring:
    hooks:
      directory: .husky
    ci:
      directory: .github/workflows
    local-surfaces:
      pre-commit: [passes]
  entries:
    - id: passes
      type: check
      command: { executable: "true", args: [] }
      run-on:
        pre-commit: { reason: fixture }
        pull-request: { reason: fixture }
`

func wiringCases() []goldenScenario {
	const line = "gate wiring validate"
	return []goldenScenario{
		repository("agreeing", line, goldenWiring, ".husky/pre-commit", "rhino gate run --surface pre-commit\n",
			".github/workflows/check.yml", "on: pull_request\njobs:\n  check:\n    runs-on: fixture\n    steps:\n"+
				"      - run: rhino gate run --surface pull-request\n"),
		repository("disagreeing", line, goldenWiring, ".husky/pre-push", "echo unrelated\n"),
		undeclared(line),
	}
}

func vendorCases() []goldenScenario {
	const (
		line = "governance vendor validate"
		body = "policies:\n  governance:\n    vendor:\n      roots: [rules]\n      forbidden-terms: [ExampleVendor]\n"
	)
	return []goldenScenario{
		repository("clean", line, body, "rules/one.md", "Neutral words.\n"),
		repository("finding", line, body, "rules/one.md", "Ask ExampleVendor.\n"),
		undeclared(line),
	}
}

func layersCases() []goldenScenario {
	const (
		line = "governance layers validate"
		body = "policies:\n  governance:\n    layers:\n      root: gov\n      order: [principles, workflows]\n" +
			"      categories:\n        principles: [general]\n"
	)
	return []goldenScenario{
		repository("clean", line, body, "gov/principles/general/one.md", "One.\n", "gov/workflows/two.md", "Two.\n"),
		repository("findings", line, body, "gov/principles/odd/one.md", "One.\n", "gov/loose.md", "Loose.\n"),
		undeclared(line),
	}
}

func traceabilityCases() []goldenScenario {
	const (
		line = "governance traceability validate"
		body = "policies:\n  governance:\n    traceability:\n      artifacts:\n        - { id: why, path: docs/why.md }\n" +
			"        - { id: how, path: docs/how.md }\n      relationships:\n        - { from: how, to: why }\n"
	)
	return []goldenScenario{
		repository("clean", line, body, "docs/why.md", "Why.\n", "docs/how.md", "See [why](why.md).\n"),
		repository("findings", line, body, "docs/how.md", "No link.\n"),
		undeclared(line),
	}
}

const goldenQualityGates = `policies:
  governance:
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
`

func qualityGatesCases() []goldenScenario {
	const line = "governance quality-gates validate"
	return []goldenScenario{
		repository("clean", line, goldenQualityGates, "workflows/README.md", "# Workflows\n"),
		repository("findings", line, goldenQualityGates+"      gates:\n        - family: plan\n",
			"workflows/README.md", "# Workflows\n", "workflows/stray/one.md", "# One\n"),
		repository("cycle ceiling", line, strings.Replace(goldenQualityGates, "max-cycles: 2", "max-cycles: 9", 1)),
		undeclared(line),
	}
}

func wordBudgetCases() []goldenScenario {
	const (
		line = "governance word-budget validate"
		body = "policies:\n  governance:\n    word-budget:\n      count: whitespace-separated\n" +
			"      surfaces:\n        - { glob: \"**/*.md\", fail: 4 }\n"
	)
	return []goldenScenario{
		repository("within", line, body, "one.md", "three short words\n"),
		repository("over", line, body, "one.md", "one two three four five six\n"),
		undeclared(line),
	}
}

func directoryMapCases() []goldenScenario {
	const (
		line = "governance directory-map validate"
		body = "policies:\n  governance:\n    directory-map:\n      trees:\n        - { path: docs }\n"
		full = "# Docs\n\n## Directory Map\n\n- [one.md](one.md) - one.\n"
	)
	return []goldenScenario{
		repository("mapped", line, body, "docs/README.md", full, "docs/one.md", "One.\n"),
		repository("unmapped", line, body, "docs/README.md", full, "docs/one.md", "One.\n", "docs/two.md", "Two.\n"),
		repository("one directory", line+" --directory docs", body, "docs/README.md", full, "docs/one.md", "One.\n"),
		repository("absent directory", line+" --directory nowhere", body, "docs/README.md", full),
		undeclared(line),
	}
}

const goldenContext = `context:
  file: context.local.yml
  example: context.local.example.yml
`

const goldenContextFile = `projects_root: ~/example-projects
contexts:
  - name: example-vault
    when_to_use: When a task needs the example notes.
    path: ~/vaults/example-vault
    access: read_only
machines:
  - name: example-desk
    when_to_use: When a task needs the example machine.
    ssh: example-desk
    path: ~/example-projects
`

func contextCases() []goldenScenario {
	const line = "context list"
	return []goldenScenario{
		repository("local file", line, goldenContext, "context.local.yml", goldenContextFile),
		repository("no local file", line, goldenContext),
		repository("example", line+" --example", goldenContext, "context.local.example.yml", goldenContextFile),
		repository("invalid local file", line, goldenContext, "context.local.yml", "surprise: 1\n"),
		undeclared(line),
	}
}

const goldenHarness = `harness:
  canonical:
    agents:
      name: name
      description: description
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
      skill-adapter:
        path: adapters/alpha/skills/{name}/SKILL.md
        format: front-matter
        route-field: body
        route: "Read {path} completely."
        identity: { name: name, description: description }
`

// harnessScenario runs line in a repository holding canonical sources and no
// adapter yet.
func harnessScenario(name, line string) goldenScenario {
	return repository(name, line, goldenHarness,
		"AGENTS.md", "# Instructions\n",
		".agents/agents/reviewer.md",
		"---\nname: reviewer\ndescription: Review changes.\nrequires:\n  - files-read\n---\nReview.\n",
		".agents/skills/tidy/SKILL.md", "---\nname: tidy\ndescription: Tidy files.\n---\nTidy.\n")
}

func harnessValidateCases() []goldenScenario {
	const line = "harness adapters validate"
	current := harnessScenario("current", line)
	current.after = [][]string{{"harness", "adapters", "generate"}}
	return []goldenScenario{current, harnessScenario("missing", line), undeclared(line)}
}

func harnessGenerateCases() []goldenScenario {
	const line = "harness adapters generate"
	return []goldenScenario{
		harnessScenario("first generation", line),
		repository("no canonical source", line, goldenHarness),
		harnessScenario("local only without local policy", line+" --local"),
		undeclared(line),
	}
}

const goldenEnvironment = `environment:
  examples:
    - source: config/app.example
      target: config/app.settings
  contracts:
    - path: config/app.example
      keys: [SERVICE_NAME]
  detectors:
    - language: go
      paths: [main.go]
  staged:
    forbidden: ["secret.txt"]
`

// environmentScenario runs line in a Git repository holding the declared
// environment sources.
func environmentScenario(name, line string, files ...string) goldenScenario {
	held := slices.Concat([]string{
		".gitignore", "config/app.settings\nbackup/\n",
		"config/app.example", "SERVICE_NAME=example\n",
		"main.go", "package main\n\nimport \"os\"\n\nfunc main() { _ = os.Getenv(\"SERVICE_NAME\") }\n",
	}, files)
	scenario := repository(name, line, goldenEnvironment, held...)
	scenario.git = true
	return scenario
}

func environmentValidateCases() []goldenScenario {
	const line = "env validate"
	return []goldenScenario{
		environmentScenario("clean", line),
		environmentScenario("findings", line, "secret.txt", "x\n",
			"main.go", "package main\n\nimport \"os\"\n\nfunc main() { _ = os.Getenv(\"OTHER_NAME\") }\n"),
		undeclared(line),
	}
}

func environmentInitCases() []goldenScenario {
	const line = "env init"
	return []goldenScenario{
		environmentScenario("plan", line),
		environmentScenario("apply", line+" --apply"),
		environmentScenario("target exists", line+" --apply", "config/app.settings", "SERVICE_NAME=kept\n"),
		undeclared(line),
	}
}

func environmentBackupCases() []goldenScenario {
	const line = "env backup --dir backup"
	return []goldenScenario{
		environmentScenario("copies", line, "config/app.settings", "SERVICE_NAME=kept\n"),
		environmentScenario("no target", line),
		environmentScenario("no destination", "env backup", "config/app.settings", "SERVICE_NAME=kept\n"),
		undeclared(line),
	}
}

func environmentRestoreCases() []goldenScenario {
	const (
		line   = "env restore --dir backup"
		copied = "backup/config/app.settings"
		held   = "config/app.settings"
		value  = "SERVICE_NAME=kept\n"
	)
	return []goldenScenario{
		environmentScenario("restores", line, copied, value),
		environmentScenario("target exists", line, copied, value, held, value),
		environmentScenario("forced", line+" --force", copied, value, held, "SERVICE_NAME=other\n"),
		environmentScenario("no backup", line),
		undeclared(line),
	}
}

const goldenVault = `environment:
  vault:
    provider: bitwarden
    server: https://vault.example.com
    prefix: example/fixture
    environments: [local]
    patterns: ["config/*.env"]
    entries:
      - path: config/app.env
        class: vault
        form: env
        app: web
        env: local
        mode: "0600"
        keys: [ALPHA_KEY]
`

// goldenSeededVault is an unlocked vault holding the fixture item with value.
func goldenSeededVault(value string) *fakebw.Vault {
	vault := &fakebw.Vault{Status: "unlocked", ServerURL: "https://vault.example.com", Blobs: map[string][]byte{}}
	if value != "" {
		vault.Create(fakebw.Item{
			Name: "example/fixture/web/local/alpha-key", Type: 1, Login: &fakebw.Login{Password: &value},
		})
	}
	return vault
}

// vaultScenario runs line against a fake vault, with an open session, in a
// Git repository that ignores the entry's local file.
func vaultScenario(name, line string, vault *fakebw.Vault, files ...string) goldenScenario {
	scenario := repository(name, line, goldenVault, append([]string{".gitignore", "config/app.env\n"}, files...)...)
	scenario.git, scenario.vault = true, vault
	scenario.env = []string{"BW_SESSION=fixture-session"}
	return scenario
}

// localValue is the entry's local file holding value, with the declared mode.
func localValue(scenario goldenScenario, value string) goldenScenario {
	scenario.private = map[string]string{"config/app.env": "ALPHA_KEY=" + value + "\n"}
	return scenario
}

// lockedScenario runs line with no vault session.
func lockedScenario(line string) goldenScenario {
	scenario := vaultScenario("no session", line, goldenSeededVault("held"))
	scenario.env = nil
	return scenario
}

func environmentPullCases() []goldenScenario {
	const line = "env pull"
	pulled := vaultScenario("identical", line, goldenSeededVault("held"))
	pulled.after = [][]string{{"env", "pull"}}
	return []goldenScenario{
		vaultScenario("writes", line, goldenSeededVault("held")),
		pulled,
		vaultScenario("absent item", line, goldenSeededVault("")),
		localValue(vaultScenario("local file differs", line, goldenSeededVault("held")), "other"),
		vaultScenario("unknown entry", line+" --entry nothing", goldenSeededVault("held")),
		lockedScenario(line),
		undeclared(line),
	}
}

func environmentPushCases() []goldenScenario {
	const line = "env push"
	return []goldenScenario{
		localValue(vaultScenario("creates", line, goldenSeededVault("")), "new"),
		localValue(vaultScenario("differs", line, goldenSeededVault("held")), "new"),
		localValue(vaultScenario("overwrites", line+" --overwrite", goldenSeededVault("held")), "new"),
		vaultScenario("no local file", line, goldenSeededVault("")),
		lockedScenario(line),
		undeclared(line),
	}
}

func environmentDiffCases() []goldenScenario {
	const line = "env diff"
	return []goldenScenario{
		localValue(vaultScenario("same", line, goldenSeededVault("held")), "held"),
		localValue(vaultScenario("differs", line, goldenSeededVault("held")), "new"),
		localValue(vaultScenario("absent item", line, goldenSeededVault("")), "held"),
		vaultScenario("open mode", line, goldenSeededVault("held"), "config/app.env", "ALPHA_KEY=held\n"),
		lockedScenario(line),
		undeclared(line),
	}
}

// goldenTools declares one required tool with a provision vector for both
// release platforms, whose installer is installer.
func goldenTools(version, installer string) string {
	return "toolchains:\n  entries:\n    - id: formatter\n      executable: golden-formatter\n" +
		"      probe: [--version]\n      parser: first-token\n      version: " + version + "\n      required: true\n" +
		"      provision:\n        - { platform: linux, executable: " + installer + " }\n" +
		"        - { platform: macos, executable: " + installer + " }\n"
}

// toolScenario runs line with the fixture tools on PATH.
func toolScenario(name, line, body string) goldenScenario {
	scenario := repository(name, line, body)
	scenario.tools = map[string]string{
		"golden-formatter": "#!/bin/sh\necho 1.2.3\n",
		"golden-install":   "#!/bin/sh\nexit 0\n",
		"golden-refuse":    "#!/bin/sh\nexit 1\n",
	}
	return scenario
}

func toolchainValidateCases() []goldenScenario {
	const line = "toolchain validate"
	return []goldenScenario{
		toolScenario("satisfied", line, goldenTools("1.2.3", "golden-install")),
		toolScenario("wrong version", line, goldenTools("9.9.9", "golden-install")),
		repository("tool absent", line, goldenTools("1.2.3", "golden-install")),
		undeclared(line),
	}
}

func toolchainProvisionCases() []goldenScenario {
	const line = "toolchain provision"
	return []goldenScenario{
		toolScenario("plan", line, goldenTools("9.9.9", "golden-install")),
		toolScenario("apply", line+" --apply", goldenTools("9.9.9", "golden-install")),
		toolScenario("installer fails", line+" --apply", goldenTools("9.9.9", "golden-refuse")),
		toolScenario("installer absent", line+" --apply", goldenTools("9.9.9", "golden-absent-tool")),
		undeclared(line),
	}
}

func frontmatterCases() []goldenScenario {
	const (
		line = "md frontmatter validate"
		body = "policies:\n  markdown:\n    frontmatter:\n      surfaces:\n" +
			"        - { glob: \"**/*.md\", require: [title], forbid: [updated] }\n"
	)
	return []goldenScenario{
		repository("clean", line, body, "one.md", "---\ntitle: One\n---\n"),
		repository("findings", line, body, "one.md", "---\nupdated: today\n---\n"),
		undeclared(line),
	}
}

func headingCases() []goldenScenario {
	const (
		line = "md heading-hierarchy validate"
		body = "policies:\n  markdown:\n    heading-hierarchy:\n      surfaces:\n        - glob: \"**/*.md\"\n" +
			"      single-h1: true\n      max-level-jump: 1\n"
	)
	return []goldenScenario{
		repository("clean", line, body, "one.md", "# One\n\n## Two\n"),
		repository("findings", line, body, "one.md", "# One\n\n### Three\n\n# Again\n"),
		undeclared(line),
	}
}

func metadataCases() []goldenScenario {
	const (
		line = "metadata validate"
		body = "policies:\n  markdown:\n    metadata:\n      surfaces:\n        - glob: \"agents/*.md\"\n          schema: agent\n"
		good = "---\nname: example\ndescription: A complete portable agent description that is long enough.\n" +
			"when_to_use: >-\n  Use this agent when its declared task is the current task.\ntier: execution\n" +
			"capabilities:\n  - repository-read\n---\n"
	)
	return []goldenScenario{
		repository("clean", line, body, "agents/example.md", good),
		repository("findings", line, body, "agents/other.md", "---\nname: example\n---\n"),
		undeclared(line),
	}
}

func internalLinkCases() []goldenScenario {
	const (
		line = "md internal-link validate"
		body = "policies:\n  markdown:\n    internal-link: {}\n"
	)
	return []goldenScenario{
		repository("clean", line, body, "one.md", "[two](two.md)\n", "two.md", "# Two\n"),
		repository("findings", line, body, "one.md", "[gone](gone.md) [out](../out.md) [part](two.md#none)\n", "two.md", "# Two\n"),
		undeclared(line),
	}
}

const goldenMermaid = `policies:
  markdown:
    mermaid:
      node-label-graphemes: 8
      edge-label-graphemes: 8
      fill-colors: ["#0173B2"]
      edge-colors: ["#000000"]
      text-colors: ["#FFFFFF"]
`

const (
	goldenDiagram     = "```mermaid\nflowchart TD\n  A[Short] --> B[Also]\n```\n"
	goldenLongDiagram = "```mermaid\nflowchart TD\n  A[A label far too long] --> B[Also]\n  style A fill:#FF0000\n```\n"
)

func mermaidCases() []goldenScenario {
	const line = "md mermaid validate"
	piped := repository("standard input", line+" --file -", goldenMermaid)
	piped.stdin = goldenLongDiagram
	return []goldenScenario{
		repository("clean", line, goldenMermaid, "one.md", goldenDiagram),
		repository("findings", line, goldenMermaid, "one.md", goldenLongDiagram),
		repository("one file", line+" --file one.md", goldenMermaid, "one.md", goldenDiagram, "two.md", goldenLongDiagram),
		repository("absent file", line+" --file gone.md", goldenMermaid),
		piped,
		undeclared(line),
	}
}

func namingCases() []goldenScenario {
	const (
		line = "md naming validate"
		body = "policies:\n  markdown:\n    naming:\n      surfaces:\n        - { glob: \"**/*.md\", style: kebab-case }\n" +
			"      exempt: [\"**/README.md\"]\n"
	)
	return []goldenScenario{
		repository("clean", line, body, "good-name.md", "x\n"),
		repository("findings", line, body, "Bad_Name.md", "x\n"),
		undeclared(line),
	}
}

func readmeIndexCases() []goldenScenario {
	const (
		line = "md readme-index validate"
		body = "policies:\n  markdown:\n    readme-index:\n      trees:\n" +
			"        - { path: docs, require-direct-children: every-directory }\n"
	)
	return []goldenScenario{
		repository("indexed", line, body, "docs/README.md", "[one](one.md)\n", "docs/one.md", "x\n"),
		repository("findings", line, body, "docs/README.md", "[gone](gone.md)\n", "docs/one.md", "x\n", "docs/part/two.md", "x\n"),
		undeclared(line),
	}
}

func emojiCases() []goldenScenario {
	const (
		line = "convention emoji validate"
		body = "policies:\n  conventions:\n    emoji:\n      prohibited:\n        - glob: \"**/*.json\"\n"
	)
	return []goldenScenario{
		repository("clean", line, body, "config/a.json", "{}\n"),
		repository("findings", line, body, "config/a.json", "{\"mark\": \"\U0001F98F\"}\n"),
		undeclared(line),
	}
}

func licenseCases() []goldenScenario {
	const (
		line = "convention license validate"
		body = "policies:\n  conventions:\n    license:\n      paths:\n        - path: LICENSE\n" +
			"          identifiers: [MIT]\n"
	)
	return []goldenScenario{
		repository("clean", line, body, "LICENSE", "MIT\n"),
		repository("missing identifier", line, body, "LICENSE", "Other terms.\n"),
		repository("missing and drifted", line, body+"        - path: COPYING\n          sha256: "+
			strings.Repeat("a", 64)+"\n", "COPYING", "text\n"),
		undeclared(line),
	}
}

func versionCases() []goldenScenario {
	return []goldenScenario{repository("identity", "version", "")}
}

// helpCases asks for help at the root, at every group, and at every leaf, in
// each spelling the command line accepts.
func helpCases() []goldenScenario {
	lines := []string{"--help", "-h", "help", "--help --output json"}
	seen := map[string]bool{}
	for _, leaf := range goldenLeaves() {
		words := strings.Fields(leaf)
		for depth := 1; depth <= len(words); depth++ {
			path := strings.Join(words[:depth], " ")
			if !seen[path] {
				seen[path] = true
				lines = append(lines, path+" --help")
			}
		}
	}
	lines = append(lines, "help gate run", "gate -h", "--version --help")
	scenarios := make([]goldenScenario, 0, len(lines))
	for _, line := range lines {
		scenarios = append(scenarios, goldenScenario{name: line, args: strings.Fields(line)})
	}
	return scenarios
}

// refusalCases are the invocations the command line itself refuses, and the
// other spellings of the version.
func refusalCases() []goldenScenario {
	lines := []string{
		"", "--output json", "--json", "nothing", "nothing --output json", "gate nothing", "gate nothing --output json",
		"help nothing", "nothing --help --output json", "--nothing", "--output json --nothing", "--nothing --json",
		"gate list --apply", "gate list --apply --output json", "md naming validate --file one.md",
		"env pull --overwrite", "version --force", "gate list --json", "gate list --output yaml",
		"gate list --output", "gate list --root", "version --output yaml --json", "version --json --output text",
		"md mermaid validate --file ../out.md", "md mermaid validate --file /one.md --output json",
		"governance directory-map validate --directory ../out", "env pull --entry ../out",
		"gate run --surface manual --base aaaaaaa", "env validate --root nowhere",
		"env validate --root nowhere --output json", "--version", "-V", "--version --output json",
		"version --json", "--quiet --verbose --no-color version", "-- version",
	}
	scenarios := make([]goldenScenario, 0, len(lines)+2)
	for _, line := range lines {
		scenarios = append(scenarios, repository(line, line, ""))
	}
	rooted := repository("another root", "repo-config validate --root inner", "",
		"inner/repo-config.yml", "schema: rhino/repo-config/v2\n")
	empty := goldenScenario{name: "empty argument", args: []string{""}}
	return append(scenarios, rooted, empty)
}
