# Why RHINO holds no defaults

RHINO ships no default for any value it enforces. Not a word limit, not a palette, not a label length, not a path. A
repository that declares nothing gets a configuration error and exit `2`.

This is the single decision the rest of the tool follows from, and it is worth explaining, because "sensible defaults"
is normally a virtue.

## Where the rule came from

RHINO's validators were extracted from a working tool inside one repository. That tool knew things: which directories
held governance documents, how long an instruction file was allowed to be, which harness directories to reconcile. It
knew them because they were true of the repository it lived in.

Every one of those facts was invisible until a second repository tried to use it. Then each one became a wrong answer
delivered confidently. A default is not neutral — it is one repository's policy, applied to a repository that never
agreed to it, in a tool whose entire job is to report policy violations.

The failure mode is specific and bad: a repository adopts the tool, the tool finds nothing, and everyone concludes the
repository is clean. It was never checked, because the surface the default named does not exist there.

## What the rule buys

**A finding always means the repository broke a rule it wrote down.** There is no third category of "RHINO thinks you
should". Exit `1` is never a matter of taste, which is what makes it safe to put in front of a push. `gate run` also
exits `1` when a declared gate child fails. That is a declared command failing, not a rule RHINO judged. A vault finding
from `env pull`, `env push`, or `env diff` is the second case where a `1` does not come from a validator. It still
breaches a declared rule: the manifest declares each entry, so an item or local file that disagrees with its entry
breaks that declaration.

**Configuration is the specification.** `repo-config.yml` is the whole policy in one readable file. A maintainer asking
"what does this repository enforce?" reads it, rather than reading the tool's source and subtracting the overrides.

**Adding a fourth repository is configuration, not code.** Adapter generation names no harness. `harness` declares a
nonempty list of opaque profiles, and each profile's paths, format, and fields come from the configuration. A repository
with no coding harness omits the group.

## What the rule costs

Adoption is slower. There is no `rhino init` that guesses. The first run in a repository without `repo-config.yml` is a
configuration error rather than a result, and so is a run of any validator whose policy is not declared. That is the
intended trade: the alternative is a first run that passes for reasons nobody chose.

The configuration also has to name every value it enforces. Only `schema` is required, and every group is optional, but
an omitted group is never a quiet pass: the leaf that needs it exits `2` and names the missing policy. The difference
between _this repository declares no Mermaid policy_ and _I forgot to configure Mermaid_ stays visible, because neither
is ever reported as clean. An empty group is different: it is a declaration. `gates: {}` says this repository runs no
gate, so `gate run` exits `0` (JSON reports `"result":"clean"`; text prints nothing); leaving `gates` out says nothing,
so every `gate` leaf exits `2`.

## Where the rule bends, and where it does not

It bends for **optional structure**: a profile's `instruction-adapter`, `skill-adapter`, and `agent-adapter` may each be
absent, because a harness may genuinely have no file that merely imports the instruction, or no adapter of that kind to
generate. Absent means "there is nothing to generate", and every other rule still applies in full.

It does not bend for **values**. There is no fallback limit, no built-in palette, no assumed directory. The fixed names
inside RHINO — `README.md` for the file a directory map lives in, and the canonical sources adapter generation reads,
`AGENTS.md`, `.agents/agents/*.md`, and `.agents/skills/*/SKILL.md` — are the tool's own behaviour, the input its
generator is defined over, not a consumer's layout. The agents tree lives at `.agents/agents/` unless `harness` names
another root; the [configuration reference](../reference/v0-4-configuration.md#canonical-agents-root) states the rule.

The quality-gate check holds the same kind of fixed behaviour. Its file names — `<family>-quality-gate.md`,
`<family>-propagation.md`, `<family>-checker.md`, `<family>-fixer.md`, `NNN-*.md` modules, and a `README.md` index — and
its ceiling of three cycles belong to the bounded gate contract it checks, not to any one repository. That ceiling is a
bound rather than a default: a repository still declares where its gates live, which families it holds, and the headings
and verdicts they carry, and declaring nothing still exits `2`.

The vault commands keep one fixed fallback of this kind. A file `env pull` writes takes mode `0600`, owner read and
write only, when its entry declares no `mode`. It is a safe fallback for a secret file on every machine, not a
repository policy, and a repository declares any other octal mode it needs. The vault commands use it when an entry
declares none, and this paragraph records it so the exception stays visible.

## The test that keeps it honest

RHINO validates RHINO. Its own `repo-config.yml` is the second repository this schema ever described, and writing it
immediately found a rule the schema had inherited without noticing: `required-mcp` was mandatory even for a repository
with no harnesses to reconcile it against, so RHINO could not describe itself.

Pointing it at a third repository found the same rule leaking the other way. A repository with three harnesses and no
capability server at all still could not be described, because a non-empty roster forced `required-mcp` — a claim about
how one repository is arranged, wearing the clothes of a schema rule.

RHINO has since become that third shape itself. Its configuration declares six profiles — `claude`, `codex`, `opencode`,
`commandcode`, `muse`, and `pi` — over its canonical skills and agents, and no capability server at all. Only `claude`
declares a skill adapter and an instruction adapter; the other five declare agent adapters alone. Agent adapters are
[machine-local](../how-to/adopt-machine-local-context-and-models.md), generated on each machine. The committed Command
Code profile pins no model or effort. Native runtime discovery and enforcement remain unverified. Its two coordinating
roles, `swe-orchestrator` and `plan-leg-executor`, run from their complete canonical definitions in the main session;
native leaves cannot dispatch nested agents. Every one of those is a shape the schema had to permit without preferring.

That is the value of the rule stated as a practice. A tool that holds no defaults will still smuggle assumptions in
through required keys, and the only way to find them is to point it at a repository that is not the one it grew up in.

## Related

- [Configuration](../reference/configuration.md)
- [Why RHINO exists](./why-rhino-exists.md)
- [What a finding means](./what-a-finding-means.md)
