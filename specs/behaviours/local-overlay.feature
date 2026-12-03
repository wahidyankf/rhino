Feature: Machine-local harness adapters

  A repository that declares the harness `machine-local` group keeps every agent adapter family on each machine. `harness adapters
  generate` applies the declared local override file, and `harness adapters validate` checks only what is committed,
  without reading that file. A refused local file names its key, never a value.

  Background:
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      harness:
        machine-local: {file: repo-config.local.yml, example: repo-config.local.example.yml}
        canonical:
          agents: {name: name, description: description, tier: tier, grants: capabilities, denials: denies, constraints: constraints}
          skills: {name: name, description: description}
        requirements:
          grants: [network]
        profiles:
          - id: alpha
            supports: {grants: [network]}
            instruction-adapter: {path: CLAUDE.md, route: "@{path}"}
            agent-adapter: {path: ".alpha/agents/{name}.md", format: front-matter, route-field: body, route: "Read {path} completely.", identity: {name: name}, tier-fields: {model: model, effort: effort}, effort-values: [low, medium, high]}
            skill-adapter: {path: ".alpha/skills/{name}/SKILL.md", format: front-matter, route-field: body, route: "Read {path} completely.", identity: {name: name}}
            tiers: {fast: {model: committed-fast, effort: low}, plan: {model: committed-plan, effort: high}}
          - id: open
            supports: {grants: [network]}
            agent-adapter: {path: ".open/agents/{name}.md", format: front-matter, route-field: body, route: "Read {path} completely.", identity: {name: name}, tier-fields: {model: model}, absent: [model]}
          - id: suffix
            unsupported: {grants: [network]}
            agent-adapter: {path: ".suffix/agents/{name}.md", format: front-matter, route-field: body, route: "Read {path} completely.", identity: {name: name}, tier-fields: {model: model, effort-suffix: ":"}, effort-values: ["off", low, high]}
      """
    And the repository contains:
      | path                            | content                                                                                                    |
      | AGENTS.md                       | Canonical instruction                                                                                      |
      | .agents/agents/builder.md       | ---\nname: builder\ndescription: Build changes\ntier: fast\n---\nCanonical agent                            |
      | .agents/agents/researcher.md    | ---\nname: researcher\ndescription: Find facts\ntier: plan\ncapabilities:\n  - network\n---\nCanonical agent |
      | .agents/skills/review/SKILL.md  | ---\nname: review\ndescription: Review skill\n---\nCanonical skill                                          |
      | .gitignore                      | .alpha/agents/\n.open/agents/\n.suffix/agents/\nrepo-config.local.yml\nagent-context.local.yml\n              |
      | repo-config.local.example.yml   | agent_tiers:\n  fast:\n    open: {model: "example-provider/example-model#high"}\n                           |

  Scenario: With no local file, generation renders the committed values
    When I invoke the CLI with "harness|adapters|generate"
    Then the exit code is 0
    And the generated adapter at ".alpha/agents/builder.md" contains "model: committed-fast"
    And the generated adapter at ".alpha/agents/builder.md" contains "effort: low"
    And the generated adapter at ".open/agents/builder.md" does not contain "model:"
    And the generated adapter at ".suffix/agents/builder.md" does not contain "model:"

  Scenario: A local tier binding replaces the whole committed pair
    Given the repository holds the file "repo-config.local.yml" with this text:
      """
      agent_tiers:
        fast:
          alpha: {model: local-fast}
      """
    When I invoke the CLI with "harness|adapters|generate"
    Then the exit code is 0
    And the generated adapter at ".alpha/agents/builder.md" contains "model: local-fast"
    And the generated adapter at ".alpha/agents/builder.md" does not contain "effort:"
    And the generated adapter at ".alpha/agents/researcher.md" contains "model: committed-plan"

  Scenario: An agent's own binding wins over the local tier and the committed tier
    Given the repository holds the file "repo-config.local.yml" with this text:
      """
      agent_tiers:
        plan:
          alpha: {model: tier-model, effort: low}
      agents:
        researcher:
          alpha: {model: own-model, effort: medium}
        builder:
          tier: plan
      """
    When I invoke the CLI with "harness|adapters|generate"
    Then the exit code is 0
    And the generated adapter at ".alpha/agents/researcher.md" contains "model: own-model"
    And the generated adapter at ".alpha/agents/researcher.md" contains "effort: medium"
    And the generated adapter at ".alpha/agents/builder.md" contains "model: tier-model"

  Scenario: A local tier move takes the committed binding of the new tier
    Given the repository holds the file "repo-config.local.yml" with this text:
      """
      agents:
        builder:
          tier: plan
      """
    When I invoke the CLI with "harness|adapters|generate"
    Then the exit code is 0
    And the generated adapter at ".alpha/agents/builder.md" contains "model: committed-plan"
    And the generated adapter at ".alpha/agents/builder.md" contains "effort: high"

  Scenario: A model holding /, # or : is written as a quoted scalar, and a suffix field joins the effort
    Given the repository holds the file "repo-config.local.yml" with this text:
      """
      agent_tiers:
        fast:
          open: {model: "example-provider/example-model#high"}
          suffix: {model: example-provider/example-model, effort: "off"}
      """
    When I invoke the CLI with "harness|adapters|generate"
    Then the exit code is 0
    And the generated adapter at ".open/agents/builder.md" is exactly:
      """
      ---
      model: "example-provider/example-model#high"
      name: builder
      ---

      Read .agents/agents/builder.md completely.
      """
    And the generated adapter at ".suffix/agents/builder.md" is exactly:
      """
      ---
      model: "example-provider/example-model:off"
      name: builder
      ---

      Read .agents/agents/builder.md completely.
      """

  Scenario: A profile that declares a requirement unsupported does not render the agents that need it
    When I invoke the CLI with "harness|adapters|generate"
    Then the exit code is 0
    And stderr contains "profile `suffix` does not render agent `researcher`: it needs unsupported grant `network`"
    And the generated adapter at ".suffix/agents/builder.md" contains "name: builder"
    And the generated adapter at ".alpha/agents/researcher.md" contains "name: researcher"
    And no generated adapter exists at ".suffix/agents/researcher.md"
    And the generated adapter at ".suffix/agents/catalog.json" does not contain "researcher"

  Scenario: Validation reports the agents a profile does not render
    When I invoke the CLI with "harness|adapters|generate"
    Then the exit code is 0
    Given the repository is committed and freshly cloned
    When I invoke the CLI with "harness|adapters|validate"
    Then the exit code is 0
    And stderr contains "profile `suffix` does not render agent `researcher`: it needs unsupported grant `network`"

  Scenario Outline: A local file the repository cannot honour is refused and writes nothing
    Given the repository holds the file "repo-config.local.yml" with this text:
      """
      <local>
      """
    When I invoke the CLI with "harness|adapters|generate|--output|json"
    Then the exit code is 2
    And stderr contains "rhino.config.unusable"
    And stderr contains "<key>"
    And stderr does not contain "secret-"
    And no generated adapter exists at ".alpha/agents/builder.md"
    And no generated adapter exists at "CLAUDE.md"

    Examples:
      | local                                                                        | key                                 |
      | {checks: secret-value}                                                       | checks                              |
      | {agent_tiers: {gold: {alpha: {model: secret-model}}}}                        | agent_tiers.gold                    |
      | {agent_tiers: {fast: {beta: {model: secret-model}}}}                         | agent_tiers.fast.beta               |
      | {agents: {nobody: {tier: fast}}}                                             | agents.nobody                       |
      | {agents: {builder: {tier: secret-tier}}}                                     | agents.builder.tier                 |
      | {agents: {builder: {alpha: {model: ""}}}}                                    | agents.builder.alpha.model          |
      | {agents: {builder: {alpha: {model: secret-model, effort: secret-effort}}}}   | agents.builder.alpha.effort         |
      | {agents: {builder: {open: {model: secret-model, effort: low}}}}              | agents.builder.open.effort          |
      | {agents: {builder: {alpha: {model: secret-model, speed: secret-speed}}}}     | agents.builder.alpha.speed          |

  Scenario: A local file that is a symbolic link is refused as unsafe
    Given the repository contains a symbolic link at "repo-config.local.yml"
    When I invoke the CLI with "harness|adapters|generate"
    Then the exit code is 2
    And stderr contains "repo-config.local.yml: must be a regular file"
    And no generated adapter exists at ".alpha/agents/builder.md"

  Scenario: A linked worktree with no local file of its own generates from the primary checkout
    Given the repository is a linked worktree of a primary checkout
    And the primary checkout holds the file "repo-config.yml" with this text:
      """
      schema: rhino/repo-config/v2
      """
    And the primary checkout holds the file "repo-config.local.yml" with this text:
      """
      agent_tiers:
        fast:
          alpha: {model: primary-model}
      """
    When I invoke the CLI with "harness|adapters|generate"
    Then the exit code is 0
    And the generated adapter at ".alpha/agents/builder.md" contains "model: primary-model"

  Scenario: A group-writable primary local file is refused and writes nothing
    Given the repository is a linked worktree of a primary checkout
    And the primary checkout holds the file "repo-config.yml" with this text:
      """
      schema: rhino/repo-config/v2
      """
    And the primary checkout holds the file "repo-config.local.yml" with this text:
      """
      agents: {}
      """
    And the primary checkout file "repo-config.local.yml" is group-writable
    When I invoke the CLI with "harness|adapters|generate"
    Then the exit code is 2
    And stderr contains "chmod go-w"
    And no generated adapter exists at ".alpha/agents/builder.md"

  Scenario: Local generation writes only the machine-local families
    When I invoke the CLI with "harness|adapters|generate"
    Then the exit code is 0
    Given the repository is committed and freshly cloned
    And the repository holds the file "CLAUDE.md" with this text:
      """
      hand edit
      """
    And the repository holds the file "repo-config.local.yml" with this text:
      """
      agent_tiers:
        fast:
          alpha: {model: local-fast}
      """
    When I invoke the CLI with "harness|adapters|generate|--local"
    Then the exit code is 0
    And the file "CLAUDE.md" still contains "hand edit"
    And the generated adapter at ".alpha/agents/builder.md" contains "model: local-fast"

  Scenario: Local generation in a new checkout writes no committed adapter
    Given the repository is committed and freshly cloned
    When I invoke the CLI with "harness|adapters|generate|--local"
    Then the exit code is 0
    And the generated adapter at ".alpha/agents/builder.md" contains "name: builder"
    And no generated adapter exists at "CLAUDE.md"
    And no generated adapter exists at ".alpha/skills/review/SKILL.md"

  Scenario: Local generation is refused when the repository declares no local file
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      harness:
        canonical:
          agents: {name: name, description: description, grants: capabilities, denials: denies, constraints: constraints}
        profiles:
          - id: plain
            agent-adapter: {path: ".plain/agents/{name}.md", format: front-matter, route-field: body, route: "Read {path} completely."}
      """
    When I invoke the CLI with "harness|adapters|generate|--local|--output|json"
    Then the exit code is 2
    And stderr contains "rhino.config.undeclared"
    And no generated adapter exists at ".plain/agents/builder.md"

  Scenario: A hand-written file in an agent folder is left in place and named
    Given the repository holds the file ".alpha/agents/notes.md" with this text:
      """
      hand-written notes
      """
    When I invoke the CLI with "harness|adapters|generate"
    Then the exit code is 0
    And the file ".alpha/agents/notes.md" still contains "hand-written notes"
    And stderr contains "left `.alpha/agents/notes.md` in place: RHINO did not generate it"
    And the generated adapter at ".alpha/agents/builder.md" contains "name: builder"

  Scenario: Generation removes the adapter of a removed agent and keeps a hand-written file beside it
    When I invoke the CLI with "harness|adapters|generate"
    Then the exit code is 0
    Given the repository holds the file ".alpha/agents/notes.md" with this text:
      """
      hand-written notes
      """
    And the file ".agents/agents/researcher.md" is deleted
    When I invoke the CLI with "harness|adapters|generate"
    Then the exit code is 0
    And no generated adapter exists at ".alpha/agents/researcher.md"
    And no generated adapter exists at ".open/agents/researcher.md"
    And the file ".alpha/agents/notes.md" still contains "hand-written notes"

  Scenario: Without its catalog an earlier adapter is left in place and named
    When I invoke the CLI with "harness|adapters|generate"
    Then the exit code is 0
    Given the file ".alpha/agents/catalog.json" is deleted
    And the file ".agents/agents/researcher.md" is deleted
    When I invoke the CLI with "harness|adapters|generate"
    Then the exit code is 0
    And the generated adapter at ".alpha/agents/researcher.md" contains "name: researcher"
    And stderr contains "left `.alpha/agents/researcher.md` in place: RHINO did not generate it"

  Scenario: Local generation refuses to rewrite a tracked adapter and writes nothing
    When I invoke the CLI with "harness|adapters|generate"
    Then the exit code is 0
    Given the Git index stages ".alpha/agents/builder.md" with the content "forced"
    And the repository holds the file "repo-config.local.yml" with this text:
      """
      agent_tiers:
        fast:
          alpha: {model: local-fast}
        plan:
          alpha: {model: local-plan}
      """
    When I invoke the CLI with "harness|adapters|generate|--local"
    Then the exit code is 2
    And stderr contains "Git tracks `.alpha/agents/builder.md`"
    And stderr contains "git rm --cached"
    And the generated adapter at ".alpha/agents/builder.md" contains "model: committed-fast"
    And the generated adapter at ".alpha/agents/researcher.md" contains "model: committed-plan"

  Scenario: Local generation refuses to remove a tracked adapter
    When I invoke the CLI with "harness|adapters|generate"
    Then the exit code is 0
    Given the Git index stages ".alpha/agents/researcher.md" with the content "forced"
    And the file ".agents/agents/researcher.md" is deleted
    When I invoke the CLI with "harness|adapters|generate|--local"
    Then the exit code is 2
    And stderr contains ".alpha/agents/researcher.md"
    And stderr contains "git rm --cached"
    And the generated adapter at ".alpha/agents/researcher.md" contains "name: researcher"

  Scenario: Local generation leaves a tracked hand-written file in an agent folder alone
    Given the repository holds the file ".alpha/agents/README.md" with this text:
      """
      About these agents
      """
    And the Git index stages ".alpha/agents/README.md" with the content "About these agents"
    When I invoke the CLI with "harness|adapters|generate|--local"
    Then the exit code is 0
    And the file ".alpha/agents/README.md" still contains "About these agents"
    And stderr contains "left `.alpha/agents/README.md` in place"
    And the generated adapter at ".alpha/agents/builder.md" contains "name: builder"

  Scenario: Local generation outside a Git repository is refused and writes nothing
    When I invoke the CLI with "harness|adapters|generate|--local"
    Then the exit code is 2
    And stderr contains "--local cannot tell which files Git tracks"
    And no generated adapter exists at ".alpha/agents/builder.md"

  Scenario: The marker scan opens no declared local file
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      harness:
        machine-local: {file: repo-config.local.yml, example: repo-config.local.example.yml}
        marker-surfaces: ["*.yml"]
        canonical:
          agents: {name: name, description: description, tier: tier, grants: capabilities, denials: denies, constraints: constraints}
        profiles:
          - id: plain
            agent-adapter: {path: ".plain/agents/{name}.md", format: front-matter, route-field: body, route: "Read {path} completely."}
      context: {file: agent-context.local.yml, example: agent-context.local.example.yml}
      """
    And the repository holds the file "repo-config.local.yml" with this text:
      """
      # rhino generated
      agents: {}
      """
    And the repository holds the file "agent-context.local.yml" with this text:
      """
      # rhino generated
      contexts: []
      """
    When I invoke the CLI with "harness|adapters|generate"
    Then the exit code is 0
    And stderr does not contain "agent-context.local.yml"
    And stderr does not contain "repo-config.local.yml"

  Scenario: A dispatch list names only the agents the profile renders
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      harness:
        machine-local: {file: repo-config.local.yml, example: repo-config.local.example.yml}
        canonical:
          agents: {name: name, description: description, grants: capabilities, denials: denies, constraints: constraints, dispatches: dispatches}
        requirements:
          grants: [network]
        profiles:
          - id: list
            unsupported: {grants: [network]}
            agent-adapter: {path: ".list/agents/{name}.md", format: front-matter, route-field: body, route: "Read {path} completely.", identity: {name: name}, dispatches: {field: tools, format: "Agent({names})"}}
          - id: map
            unsupported: {grants: [network]}
            agent-adapter: {path: ".map/agents/{name}.md", format: front-matter, route-field: body, route: "Read {path} completely.", identity: {name: name}, dispatches: {field: permission.task, format: allow-map}}
      """
    And the repository holds the file ".agents/agents/reviewer.md" with this text:
      """
      ---
      name: reviewer
      description: Review changes
      ---
      Canonical agent
      """
    And the repository holds the file ".agents/agents/builder.md" with this text:
      """
      ---
      name: builder
      description: Build changes
      dispatches:
        - researcher
        - reviewer
      ---
      Canonical agent
      """
    When I invoke the CLI with "harness|adapters|generate"
    Then the exit code is 0
    And the generated adapter at ".list/agents/builder.md" contains "Agent(reviewer)"
    And the generated adapter at ".list/agents/builder.md" does not contain "researcher"
    And the generated adapter at ".map/agents/builder.md" contains "reviewer: allow"
    And the generated adapter at ".map/agents/builder.md" does not contain "researcher"
    And stderr contains "profile `list` renders agent `builder` without its dispatch of `researcher`, which the profile does not render"

  Scenario: A dispatch list with no rendered agent allows no dispatch
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      harness:
        machine-local: {file: repo-config.local.yml, example: repo-config.local.example.yml}
        canonical:
          agents: {name: name, description: description, grants: capabilities, denials: denies, constraints: constraints, dispatches: dispatches}
        requirements:
          grants: [network]
        profiles:
          - id: list
            unsupported: {grants: [network]}
            agent-adapter: {path: ".list/agents/{name}.md", format: front-matter, route-field: body, route: "Read {path} completely.", identity: {name: name}, dispatches: {field: tools, format: "Agent({names})"}}
          - id: map
            unsupported: {grants: [network]}
            agent-adapter: {path: ".map/agents/{name}.md", format: front-matter, route-field: body, route: "Read {path} completely.", identity: {name: name}, dispatches: {field: permission.task, format: allow-map}}
      """
    And the repository holds the file ".agents/agents/reviewer.md" with this text:
      """
      ---
      name: reviewer
      description: Review changes
      ---
      Canonical agent
      """
    And the repository holds the file ".agents/agents/builder.md" with this text:
      """
      ---
      name: builder
      description: Build changes
      dispatches:
        - researcher
      ---
      Canonical agent
      """
    When I invoke the CLI with "harness|adapters|generate"
    Then the exit code is 0
    And the generated adapter at ".list/agents/builder.md" does not contain "Agent("
    And the generated adapter at ".map/agents/builder.md" contains "*"
    And the generated adapter at ".map/agents/builder.md" does not contain "researcher"
    And stderr contains "without its dispatch of `researcher`"

  Scenario: Generation does not overwrite a hand-written file at an adapter path
    Given the repository holds the file ".alpha/agents/builder.md" with this text:
      """
      hand-written notes
      """
    When I invoke the CLI with "harness|adapters|generate"
    Then the exit code is 2
    And stderr contains "no earlier generation recorded `.alpha/agents/builder.md`"
    And stderr contains "move or delete"
    And the file ".alpha/agents/builder.md" still contains "hand-written notes"
    And no generated adapter exists at ".open/agents/builder.md"
    And no generated adapter exists at "CLAUDE.md"

  Scenario: Local generation does not overwrite a hand-written file at an adapter path
    Given the repository is committed and freshly cloned
    And the repository holds the file ".alpha/agents/builder.md" with this text:
      """
      hand-written notes
      """
    When I invoke the CLI with "harness|adapters|generate|--local"
    Then the exit code is 2
    And stderr contains "no earlier generation recorded `.alpha/agents/builder.md`"
    And the file ".alpha/agents/builder.md" still contains "hand-written notes"
    And no generated adapter exists at ".open/agents/builder.md"

  Scenario: Generation does not overwrite a hand-written file whose name differs only in letter case
    Given the repository holds the file ".alpha/agents/Builder.md" with this text:
      """
      hand-written notes
      """
    When I invoke the CLI with "harness|adapters|generate"
    Then the exit code is 2
    And stderr contains "no earlier generation recorded `.alpha/agents/Builder.md`"
    And stderr does not contain "left `.alpha/agents/Builder.md`"
    And the file ".alpha/agents/Builder.md" still contains "hand-written notes"
    And no generated adapter exists at ".open/agents/builder.md"

  Scenario: Adapters generated before adoption are updated afterwards
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      harness:
        canonical:
          agents: {name: name, description: description, tier: tier, grants: capabilities, denials: denies, constraints: constraints}
        profiles:
          - id: plain
            agent-adapter: {path: ".plain/agents/{name}.md", format: front-matter, route-field: body, route: "Read {path} completely.", identity: {name: name}, tier-fields: {model: model, effort: effort}}
            tiers: {fast: {model: before-adoption, effort: low}, plan: {model: before-adoption, effort: high}}
      """
    When I invoke the CLI with "harness|adapters|generate"
    Then the exit code is 0
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      harness:
        machine-local: {file: repo-config.local.yml, example: repo-config.local.example.yml}
        canonical:
          agents: {name: name, description: description, tier: tier, grants: capabilities, denials: denies, constraints: constraints}
        profiles:
          - id: plain
            agent-adapter: {path: ".plain/agents/{name}.md", format: front-matter, route-field: body, route: "Read {path} completely.", identity: {name: name}, tier-fields: {model: model, effort: effort}}
            tiers: {fast: {model: after-adoption, effort: low}, plan: {model: after-adoption, effort: high}}
      """
    When I invoke the CLI with "harness|adapters|generate"
    Then the exit code is 0
    And the generated adapter at ".plain/agents/builder.md" contains "model: after-adoption"

  Scenario: Renaming an agent only in letter case keeps its adapter
    When I invoke the CLI with "harness|adapters|generate"
    Then the exit code is 0
    Given the file ".agents/agents/builder.md" is deleted
    And the repository holds the file ".agents/agents/Builder.md" with this text:
      """
      ---
      name: Builder
      description: Build changes
      tier: fast
      ---
      Canonical agent
      """
    When I invoke the CLI with "harness|adapters|generate"
    Then the exit code is 0
    And the generated adapter at ".alpha/agents/Builder.md" contains "name: Builder"

  Scenario: A recorded adapter now spelled in another letter case is not removed
    When I invoke the CLI with "harness|adapters|generate"
    Then the exit code is 0
    Given the file ".alpha/agents/researcher.md" is deleted
    And the repository holds the file ".alpha/agents/Researcher.md" with this text:
      """
      hand-written notes
      """
    And the file ".agents/agents/researcher.md" is deleted
    When I invoke the CLI with "harness|adapters|generate"
    Then the exit code is 0
    And the file ".alpha/agents/Researcher.md" still contains "hand-written notes"
    And stderr contains "left `.alpha/agents/Researcher.md` in place"

  Scenario: Adapters in a folder spelled in another letter case still update and prune
    Given the repository holds the file ".Alpha/about.txt" with this text:
      """
      an older folder
      """
    When I invoke the CLI with "harness|adapters|generate"
    Then the exit code is 0
    Given the repository holds the file "repo-config.local.yml" with this text:
      """
      agent_tiers:
        fast:
          alpha: {model: local-fast}
      """
    And the file ".agents/agents/researcher.md" is deleted
    When I invoke the CLI with "harness|adapters|generate"
    Then the exit code is 0
    And the generated adapter at ".alpha/agents/builder.md" contains "model: local-fast"
    And no generated adapter exists at ".alpha/agents/researcher.md"
    And stderr does not contain "RHINO did not generate it"

  Scenario: Local generation refuses a tracked file whose name differs only in letter case
    Given the repository holds the file ".alpha/agents/Builder.md" with this text:
      """
      hand-written notes
      """
    And the Git index stages ".alpha/agents/Builder.md" with the content "hand-written notes"
    When I invoke the CLI with "harness|adapters|generate|--local"
    Then the exit code is 2
    And stderr contains "Git tracks `.alpha/agents/Builder.md`"
    And stderr does not contain "left `.alpha/agents/Builder.md`"
    And the file ".alpha/agents/Builder.md" still contains "hand-written notes"

  Scenario: Local generation refuses a tracked file in a folder whose name differs only in letter case
    Given the repository holds the file ".Alpha/Agents/builder.md" with this text:
      """
      hand-written notes
      """
    And the Git index stages ".Alpha/Agents/builder.md" with the content "hand-written notes"
    When I invoke the CLI with "harness|adapters|generate|--local"
    Then the exit code is 2
    And stderr contains "Git tracks `.Alpha/Agents/builder.md`"
    And the file ".Alpha/Agents/builder.md" still contains "hand-written notes"

  Scenario: Local generation refuses a removal whose tracked name differs only in letter case
    When I invoke the CLI with "harness|adapters|generate"
    Then the exit code is 0
    Given the Git index stages ".alpha/agents/Researcher.md" with the content "forced"
    And the file ".agents/agents/researcher.md" is deleted
    When I invoke the CLI with "harness|adapters|generate|--local"
    Then the exit code is 2
    And stderr contains "Git tracks `.alpha/agents/Researcher.md`"
    And the generated adapter at ".alpha/agents/researcher.md" contains "name: researcher"

  Scenario: Validation reports tracked files whatever their letter case
    When I invoke the CLI with "harness|adapters|generate"
    Then the exit code is 0
    Given the repository is committed and freshly cloned
    And the Git index stages ".Alpha/Agents/builder.md" with the content "forced"
    And the Git index stages "Repo-Config.local.yml" with the content "forced"
    When I invoke the CLI with "harness|adapters|validate"
    Then the exit code is 1
    And stderr contains ".Alpha/Agents/builder.md: tracked-adapter"
    And stderr contains "Repo-Config.local.yml: tracked-local-file"

  Scenario: The marker scan skips a declared local file spelled in another letter case
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      harness:
        machine-local: {file: repo-config.local.yml, example: repo-config.local.example.yml}
        marker-surfaces: ["*.yml"]
        canonical:
          agents: {name: name, description: description, tier: tier, grants: capabilities, denials: denies, constraints: constraints}
        profiles:
          - id: plain
            agent-adapter: {path: ".plain/agents/{name}.md", format: front-matter, route-field: body, route: "Read {path} completely."}
      """
    And the repository holds the file "Repo-Config.local.yml" with this text:
      """
      # rhino generated
      agents: {}
      """
    When I invoke the CLI with "harness|adapters|generate"
    Then the exit code is 0
    And stderr does not contain "Repo-Config.local.yml"

  Scenario: Generation does not rewrite a family that did not change
    When I invoke the CLI with "harness|adapters|generate"
    Then the exit code is 0
    Given I note the identity of the file ".open/agents/builder.md"
    And I note the identity of the file ".alpha/skills/review/SKILL.md"
    And the repository holds the file "repo-config.local.yml" with this text:
      """
      agent_tiers:
        fast:
          alpha: {model: local-fast}
      """
    When I invoke the CLI with "harness|adapters|generate"
    Then the exit code is 0
    And the generated adapter at ".alpha/agents/builder.md" contains "model: local-fast"
    And the file ".open/agents/builder.md" was not rewritten
    And the file ".alpha/skills/review/SKILL.md" was not rewritten

  Scenario: Generation prunes the exact-path adapter of a removed agent
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      harness:
        machine-local: {file: repo-config.local.yml, example: repo-config.local.example.yml}
        canonical:
          agents: {name: name, description: description, tier: tier, grants: capabilities, denials: denies, constraints: constraints}
        profiles:
          - id: nested
            agent-adapter: {path: ".agents/agents/{name}/AGENT.md", format: front-matter, route-field: body, route: "Read {path} completely.", identity: {name: name}}
      """
    When I invoke the CLI with "harness|adapters|generate"
    Then the exit code is 0
    Given the file ".agents/agents/researcher.md" is deleted
    When I invoke the CLI with "harness|adapters|generate"
    Then the exit code is 0
    And no generated adapter exists at ".agents/agents/researcher/AGENT.md"
    And the generated adapter at ".agents/agents/builder/AGENT.md" contains "name: builder"

  Scenario: Generation prunes the exact-path adapter of an agent the profile no longer renders
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      harness:
        machine-local: {file: repo-config.local.yml, example: repo-config.local.example.yml}
        canonical:
          agents: {name: name, description: description, tier: tier, grants: capabilities, denials: denies, constraints: constraints}
        profiles:
          - id: nested
            agent-adapter: {path: ".agents/agents/{name}/AGENT.md", format: front-matter, route-field: body, route: "Read {path} completely.", identity: {name: name}}
      """
    When I invoke the CLI with "harness|adapters|generate"
    Then the exit code is 0
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      harness:
        machine-local: {file: repo-config.local.yml, example: repo-config.local.example.yml}
        canonical:
          agents: {name: name, description: description, tier: tier, grants: capabilities, denials: denies, constraints: constraints}
        profiles:
          - id: nested
            agent-adapter: {path: ".agents/agents/{name}/AGENT.md", format: front-matter, route-field: body, route: "Read {path} completely.", identity: {name: name}}
            unsupported: {grants: [network]}
      """
    When I invoke the CLI with "harness|adapters|generate"
    Then the exit code is 0
    And no generated adapter exists at ".agents/agents/researcher/AGENT.md"
    And the generated adapter at ".agents/agents/builder/AGENT.md" contains "name: builder"

  Scenario: A locally overridden tier starts no model command and records no local model
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      harness:
        machine-local: {file: repo-config.local.yml, example: repo-config.local.example.yml}
        canonical:
          agents: {name: name, description: description, tier: tier, grants: capabilities, denials: denies, constraints: constraints}
        profiles:
          - id: codex
            agent-adapter: {path: ".codex/agents/{name}.toml", format: toml, route-field: developer_instructions, route: "Read {path} completely.", identity: {name: name}, tier-fields: {model: model, effort: effort}}
            tiers:
              fast: {model-resolve: {command: [./tools/models], pattern: "model-*", fallback: model-1}, effort: low}
              plan: {model: committed-plan, effort: high}
      """
    And the model command "models" prints:
      """
      model-3
      """
    And the repository holds the file "repo-config.local.yml" with this text:
      """
      agent_tiers:
        fast:
          codex: {model: private-model, effort: low}
      """
    When I invoke the CLI with "harness|adapters|generate"
    Then the exit code is 0
    And the generated adapter at ".codex/agents/builder.toml" contains "private-model"
    And the model command "models" was not started
    And the generated adapter at ".codex/agents/provenance.json" does not contain "private-model"

  Scenario: Validation reads no local file and starts no model command
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      harness:
        machine-local: {file: repo-config.local.yml, example: repo-config.local.example.yml}
        canonical:
          agents: {name: name, description: description, tier: tier, grants: capabilities, denials: denies, constraints: constraints}
        profiles:
          - id: codex
            agent-adapter: {path: ".codex/agents/{name}.toml", format: toml, route-field: developer_instructions, route: "Read {path} completely.", identity: {name: name}, tier-fields: {model: model, effort: effort}}
            tiers:
              fast: {model-resolve: {command: [./tools/models], pattern: "model-*", fallback: model-1}, effort: low}
              plan: {model: committed-plan, effort: high}
      """
    And the model command "models" prints:
      """
      model-3
      """
    And the repository holds the file "repo-config.local.example.yml" with this text:
      """
      agents: {}
      """
    And the repository is committed and freshly cloned
    And the repository holds the file "repo-config.local.yml" with this text:
      """
      checks: not-a-valid-key
      """
    When I invoke the CLI with "harness|adapters|validate"
    Then the exit code is 0
    And the model command "models" was not started

  Scenario: A fresh clone with ignored machine-local adapters passes validation
    Given the repository holds the file "repo-config.local.yml" with this text:
      """
      agent_tiers:
        fast:
          alpha: {model: local-fast}
      """
    When I invoke the CLI with "harness|adapters|generate"
    Then the exit code is 0
    Given the repository is committed and freshly cloned
    When I invoke the CLI with "harness|adapters|validate"
    Then the exit code is 0
    And no generated adapter exists at ".alpha/agents/builder.md"
    And no generated adapter exists at "repo-config.local.yml"

  Scenario: A tracked machine-local adapter is a finding
    When I invoke the CLI with "harness|adapters|generate"
    Then the exit code is 0
    Given the repository is committed and freshly cloned
    And the Git index stages ".alpha/agents/builder.md" with the content "forced"
    When I invoke the CLI with "harness|adapters|validate"
    Then the exit code is 1
    And stderr contains ".alpha/agents/builder.md: tracked-adapter"
    And stderr does not contain "missing-adapter"

  Scenario: A tracked local override file is a finding
    When I invoke the CLI with "harness|adapters|generate"
    Then the exit code is 0
    Given the repository is committed and freshly cloned
    And the Git index stages "repo-config.local.yml" with the content "forced"
    When I invoke the CLI with "harness|adapters|validate"
    Then the exit code is 1
    And stderr contains "repo-config.local.yml: tracked-local-file"

  Scenario: A tracked context file is a finding
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      harness:
        machine-local: {file: repo-config.local.yml, example: repo-config.local.example.yml}
        canonical:
          agents: {name: name, description: description, tier: tier, grants: capabilities, denials: denies, constraints: constraints}
          skills: {name: name, description: description}
        requirements:
          grants: [network]
        profiles:
          - id: alpha
            supports: {grants: [network]}
            instruction-adapter: {path: CLAUDE.md, route: "@{path}"}
            agent-adapter: {path: ".alpha/agents/{name}.md", format: front-matter, route-field: body, route: "Read {path} completely.", identity: {name: name}, tier-fields: {model: model, effort: effort}, effort-values: [low, medium, high]}
            skill-adapter: {path: ".alpha/skills/{name}/SKILL.md", format: front-matter, route-field: body, route: "Read {path} completely.", identity: {name: name}}
            tiers: {fast: {model: committed-fast, effort: low}, plan: {model: committed-plan, effort: high}}
          - id: open
            supports: {grants: [network]}
            agent-adapter: {path: ".open/agents/{name}.md", format: front-matter, route-field: body, route: "Read {path} completely.", identity: {name: name}, tier-fields: {model: model}, absent: [model]}
          - id: suffix
            unsupported: {grants: [network]}
            agent-adapter: {path: ".suffix/agents/{name}.md", format: front-matter, route-field: body, route: "Read {path} completely.", identity: {name: name}, tier-fields: {model: model, effort-suffix: ":"}, effort-values: ["off", low, high]}
      context: {file: agent-context.local.yml, example: agent-context.local.example.yml}
      """
    And the repository holds the file "agent-context.local.example.yml" with this text:
      """
      contexts: []
      """
    When I invoke the CLI with "harness|adapters|generate"
    Then the exit code is 0
    Given the repository is committed and freshly cloned
    And the Git index stages "agent-context.local.yml" with the content "forced"
    When I invoke the CLI with "harness|adapters|validate"
    Then the exit code is 1
    And stderr contains "agent-context.local.yml: tracked-local-file"

  Scenario: A committed adapter that is missing is still a finding
    When I invoke the CLI with "harness|adapters|generate"
    Then the exit code is 0
    Given the file "CLAUDE.md" is deleted
    And the repository is committed and freshly cloned
    When I invoke the CLI with "harness|adapters|validate"
    Then the exit code is 1
    And stderr contains "CLAUDE.md: missing-adapter"

  Scenario: An example that names an unknown agent is a finding
    When I invoke the CLI with "harness|adapters|generate"
    Then the exit code is 0
    Given the repository holds the file "repo-config.local.example.yml" with this text:
      """
      agents: {nobody: {tier: fast}}
      """
    And the repository is committed and freshly cloned
    When I invoke the CLI with "harness|adapters|validate"
    Then the exit code is 1
    And stderr contains "repo-config.local.example.yml: invalid-example: agents.nobody"

  Scenario: A missing example is a finding
    When I invoke the CLI with "harness|adapters|generate"
    Then the exit code is 0
    Given the file "repo-config.local.example.yml" is deleted
    And the repository is committed and freshly cloned
    When I invoke the CLI with "harness|adapters|validate"
    Then the exit code is 1
    And stderr contains "repo-config.local.example.yml: missing-example"

  Scenario: An invalid context example is a finding
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      harness:
        machine-local: {file: repo-config.local.yml, example: repo-config.local.example.yml}
        canonical:
          agents: {name: name, description: description, tier: tier, grants: capabilities, denials: denies, constraints: constraints}
          skills: {name: name, description: description}
        requirements:
          grants: [network]
        profiles:
          - id: alpha
            supports: {grants: [network]}
            instruction-adapter: {path: CLAUDE.md, route: "@{path}"}
            agent-adapter: {path: ".alpha/agents/{name}.md", format: front-matter, route-field: body, route: "Read {path} completely.", identity: {name: name}, tier-fields: {model: model, effort: effort}, effort-values: [low, medium, high]}
            skill-adapter: {path: ".alpha/skills/{name}/SKILL.md", format: front-matter, route-field: body, route: "Read {path} completely.", identity: {name: name}}
            tiers: {fast: {model: committed-fast, effort: low}, plan: {model: committed-plan, effort: high}}
          - id: open
            supports: {grants: [network]}
            agent-adapter: {path: ".open/agents/{name}.md", format: front-matter, route-field: body, route: "Read {path} completely.", identity: {name: name}, tier-fields: {model: model}, absent: [model]}
          - id: suffix
            unsupported: {grants: [network]}
            agent-adapter: {path: ".suffix/agents/{name}.md", format: front-matter, route-field: body, route: "Read {path} completely.", identity: {name: name}, tier-fields: {model: model, effort-suffix: ":"}, effort-values: ["off", low, high]}
      context: {file: agent-context.local.yml, example: agent-context.local.example.yml}
      """
    And the repository holds the file "agent-context.local.example.yml" with this text:
      """
      unknown_key: 1
      """
    When I invoke the CLI with "harness|adapters|generate"
    Then the exit code is 0
    Given the repository is committed and freshly cloned
    When I invoke the CLI with "harness|adapters|validate"
    Then the exit code is 1
    And stderr contains "agent-context.local.example.yml: invalid-example"

  Scenario: Without a local declaration the new adapter keys stay refused
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      harness:
        canonical:
          agents: {name: name, description: description, grants: capabilities, denials: denies, constraints: constraints}
        profiles:
          - id: plain
            agent-adapter: {path: ".plain/agents/{name}.md", format: front-matter, route-field: body, route: "Read {path} completely.", tier-fields: {model: model}}
      """
    When I invoke the CLI with "harness|adapters|generate"
    Then the exit code is 2
    And stderr contains "tier-fields names no effort"

  Scenario: repo-config validate refuses a local declaration that is not two root file names
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      harness:
        machine-local: {file: nested/local.yml, example: repo-config.local.example.yml}
      """
    When I invoke the CLI with "repo-config|validate"
    Then the exit code is 2
    And stderr contains "harness.machine-local.file"
