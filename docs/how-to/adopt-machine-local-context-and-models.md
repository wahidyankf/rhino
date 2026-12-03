# How to adopt machine-local context and models

Keep each person's models and agent context on their own machine, while the repository keeps the canonical agents and
the rules. This guide moves a repository that tracks its generated agent adapters.

`harness.machine-local` makes every profile's agent-adapter family machine-local, with its `catalog.json` and
`provenance.json`. Instruction adapters and skill adapters stay committed. The exact rules are in the
[configuration reference](../reference/v0-4-configuration.md#machine-local-adapters).

## 1. Declare the switch and the profiles

Add `machine-local` under `harness`. A harness whose model each person chooses needs `tier-fields`. It may keep
committed tiers, which the local file overrides, or declare none. All profile identifiers, paths, field names, tier
names, agent names, and model names in the examples on this page are illustrative. Replace them with your own.

```yaml
harness:
  machine-local: {file: repo-config.local.yml, example: repo-config.local.example.yml}
  canonical:
    agents:
      name: name
      description: description
      tier: tier
      grants: capabilities
      denials: denies
      constraints: constraints
    skills: {name: name, description: description}
  requirements:
    grants: [network]
  profiles:
    - id: claude
      supports: {grants: [network]}
      instruction-adapter: {path: CLAUDE.md, route: "@{path}"}
      skill-adapter:
        path: ".claude/skills/{name}/SKILL.md"
        format: front-matter
        route-field: body
        route: "Read {path} completely and follow it."
        identity: {name: name, description: description}
      agent-adapter:
        path: ".claude/agents/{name}.md"
        format: front-matter
        route-field: body
        route: "Read {path} completely and follow it."
        identity: {name: name, description: description}
        tier-fields: {model: model, effort: effort}
        effort-values: [low, medium, high]
      tiers:
        fast: {model: example-small, effort: low}
        plan: {model: example-large, effort: high}
    - id: opencode
      supports: {grants: [network]}
      agent-adapter:
        path: ".opencode/agents/{name}.md"
        format: front-matter
        route-field: body
        route: "Read {path} completely and follow it."
        identity: {description: description}
        fixed: {mode: subagent}
        tier-fields: {model: model}
    - id: commandcode
      supports: {grants: [network]}
      agent-adapter:
        path: ".commandcode/agents/{name}.md"
        format: front-matter
        route-field: body
        route: "Read {path} completely and follow it."
        identity: {name: name, description: description}
        tier-fields: {model: model, effort: reasoningEffort}
        effort-values: [low, medium, high, xhigh, max]
    - id: pi
      unsupported: {grants: [network]}
      agent-adapter:
        path: ".pi/agents/{name}.md"
        format: front-matter
        route-field: body
        route: "Read {path} completely and follow it."
        identity: {name: name, description: description}
        tier-fields: {model: model, effort-suffix: ":"}
        effort-values: ["off", minimal, low, medium, high, xhigh, max]
```

- `opencode` has no effort field. Write a variant as part of the model.
- `commandcode` writes the effort to `reasoningEffort`.
- `pi` writes one field, `model:effort`, through `effort-suffix`. It declares the `network` grant unsupported, so an
  agent that needs it is not rendered for `pi`, and each run says so.

To use machine-local context too, add the `context` group:

```yaml
context:
  file: agent-context.local.yml
  example: agent-context.local.example.yml
```

## 2. Write the tracked examples

Commit `repo-config.local.example.yml`. It may name models for any profile with `tier-fields`; every tier, profile,
agent, and effort in it must exist, or validation reports `invalid-example`.

```yaml
agent_tiers:
  fast:
    opencode: {model: "example-provider/example-model#high"}
    commandcode: {model: example-provider/example-model, effort: low}
    pi: {model: example-provider/example-model, effort: "off"}
agents:
  researcher:
    tier: fast
    opencode: {model: example-provider/example-model}
```

For context, commit `agent-context.local.example.yml` in the shape of
[the schema example](../../schemas/repo-config/agent-context.local.example.yml), with made-up values.

Each person copies an example to the local name and edits it. A person who writes no local file gets the committed
values.

## 3. Ignore the machine-local paths

Add the local files and every agent-adapter family to `.gitignore`:

```text
repo-config.local.yml
agent-context.local.yml
.claude/agents/
.opencode/agents/
.commandcode/agents/
.pi/agents/
```

A profile that writes one file per agent inside the canonical tree, such as `.agents/agents/{name}/AGENT.md`, needs
these three entries instead of a folder. Do not ignore `.agents/agents/` itself, which holds the canonical sources.

```text
.agents/agents/*/AGENT.md
.agents/agents/catalog.json
.agents/agents/provenance.json
```

## 4. Guard the index

An ignore entry does not stop `git add --force`. Add the same paths to `environment.staged.forbidden`, and run
`rhino env validate` where your gates check staged files:

```yaml
environment:
  staged:
    forbidden:
      - ".env*"
      - "repo-config.local.yml"
      - "agent-context.local.yml"
      - ".claude/agents/**"
      - ".opencode/agents/**"
      - ".commandcode/agents/**"
      - ".pi/agents/**"
    allowed: [".env.example"]
```

`env validate` judges only the paths that the index adds or changes against `HEAD`. A pull-request checkout stages
nothing, so this command alone does not refuse a path that is already committed there. `harness adapters validate` also
reports a tracked adapter or local file in CI.

## 5. Untrack the adapters

Remove the families from the index and keep your copies, then commit this together with the configuration, the examples,
and the ignore entries. For families that own a folder:

```sh
git rm -r --cached --ignore-unmatch .claude/agents .opencode/agents .commandcode/agents .pi/agents
```

For a family that writes one file per agent inside the canonical tree, name its files instead, and never the whole
folder. The quotes make Git, not your shell, expand the pattern:

```sh
git rm --cached --ignore-unmatch '.agents/agents/*/AGENT.md' .agents/agents/catalog.json .agents/agents/provenance.json
```

A staged deletion is not a `staged-environment-file` finding. Another checkout that takes this commit loses its tracked
copies, so it generates them again with the next step.

## 6. Generate on each machine and from hooks

Run once after cloning:

```sh
rhino harness adapters generate
```

In hooks that run after the checked-out sources change, such as `post-checkout` and `post-merge`, pass `--local`:

```sh
rhino harness adapters generate --local
```

`--local` writes only the machine-local families. Before it writes, it asks Git about every file it would write or
remove. When Git tracks one, for example before you run step 5, after a merge that adds an adapter again, or after
`git add --force`, the run exits `2`, writes nothing, and names the files. Untrack them with `git rm --cached` and run
it again. It still starts a declared `model-resolve` command for a tier that your local file does not override.

A linked worktree without its own `repo-config.local.yml` uses the primary checkout's file, so one file serves every
worktree. RHINO refuses that file, and exits `2`, when another user owns it or when its group or others can write it. A
`umask` of `002` creates group-writable files, so run this once in the primary checkout:

```sh
chmod go-w repo-config.local.yml agent-context.local.yml
```

### What generation leaves alone

- **Your own file at an adapter's path.** Generation changes an existing machine-local file only when an earlier
  generation recorded it in `catalog.json`. When any other file there differs from the adapter, the run exits `2`,
  writes nothing, and names the file, from a hook too, so your adapters stay as they were until you move or delete it. A
  file that already holds exactly the adapter's bytes is taken over as one. The adapters you generated before this guide
  are recorded, so keep their `catalog.json`.
- **Your other files.** Generation removes an adapter only when the family's previous `catalog.json` lists its agent. It
  never replaces an agent folder: any other file there stays, and each run names it in a note. Keep such a file
  untracked, or move it out, because validation reports a tracked one as `tracked-adapter`.
- **Letter case.** RHINO compares these paths without letter case, on every disk, because the usual macOS disk holds
  `Builder.md` and `builder.md` as one file. A file of yours that differs from an adapter only in letter case therefore
  blocks that adapter. A folder that already existed in another case is used as it is.
- **Committed skill folders.** These are not machine-local. A skill folder is still replaced as a whole when one of its
  files changes, so keep nothing of your own in it.
- **Orphan adapters.** When a `catalog.json` is lost or unreadable, or you change a family's `path` pattern or remove a
  profile, RHINO no longer knows which earlier files it wrote, so they stay, and a harness may still load them. An
  adapter that now needs a change then stops the run, as your own file does. Delete the leftovers yourself. The notes
  name only the files still inside a folder that a family owns. Nothing names the leftovers of a removed profile, of a
  folder you moved away from, or of a one-file-per-agent family.
- **Dispatch lists.** An agent that a profile does not render is left out of that profile's dispatch lists, and a note
  names it. A list that loses every name is treated as no dispatch.

## 7. Validate in CI

```sh
rhino harness adapters validate
```

It needs a Git checkout and no local file. It compares the committed families, checks the tracked examples, and reports
`tracked-adapter` and `tracked-local-file`. It does not report a missing or stale machine-local adapter.

## Check the result

Open one generated adapter per harness and confirm that the harness accepts its model string. RHINO writes the text you
give it as a YAML scalar; it does not know which model names or variants a harness understands.

## Related

- [Configuration reference](../reference/v0-4-configuration.md#machine-local-adapters)
- [Findings](../reference/findings.md#harness-adapters)
- [How to wire RHINO into your gates](./wire-rhino-into-your-gates.md)
