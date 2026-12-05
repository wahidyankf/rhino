# Native Profiles

This module holds native discovery and enforcement details under the
[Coding-Harness Contract](../coding-harness-contract.md).

## Machine-Local Agent Adapters

`harness.machine-local` makes every profile's agent-adapter family, with its catalog and provenance, machine-local.
Agent adapters are generated on each machine and never committed. Skill adapters and `CLAUDE.md` stay committed. The
committed profiles and tiers are the defaults; a person overrides model and effort per profile in the ignored
`repo-config.local.yml`, whose shape [the example](../../../repo-config.local.example.yml) shows. Generate after cloning
and after canonical agents change:

```sh
./hippo run --class ephemeral --resource-tier standard --disk-path . -- go run ./cmd/rhino harness adapters generate
```

The first pull past the commit that untracked the adapters deletes them from that clone; without hooks, generate after
it. [Adapter generation hooks](002-adapter-generation-hooks.md) states when generation runs unasked. Gated:
`harness-adapters` reports a tracked adapter or local file, and `staged-environment` refuses one in the index.

## Codex

Codex reads `AGENTS.md` and `.agents/skills/` natively. Its project subagents are standalone TOML files under
`.codex/agents/`, with `name`, `description`, and `developer_instructions`; the generated TOML adapter carries those
fields and routes its instruction field to the complete canonical agent.

That documented adapter schema has no agent-scoped native permission or denial field. Codex therefore receives the full
canonical boundary through `developer_instructions`, but this repository makes no claim that Codex itself hard-enforces
a capability denial. Such a denial is not listed as a native Codex profile requirement. Claude and OpenCode continue to
project every denial their documented formats express.

## Muse

Muse discovers project subagents only as `.agents/agents/<id>/AGENT.md`; `.muse/agents/` in either flat or directory
form is not a discovery root. The generated adapter carries the `muse` profile's tier mapping (model and effort)
rendered from the canonical `tier`, and routes its body to the canonical agent. No other harness in this contract reads
that tree, and no other harness's model names appear in it.

## Skill Discovery

Muse, Codex, OpenCode, and Command Code read canonical skill bundles under `.agents/skills/` directly. Claude Code does
not read them; it reads only its generated `.claude/skills/` routes, which is why only the `claude` profile declares a
skill adapter.

## Command Code

Command Code discovers root `AGENTS.md` and canonical `.agents/skills/` natively. Add no instruction shim or skill copy.
Generate only `.commandcode/agents/` native leaf adapters, with every documented grant and denial.

Roles declaring `subagent` or nonempty `dispatches`, here [SWE Orchestrator](../../../agents/swe-orchestrator.md) and
[Plan Leg Executor](../../../agents/plan-leg-executor.md), are read completely and coordinated in the main session under
their canonical dispatch allowlist. Native leaves cannot dispatch: deny `agent` and `agent_output`. The explicit
selection must equal every canonical leaf, excluding exactly those main-session roles; update it with canonical agent
changes in the same commit and audit coverage after regeneration. Semantic main-session compliance remains unenforced by
decision, with review and the session report carrying it.

Omit tier mappings and model, featureModels, effort, and reasoningEffort pins from this committed profile, its default
adapters, settings, global sources, and smoke commands. The active session supplies the model; omitted reasoning fields
use the harness default. The one exception is a person's own `repo-config.local.yml`, which may bind a model and
reasoning effort into that machine's ignored adapters. Existing harness mappings remain governed by their own profiles.

Keep `.commandcode/settings.local.json` and the complete `.commandcode/taste/` tree local and ignored. Preserve their
contents and active taste learning. Generator ownership is only `.commandcode/agents/`, never local state or settings.

## Pi

Pi reads `AGENTS.md` and `.agents/skills/` natively, and loads `.pi/extensions/` only in a project the user trusts. It
loads project extensions only from the `.pi/` of the directory it starts in, never from a parent, so a Pi session
started in a subdirectory has no policy guard and no adapter generation: start Pi at the checkout root. Pi ships no
native subagent tool; the `.pi/agents/<name>.md` adapters serve a subagent extension that the user installs and tells to
read project agents, so this repository claims no native discovery for them. Pi has no native web tool, so the profile
declares the `network` grant unsupported: an agent that needs it is not rendered for Pi, and each run says so. The
adapter schema carries no tool restriction, so the canonical boundary reaches Pi through the routed definition only. The
committed profile pins no model; a local binding writes `model:effort`.

[`agent-policy.js`](../../../.pi/extensions/agent-policy.js) checks every model tool call against the repository policy
endpoint, which refuses protected paths and unguarded compute, and refuses the call when the endpoint cannot answer.
Gated: `harness-adapters` runs [its test](../../../scripts/pi-agent-policy.test.sh). Commands the user types with `!`
are not model tool calls and are not checked.

Before it asks the endpoint, the extension itself refuses two kinds of call:

- A `grep` call with an including glob. `grep` runs only when `glob` is absent, empty, or starts with `!`, which only
  excludes. Narrow a search with `path` instead.
- A call to a Pi built-in tool that carries an argument the tool does not declare, so the policy judges the same call
  that Pi runs. Tools that other extensions add are not checked this way.

The precondition of this extension is that Git ignores every path the policy protects, in any letter case, except the
templates the policy allows, and that no nested ignore file re-includes one. The test judges the repository's own policy
patterns against its own `.gitignore`, and runs a search with the installed `rg`, or says that it skipped the search
because `rg` is absent. Protection by ignore rules applies only inside a Git checkout.
