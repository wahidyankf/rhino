Feature: Rhino v0.4 contracts

  The v0.4 surface is repository-neutral and closed. These scenarios define
  the observable contracts for v0.4. Their status follows the current
  implementation and test results; the specification does not presume they are RED.

  # Behaviour: RB-01
  Scenario: A grouped v0.4 configuration is accepted
    Given the configuration file is this text:
      """
      # yaml-language-server: $schema=schemas/repo-config/v2.schema.json
      schema: rhino/repo-config/v2
      repository: {}
      scan: {}
      harness: {}
      policies:
        markdown: {}
        governance: {}
        conventions: {}
        plans: {}
      environment: {}
      toolchains: {}
      gates: {}
      extensions: {}
      """
    When I run the "repo-config" validator
    Then the exit code is 0

  # Behaviour: RB-36
  # Behaviour: RB-68
  Scenario: A grouped configuration retains each live documentation validator
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      policies:
        markdown:
          heading-hierarchy:
            surfaces:
              - glob: "docs/**/*.md"
            single-h1: true
            max-level-jump: 1
          naming:
            surfaces:
              - glob: "docs/**/*.md"
                style: kebab-case
            exempt: []
          metadata:
            surfaces:
              - glob: ".agents/agents/*.md"
                schema: agent
        conventions:
          emoji:
            prohibited:
              - glob: "**/*.json"
      """
    When I run the "heading-hierarchy" validator
    Then the exit code is 0
    When I run the "naming" validator
    Then the exit code is 0
    When I run the "metadata" validator
    Then the exit code is 0
    When I run the "emoji" validator
    Then the exit code is 0

  Scenario: An omitted grouped documentation policy refuses at its owner
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      """
    When I run the "heading-hierarchy" validator
    Then the exit code is 2
    And stderr contains "policies.markdown.heading-hierarchy"
    When I run the "naming" validator
    Then the exit code is 2
    And stderr contains "policies.markdown.naming"
    When I run the "metadata" validator
    Then the exit code is 2
    And stderr contains "policies.markdown.metadata"
    When I run the "emoji" validator
    Then the exit code is 2
    And stderr contains "policies.conventions.emoji"

  Scenario: An unknown grouped-core key is refused
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      repository: {}
      unknown-core: {}
      """
    When I run the "repo-config" validator
    Then the exit code is 2
    And stderr contains "unknown core key"

  # Behaviour: RB-79
  Scenario: An extension owner outside the portable namespace is refused
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      extensions:
        Invalid_owner: {}
      """
    When I run the "repo-config" validator
    Then the exit code is 2
    And stderr contains "extension owner"

  Scenario: A predecessor configuration is rejected after stable retirement
    Given the configuration file is this text:
      """
      # schema: rhino/repo-config/v1
      """
    When I invoke the CLI with "repo-config|validate"
    Then the exit code is 2
    And stderr contains "no longer accepts predecessor configuration"

  # Behaviour: RB-05
  Scenario: The RC-only migration command is unknown after stable retirement
    Given the configuration file is this text:
      """
      # schema: rhino/repo-config/v1
      """
    When I invoke the CLI with "repo-config|migrate"
    Then the exit code is 2
    And stderr contains "unrecognized command"

  # Behaviour: RB-57
  Scenario Outline: A retired legacy command is unknown after stable retirement
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      """
    When I invoke the CLI with "<command>"
    Then the exit code is 2
    And stderr contains "unrecognized command"

    Examples:
      | command                            |
      | governance\|roots\|validate        |
      | governance\|companions\|validate   |
      | governance\|instructions\|validate |
      | plan\|validate                     |
      | harness\|parity\|validate          |
      | md\|word-count\|inspect            |
      | gate\|emit                         |
      | gate\|audit                        |

  # Behaviour: RB-08
  Scenario: gate list reports no gates for each surface when none is declared
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      gates: {}
      """
    When I invoke the CLI with "gate|list"
    Then the exit code is 0
    And stdout contains "pre-commit: no gates"
    And stdout contains "pull-request: no gates"
    And stdout contains "manual: no gates"

  # Behaviour: RB-09
  Scenario: Each declared lifecycle membership uses one closed surface
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      gates:
        entries:
          - id: lifecycle-check
            type: check
            run-on:
              pre-commit: {}
              commit-msg: {}
              pre-push: {}
              pull-request: {}
              main: {}
              scheduled: {}
              manual: {}
        composition:
          pull-request:
            relation: exact
      """
    When I invoke the CLI with "gate|list"
    Then the exit code is 0
    And stdout contains "pre-commit: lifecycle-check"
    And stdout contains "commit-msg: lifecycle-check"
    And stdout contains "pre-push: lifecycle-check"
    And stdout contains "pull-request: lifecycle-check"
    And stdout contains "main: lifecycle-check"
    And stdout contains "scheduled: lifecycle-check"
    And stdout contains "manual: lifecycle-check"

  Scenario: A legacy ci lifecycle membership is refused
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      gates:
        entries:
          - id: no-legacy-ci
            type: check
            run-on:
              ci: {}
      """
    When I invoke the CLI with "repo-config|validate"
    Then the exit code is 2
    And stderr contains "ci"

  Scenario: Pull-request exact composition includes every local gate
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      gates:
        entries:
          - id: local-check
            type: check
            run-on:
              pre-commit: {}
        composition:
          pull-request:
            relation: exact
      """
    When I invoke the CLI with "gate|validate"
    Then the exit code is 2
    And stderr contains "missing from pull-request composition"

  Scenario: Pull-request at-least extras name their direct reason
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      gates:
        entries:
          - id: local-check
            type: check
            run-on:
              pre-commit: {}
              pull-request: {}
          - id: pr-only-check
            type: check
            run-on:
              pull-request: {}
        composition:
          pull-request:
            relation: at-least
      """
    When I invoke the CLI with "gate|validate"
    Then the exit code is 2
    And stderr contains "needs its own non-empty reason"

  Scenario: Pull-request at-least extras retain their direct reason
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      gates:
        entries:
          - id: local-check
            type: check
            run-on:
              pre-commit: {}
              pull-request: {}
          - id: pr-only-check
            type: check
            run-on:
              pull-request:
                reason: runs only in the disposable pull-request replay
        composition:
          pull-request:
            relation: at-least
      """
    When I invoke the CLI with "gate|validate"
    Then the exit code is 0

  Scenario: Duplicate semantic lifecycle IDs are refused
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      gates:
        entries:
          - id: repeated-check
            type: check
            run-on:
              main: {}
          - id: repeated-check
            type: check
            run-on:
              scheduled: {}
      """
    When I invoke the CLI with "repo-config|validate"
    Then the exit code is 2
    And stderr contains "duplicated"

  Scenario: Generic gate inputs are validated before dispatch
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      gates:
        entries:
          - id: state-check
            type: check
            inputs:
              repository: { kind: repository-state }
            command:
              executable: ./rhino
              args:
                - { literal: repo-config }
                - { literal: validate }
                - { input: repository.root, expand: single }
            run-on:
              manual:
                bind:
                  repository: { source: checkout }
      """
    When I invoke the CLI with "gate|validate"
    Then the exit code is 0

  Scenario: Tool-named input selectors are refused
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      gates:
        entries:
          - id: files-check
            type: check
            inputs:
              files: { kind: files }
            command:
              executable: ./rhino
              args:
                - { input: files.paths, expand: repeat }
            run-on:
              manual:
                bind:
                  files: { source: nx-affected }
      """
    When I invoke the CLI with "gate|validate"
    Then the exit code is 2
    And stderr contains "nx-affected"

  # Behaviour: RB-53
  Scenario: A pull-request file input declares an explicit immutable range
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      gates:
        entries:
          - id: changed-files-check
            type: check
            inputs:
              files: { kind: files }
            command:
              executable: runner
              args:
                - { input: files.paths, expand: repeat }
            run-on:
              pre-commit:
                bind:
                  files: { source: git-index }
              pull-request:
                bind:
                  files: { source: explicit-range, range: explicit }
        composition:
          pull-request:
            relation: exact
      """
    When I invoke the CLI with "gate|validate"
    Then the exit code is 0

  Scenario: Gate children name the resolved range fields in their argv and environment
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      gates:
        entries:
          - id: range-check
            type: check
            inputs:
              range: { kind: commit-range }
            command:
              executable: npm
              args:
                - { literal: exec }
                - { literal: -- }
                - { literal: nx }
                - { literal: affected }
              environment:
                NX_BASE: { input: range.base }
                NX_HEAD: { input: range.head }
            run-on:
              pre-push:
                bind:
                  range: { source: push-updates, fallback: refs/remotes/origin/main }
              pull-request:
                bind:
                  range: { source: explicit-range, range: explicit }
        composition:
          pull-request:
            relation: exact
      """
    When I invoke the CLI with "gate|validate"
    Then the exit code is 0

  Scenario: A pre-push range declares its new-ref fallback
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      gates:
        entries:
          - id: range-check
            type: check
            inputs:
              range: { kind: commit-range }
            command:
              executable: runner
              args:
                - { input: range.base, expand: single }
            run-on:
              pre-push:
                bind:
                  range: { source: push-updates, fallback: refs/remotes/origin/main }
              pull-request:
                bind:
                  range: { source: explicit-range, range: explicit }
        composition:
          pull-request:
            relation: exact
      """
    When I invoke the CLI with "gate|validate"
    Then the exit code is 0

  # Behaviour: RB-52
  Scenario: A pre-push run reads its update records when a global flag precedes the command
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      gates:
        entries:
          - id: range-check
            type: check
            inputs:
              range: { kind: commit-range }
            command:
              executable: runner
              args:
                - { input: range.base, expand: single }
            run-on:
              pre-push:
                bind:
                  range: { source: push-updates, fallback: refs/remotes/origin/main }
              pull-request:
                bind:
                  range: { source: explicit-range, range: explicit }
        composition:
          pull-request:
            relation: exact
      """
    And the standard input is:
      """
      refs/heads/deleted 0000000000000000000000000000000000000000 refs/heads/deleted aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
      """
    When I invoke the CLI with "--root|.|gate|run|--surface|pre-push|--push-updates-stdin|--output|json"
    Then the exit code is 0

  Scenario: A pre-push gate child receives its base commit in its environment
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      gates:
        entries:
          - id: base-check
            type: check
            inputs:
              range: { kind: commit-range }
            command:
              executable: ./check-base
              args:
                - { input: range.base, expand: single }
              environment:
                EXPECTED_BASE: { input: range.base }
            run-on:
              pre-push:
                bind:
                  range: { source: push-updates, fallback: refs/remotes/origin/main }
              pull-request:
                bind:
                  range: { source: explicit-range, range: explicit }
        composition:
          pull-request:
            relation: exact
      """
    And the repository contains:
      | path       | content                                                                                          |
      | check-base | #!/bin/sh\ntest "$EXPECTED_BASE" = bbbbbbb\n                                                    |
    And the standard input is:
      """
      refs/heads/main aaaaaaa refs/heads/main bbbbbbb
      """
    When I invoke the CLI with "gate|run|--surface|pre-push|--push-updates-stdin"
    Then the exit code is 0

  Scenario: Unresolved typed input projections are refused
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      gates:
        entries:
          - id: unresolved-input
            type: check
            inputs:
              repository: { kind: repository-state }
            command:
              executable: ./rhino
              args:
                - { input: missing.root, expand: single }
            run-on:
              manual:
                bind:
                  repository: { source: checkout }
      """
    When I invoke the CLI with "gate|validate"
    Then the exit code is 2
    And stderr contains "does not declare"

  Scenario: Typed bindings reject a source for the wrong input kind
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      gates:
        entries:
          - id: wrong-source
            type: check
            inputs:
              files: { kind: files }
            command:
              executable: ./rhino
              args:
                - { input: files.paths, expand: repeat }
            run-on:
              manual:
                bind:
                  files: { source: hook-message-file }
      """
    When I invoke the CLI with "gate|validate"
    Then the exit code is 2
    And stderr contains "not a compatible source"

  Scenario: Surface membership cannot replace a declared command
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      gates:
        entries:
          - id: replacement-command
            type: check
            run-on:
              manual:
                command:
                  executable: not-allowed-here
      """
    When I invoke the CLI with "gate|validate"
    Then the exit code is 2
    And stderr contains "unknown field `command`"

  Scenario: A mutation gate declares paired local and pull-request behavior
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      gates:
        entries:
          - id: format-markdown
            type: mutation
            mutation:
              local: apply-index
              ci: verify-clean
            command:
              executable: formatter
              args:
                - { literal: --write }
            run-on:
              pre-commit: {}
              pull-request: {}
        composition:
          pull-request:
            relation: exact
      """
    When I invoke the CLI with "gate|validate"
    Then the exit code is 0

  Scenario: A mutation gate cannot omit its pull-request replay contract
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      gates:
        entries:
          - id: incomplete-mutation
            type: mutation
            mutation:
              local: apply-index
            command:
              executable: formatter
            run-on:
              pre-commit: {}
              pull-request: {}
        composition:
          pull-request:
            relation: exact
      """
    When I invoke the CLI with "gate|validate"
    Then the exit code is 2
    And stderr contains "missing field `ci`"

  Scenario: A mutation refuses a mutable-working-tree fallback
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      gates:
        entries:
          - id: safe-mutation
            type: mutation
            mutation:
              local: apply-index
              ci: verify-clean
            command:
              executable: formatter
            run-on:
              pre-commit: {}
              pull-request: {}
        composition:
          pull-request:
            relation: exact
      """
    When I invoke the CLI with "gate|run|--surface|pre-commit"
    Then the exit code is 2
    And stderr contains "no index mutation boundary"

  Scenario: A pre-commit mutation formats the staged blob and reports the change
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      gates:
        entries:
          - id: format-staged
            type: mutation
            inputs:
              staged:
                kind: files
            mutation:
              local: apply-index
              ci: verify-clean
            command:
              executable: ./scripts/format-staged
              args:
                - { input: staged.paths, expand: repeat }
            run-on:
              pre-commit:
                bind:
                  staged: { source: git-index }
              pull-request:
                bind:
                  staged: { source: explicit-range, range: explicit }
        composition:
          pull-request:
            relation: exact
      """
    And the repository contains:
      | path      | content     |
      | docs/a.md | draft three |
    And the Git index stages "docs/a.md" with the content "draft three"
    And the declared mutation rewrites "docs/a.md" to "formatted" in its isolated snapshot
    When I invoke the CLI with "gate|run|--surface|pre-commit"
    Then the exit code is 0
    And stdout contains "format-staged changed docs/a.md"
    And the Git index holds "formatted" at "docs/a.md"
    And the working tree file "docs/a.md" holds "formatted"

  Scenario: A pull-request mutation fails with a finding when its replay changes a selected file
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      gates:
        entries:
          - id: format-staged
            type: mutation
            inputs:
              staged:
                kind: files
            mutation:
              local: apply-index
              ci: verify-clean
            command:
              executable: ./scripts/format-staged
              args:
                - { input: staged.paths, expand: repeat }
            run-on:
              pre-commit:
                bind:
                  staged: { source: git-index }
              pull-request:
                bind:
                  staged: { source: explicit-range, range: explicit }
        composition:
          pull-request:
            relation: exact
      """
    And the explicit range changes "docs/a.md" to "draft two"
    And the declared mutation rewrites "docs/a.md" to "formatted" in its verify-clean replay
    When I invoke the CLI with "gate|run|--surface|pull-request|--base|{base}|--head|{head}"
    Then the exit code is 1
    And stdout contains "format-staged changed docs/a.md"
    And stderr contains "format-staged reported a finding at pull-request"

  Scenario: A mutation resolves its tool from the original root's node_modules bin directory
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      gates:
        entries:
          - id: tool-present
            type: mutation
            inputs:
              staged:
                kind: files
            mutation:
              local: apply-index
              ci: verify-clean
            command:
              executable: sh
              args:
                - { literal: -c }
                - { literal: "command -v fakefmt >/dev/null" }
                - { input: staged.paths, expand: repeat }
            run-on:
              pre-commit:
                bind:
                  staged: { source: git-index }
              pull-request:
                bind:
                  staged: { source: explicit-range, range: explicit }
        composition:
          pull-request:
            relation: exact
      """
    And the repository contains an executable "node_modules/.bin/fakefmt"
    And the Git index stages "docs/a.md" with the content "draft three"
    When I invoke the CLI with "gate|run|--surface|pre-commit"
    Then the exit code is 0
    And stdout contains "tool-present passed"

  Scenario: Harness adapter validation refuses an undeclared grouped profile
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      """
    When I invoke the CLI with "harness|adapters|validate"
    Then the exit code is 2
    And stderr contains "no adapter profiles are declared"

  # Behaviour: RB-21
  Scenario: Environment backup starts with an explicit destination plan
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      environment: {}
      """
    When I invoke the CLI with "env|backup|--dir|safe-backups"
    Then the exit code is 0

  # Behaviour: RB-47
  Scenario: Environment backup refuses a destination outside its repository
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      environment: {}
      """
    When I invoke the CLI with "env|backup|--dir|../outside"
    Then the exit code is 2
    And stderr contains "backup destination leaves the repository root"

  # Behaviour: RB-23
  Scenario: Environment restore with no declared target completes with a zero count
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      environment: {}
      """
    When I invoke the CLI with "env|restore|--dir|saved|--force|--output|json"
    Then the exit code is 0
    And stdout contains "completed"
    And stdout JSON property "count" is 0
    And the repository is unchanged by the inspection

  # Behaviour: RB-22
  Scenario: Environment initialization reports the targets it created
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      environment:
        examples:
          - source: .env.example
            target: .env.generated
      """
    And the repository contains:
      | path         | content                 |
      | .env.example | EXAMPLE_KEY=placeholder |
    When I invoke the CLI with "env|init|--apply|--output|json"
    Then the exit code is 0
    And stdout contains "completed"
    And stdout JSON property "count" is 1
    And stdout contains ".env.generated"

  Scenario: Environment backup with no eligible file completes with a zero count
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      environment: {}
      """
    When I invoke the CLI with "env|backup|--dir|saved|--output|json"
    Then the exit code is 0
    And stdout contains "completed"
    And stdout JSON property "count" is 0
    And the repository is unchanged by the inspection

  Scenario: Environment backup reports the copy it completed
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      environment:
        examples:
          - source: .env.example
            target: .env.saved
      """
    And the repository contains:
      | path       | content               |
      | .env.saved | SAVED_KEY=placeholder |
    When I invoke the CLI with "env|backup|--dir|saved|--output|json"
    Then the exit code is 0
    And stdout contains "completed"
    And stdout JSON property "count" is 1

  Scenario: Text and JSON gate listings share a result envelope
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      gates: {}
      """
    When I invoke the CLI with "gate|list|--output|json"
    Then the exit code is 0
    And stdout JSON property "schemaVersion" is 1

  Scenario: Conventional Commit input follows the commit-message lifecycle
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      gates:
        entries:
          - id: conventional-commit
            type: check
            inputs:
              message: { kind: commit-message }
            command:
              executable: ./check-conventional-commit
              args:
                - { input: message.text, expand: single }
            run-on:
              commit-msg:
                bind:
                  message: { source: hook-message-file }
              pull-request:
                bind:
                  message: { source: explicit-range, range: explicit }
        composition:
          pull-request:
            relation: exact
      """
    When I invoke the CLI with "gate|validate"
    Then the exit code is 0

  # Behaviour: RB-51
  Scenario: Hook message input is exclusive to Git's hook boundary
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      gates:
        entries:
          - id: conventional-commit
            type: check
            inputs:
              message: { kind: commit-message }
            command:
              executable: ./check-conventional-commit
              args:
                - { input: message.text, expand: single }
            run-on:
              commit-msg:
                bind:
                  message: { source: hook-message-file }
              pull-request:
                bind:
                  message: { source: explicit-range, range: explicit }
        composition:
          pull-request:
            relation: exact
      """
    When I invoke the CLI with "gate|run|--surface|commit-msg|--message-file|message.txt"
    Then the exit code is 2
    And stderr contains "Git hook message-file boundary"

  Scenario: Lifecycle composition is checked before a gate runs
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      gates: {}
      """
    When I invoke the CLI with "gate|validate|--output|json"
    Then the exit code is 0

  Scenario: Pull-request replay receives an explicit immutable range
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      gates: {}
      """
    When I invoke the CLI with "gate|run|--surface|pull-request|--base|aaaaaaaa|--head|bbbbbbbb"
    Then the exit code is 0

  Scenario: A gate child observes its selecting surface
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      gates:
        entries:
          - id: surface-check
            type: check
            command:
              executable: ./check-surface
            run-on:
              pre-commit: {}
              pull-request: {}
        composition:
          pull-request:
            relation: exact
      """
    And the repository contains:
      | path          | content                                                     |
      | README.md     | # Surface probe                                             |
      | check-surface | #!/bin/sh\n[ "$RHINO_GATE_SURFACE" = pre-commit ]\n          |
    When I invoke the CLI with "gate|run|--surface|pre-commit"
    Then the exit code is 0

  Scenario: A gate run narrowed to one entry runs only that gate
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      gates:
        entries:
          - id: entry-one
            type: check
            command:
              executable: ./check-pass
            run-on:
              pull-request:
                reason: runs in the narrowed pull-request job
          - id: entry-two
            type: check
            command:
              executable: ./check-fail
            run-on:
              pull-request:
                reason: runs in the other pull-request job
        composition:
          pull-request:
            relation: at-least
      """
    And the repository contains:
      | path       | content             |
      | README.md  | # Entry selection   |
      | check-pass | #!/bin/sh\nexit 0\n |
      | check-fail | #!/bin/sh\nexit 1\n |
    When I invoke the CLI with "gate|run|--surface|pull-request|--entry|entry-one"
    Then the exit code is 0
    And stdout contains "[gate] entry-one passed"

  Scenario: A gate run given several entries runs each named gate
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      gates:
        entries:
          - id: entry-one
            type: check
            command:
              executable: ./check-pass
            run-on:
              pull-request:
                reason: runs in the first pull-request job
          - id: entry-two
            type: check
            command:
              executable: ./check-pass
            run-on:
              pull-request:
                reason: runs in the second pull-request job
          - id: entry-three
            type: check
            command:
              executable: ./check-fail
            run-on:
              pull-request:
                reason: runs in the third pull-request job
        composition:
          pull-request:
            relation: at-least
      """
    And the repository contains:
      | path       | content             |
      | README.md  | # Entry selection   |
      | check-pass | #!/bin/sh\nexit 0\n |
      | check-fail | #!/bin/sh\nexit 1\n |
    When I invoke the CLI with "gate|run|--surface|pull-request|--entry|entry-two|--entry|entry-one"
    Then the exit code is 0
    And stdout contains "[gate] entry-two passed"
    And stdout contains "[gate] entry-one passed"

  Scenario: A gate run refuses an entry that the surface does not declare
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      gates:
        entries:
          - id: entry-one
            type: check
            command:
              executable: ./check-pass
            run-on:
              pull-request:
                reason: runs in the narrowed pull-request job
        composition:
          pull-request:
            relation: at-least
      """
    And the repository contains:
      | path       | content             |
      | README.md  | # Entry selection   |
      | check-pass | #!/bin/sh\nexit 0\n |
    When I invoke the CLI with "gate|run|--surface|pull-request|--entry|no-such-gate"
    Then the exit code is 2
    And stderr contains "names no gate declared on surface `pull-request`"

  Scenario: A gate run refuses an entry that another surface declares
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      gates:
        entries:
          - id: pull-request-only
            type: check
            command:
              executable: ./check-pass
            run-on:
              pull-request:
                reason: runs only in the pull-request job
        composition:
          pull-request:
            relation: at-least
      """
    And the repository contains:
      | path       | content             |
      | README.md  | # Entry selection   |
      | check-pass | #!/bin/sh\nexit 0\n |
    When I invoke the CLI with "gate|run|--surface|pre-commit|--entry|pull-request-only"
    Then the exit code is 2
    And stderr contains "names no gate declared on surface `pre-commit`"

  Scenario Outline: An omitted lifecycle group is refused rather than read as empty
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      """
    When I invoke the CLI with "<command>"
    Then the exit code is 2
    And stderr contains "rhino.config.undeclared"
    And stderr contains "gates section is not declared"

    Examples:
      | command                                          |
      | gate\|list\|--output\|json                       |
      | gate\|validate\|--output\|json                   |
      | gate\|run\|--surface\|pre-commit\|--output\|json |

  Scenario: Harness adapter generation refuses an undeclared grouped profile
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      """
    When I invoke the CLI with "harness|adapters|generate"
    Then the exit code is 2
    And stderr contains "no adapter profiles are declared"

  Scenario: Grouped harness adapters refuse an inherited profile selector
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      """
    When I invoke the CLI with "harness|adapters|validate|--harness|alpha"
    Then the exit code is 2
    And stderr contains "--harness"


  # Behaviour: RB-76
  Scenario: One declared harness profile generates and validates its adapter
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      harness:
        profiles:
          - id: alpha
            instruction-adapter: {path: "adapters/alpha/instructions.md", route: "Read {path} completely."}
      """
    And the repository contains:
      | path      | content               |
      | AGENTS.md | Canonical instruction |
    When I invoke the CLI with "harness|adapters|generate"
    Then the exit code is 0
    And the generated adapter at "adapters/alpha/instructions.md" contains "Read AGENTS.md completely."
    When I invoke the CLI with "harness|adapters|validate"
    Then the exit code is 0

  Scenario: Three declared harness profiles generate and validate every adapter
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      harness:
        profiles:
          - id: alpha
            instruction-adapter: {path: "adapters/alpha/instructions.md", route: "Read {path} completely."}
          - id: beta
            instruction-adapter: {path: "adapters/beta/instructions.md", route: "Read {path} completely."}
          - id: gamma
            instruction-adapter: {path: "adapters/gamma/instructions.md", route: "Read {path} completely."}
      """
    And the repository contains:
      | path      | content               |
      | AGENTS.md | Canonical instruction |
    When I invoke the CLI with "harness|adapters|generate"
    Then the exit code is 0
    And the generated adapter at "adapters/alpha/instructions.md" contains "Read AGENTS.md completely."
    And the generated adapter at "adapters/beta/instructions.md" contains "Read AGENTS.md completely."
    And the generated adapter at "adapters/gamma/instructions.md" contains "Read AGENTS.md completely."
    When I invoke the CLI with "harness|adapters|validate"
    Then the exit code is 0

  Scenario: Four declared harness profiles generate and validate every adapter
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      harness:
        profiles:
          - id: alpha
            instruction-adapter: {path: "adapters/alpha/instructions.md", route: "Read {path} completely."}
          - id: beta
            instruction-adapter: {path: "adapters/beta/instructions.md", route: "Read {path} completely."}
          - id: gamma
            instruction-adapter: {path: "adapters/gamma/instructions.md", route: "Read {path} completely."}
          - id: delta
            instruction-adapter: {path: "adapters/delta/instructions.md", route: "Read {path} completely."}
      """
    And the repository contains:
      | path      | content               |
      | AGENTS.md | Canonical instruction |
    When I invoke the CLI with "harness|adapters|generate"
    Then the exit code is 0
    And the generated adapter at "adapters/alpha/instructions.md" contains "Read AGENTS.md completely."
    And the generated adapter at "adapters/beta/instructions.md" contains "Read AGENTS.md completely."
    And the generated adapter at "adapters/gamma/instructions.md" contains "Read AGENTS.md completely."
    And the generated adapter at "adapters/delta/instructions.md" contains "Read AGENTS.md completely."
    When I invoke the CLI with "harness|adapters|validate"
    Then the exit code is 0

  Scenario Outline: An empty harness profile roster refuses before adapter writes
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      harness:
        profiles: []
      """
    And the repository contains:
      | path                           | content               |
      | AGENTS.md                      | Canonical instruction |
      | adapters/alpha/instructions.md | Existing adapter      |
    When I invoke the CLI with "<command>"
    Then the exit code is 2
    And stderr contains "at least one adapter profile is required"
    And the repository is unchanged by the inspection

    Examples:
      | command                     |
      | harness\|adapters\|generate |
      | harness\|adapters\|validate |

  Scenario Outline: A profile without any native output refuses before adapter writes
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      harness:
        profiles:
          - id: alpha
      """
    And the repository contains:
      | path                           | content               |
      | AGENTS.md                      | Canonical instruction |
      | adapters/alpha/instructions.md | Existing adapter      |
    When I invoke the CLI with "<command>"
    Then the exit code is 2
    And stderr contains "declares no native adapter representation"
    And the repository is unchanged by the inspection

    Examples:
      | command                     |
      | harness\|adapters\|generate |
      | harness\|adapters\|validate |

  Scenario: Canonical adapters generate once and then become a deterministic no-op
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      harness:
        canonical:
          agents:
            name: name
            description: description
            tier: tier
            grants: capabilities
            denials: denies
            constraints: constraints
          skills:
            name: name
            description: description
        requirements:
          capabilities: [read]
          grants: [files-read]
          denials: [network]
          constraints: [offline]
          routes: [canonical-import]
          identities: [reviewer]
        profiles:
          - id: alpha
            supports:
              capabilities: [read]
              grants: [files-read]
              denials: [network]
              constraints: [offline]
              routes: [canonical-import]
              identities: [reviewer]
            agent-adapter: {path: "adapters/alpha/agents/{name}.md", format: front-matter, route-field: body, route: "Read {path} completely.", identity: {name: name, description: description}}
            skill-adapter: {path: "adapters/alpha/skills/{name}/SKILL.md", format: front-matter, route-field: body, route: "Read {path} completely.", identity: {name: name, description: description}}
          - id: beta
            supports:
              capabilities: [read]
              grants: [files-read]
              denials: [network]
              constraints: [offline]
              routes: [canonical-import]
              identities: [reviewer]
            agent-adapter: {path: "adapters/beta/agents/{name}.md", format: front-matter, route-field: body, route: "Read {path} completely.", identity: {name: name, description: description}}
            skill-adapter: {path: "adapters/beta/skills/{name}/SKILL.md", format: front-matter, route-field: body, route: "Read {path} completely.", identity: {name: name, description: description}}
          - id: gamma
            supports:
              capabilities: [read]
              grants: [files-read]
              denials: [network]
              constraints: [offline]
              routes: [canonical-import]
              identities: [reviewer]
            agent-adapter: {path: "adapters/gamma/agents/{name}.md", format: front-matter, route-field: body, route: "Read {path} completely.", identity: {name: name, description: description}}
            skill-adapter: {path: "adapters/gamma/skills/{name}/SKILL.md", format: front-matter, route-field: body, route: "Read {path} completely.", identity: {name: name, description: description}}
      """
    And the repository contains:
      | path                           | content               |
      | AGENTS.md                      | Canonical instruction |
      | .agents/agents/reviewer.md     | ---\nname: reviewer\ndescription: Review changes\ntier: plan\n---\nCanonical agent |
      | .agents/skills/review/SKILL.md | ---\nname: review\ndescription: Review: skill\n---\nCanonical skill   |
    When I invoke the CLI with "harness|adapters|generate"
    Then the exit code is 0
    And the last adapter generation changes the repository
    And the generated adapter at "adapters/alpha/skills/review/SKILL.md" contains "description: |-"
    When I invoke the CLI with "harness|adapters|generate"
    Then the exit code is 0
    And the last adapter generation makes no repository change
    And the two runs are byte-identical

  Scenario: Typed harness profiles render native agent and skill adapters
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      harness:
        canonical:
          agents: {name: name, description: description, tier: tier, grants: capabilities, denials: denies, constraints: constraints}
          skills: {name: name, description: description}
        requirements:
          capabilities: [read]
          grants: [files-read]
          denials: [network]
          constraints: [offline]
          routes: [canonical-import]
          identities: [reviewer]
        profiles:
          - id: alpha
            supports:
              capabilities: [read]
              grants: [files-read]
              denials: [network]
              constraints: [offline]
              routes: [canonical-import]
              identities: [reviewer]
            instruction-adapter:
              path: CLAUDE.md
              route: "@{path}"
            agent-adapter:
              path: adapters/alpha/agents/{name}.md
              format: front-matter
              route-field: body
              route: Read {path} completely.
              identity: {name: name, description: description}
            skill-adapter:
              path: adapters/alpha/skills/{name}/SKILL.md
              format: front-matter
              route-field: body
              route: Read {path} completely.
              identity: {name: name, description: description}
          - id: beta
            supports:
              capabilities: [read]
              grants: [files-read]
              denials: [network]
              constraints: [offline]
              routes: [canonical-import]
              identities: [reviewer]
            agent-adapter:
              path: adapters/beta/agents/{name}.toml
              format: toml
              route-field: developer_instructions
              route: Read {path} completely.
              identity: {name: name, description: description}
          - id: gamma
            supports:
              capabilities: [read]
              grants: [files-read]
              denials: [network]
              constraints: [offline]
              routes: [canonical-import]
              identities: [reviewer]
            agent-adapter:
              path: adapters/gamma/agents/{name}.md
              format: front-matter
              route-field: body
              route: Read {path} completely.
              identity: {description: description}
              fixed: {mode: subagent}
      """
    And the repository contains:
      | path                           | content                                           |
      | AGENTS.md                      | Canonical instruction                             |
      | .agents/agents/reviewer.md     | ---\nname: reviewer\ndescription: Review changes\ntier: plan\n---\nCanonical agent |
      | .agents/skills/review/SKILL.md | ---\nname: review\ndescription: Review skill\n---\nCanonical skill    |
      | adapters/gamma/opencode.json   | user-owned                                        |
    When I invoke the CLI with "harness|adapters|generate"
    Then the exit code is 0
    And the generated adapter at "adapters/alpha/agents/reviewer.md" contains "name: reviewer"
    And the generated adapter at "adapters/beta/agents/reviewer.toml" contains "developer_instructions ="
    And the generated adapter at "adapters/gamma/agents/reviewer.md" contains "mode: subagent"
    And the generated adapter at "adapters/alpha/skills/review/SKILL.md" contains "name: review"
    And the generated adapter at "CLAUDE.md" contains "@AGENTS.md"
    And the file "adapters/gamma/opencode.json" still contains "user-owned"

  Scenario: A canonical denial removes the member from every native adapter
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      harness:
        canonical:
          agents: {name: name, description: description, grants: requires, denials: denies, constraints: constraints}
        requirements:
          capabilities: [repo-read, repo-write]
          routes: [canonical-import]
          identities: [reviewer]
        profiles:
          - id: alpha
            supports: {capabilities: [repo-read, repo-write], routes: [canonical-import], identities: [reviewer]}
            agent-adapter:
              path: adapters/alpha/agents/{name}.md
              format: front-matter
              route-field: body
              route: Read {path} completely.
              identity: {name: name, description: description}
              translations:
                - {when: always, field: tools, members: [Read, Write, Edit]}
                - {when: denies, capability: repo-write, field: tools, absent-members: [Write, Edit]}
          - id: beta
            supports: {capabilities: [repo-read, repo-write], routes: [canonical-import], identities: [reviewer]}
            agent-adapter:
              path: adapters/beta/agents/{name}.md
              format: front-matter
              route-field: body
              route: Read {path} completely.
              identity: {name: name, description: description}
          - id: gamma
            supports: {capabilities: [repo-read, repo-write], routes: [canonical-import], identities: [reviewer]}
            agent-adapter:
              path: adapters/gamma/agents/{name}.md
              format: front-matter
              route-field: body
              route: Read {path} completely.
              identity: {name: name, description: description}
      """
    And the repository contains:
      | path                       | content                                                                                              |
      | AGENTS.md                  | Canonical instruction                                                                                |
      | .agents/agents/reviewer.md | ---\nname: reviewer\ndescription: Review changes\nrequires:\n  - repo-read\ndenies:\n  - repo-write\n---\nCanonical agent |
    When I invoke the CLI with "harness|adapters|generate"
    Then the exit code is 0
    And the generated adapter at "adapters/alpha/agents/reviewer.md" contains "tools: Read"
    And the generated adapter at "adapters/alpha/agents/reviewer.md" does not contain "Write"
    And the generated adapter at "adapters/alpha/agents/reviewer.md" does not contain "Edit"

  Scenario: An unrepresentable canonical requirement refuses before adapter generation
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      harness:
        canonical:
          agents: {name: name, description: description, tier: tier, grants: capabilities, denials: denies, constraints: constraints}
        requirements:
          capabilities: [write]
        profiles:
          - id: alpha
            supports: {capabilities: [write]}
            agent-adapter: {path: "adapters/alpha/agents/{name}.md", format: front-matter, route-field: body, route: "Read {path} completely."}
          - id: beta
            supports: {capabilities: []}
            agent-adapter: {path: "adapters/beta/agents/{name}.md", format: front-matter, route-field: body, route: "Read {path} completely."}
          - id: gamma
            supports: {capabilities: [write]}
            agent-adapter: {path: "adapters/gamma/agents/{name}.md", format: front-matter, route-field: body, route: "Read {path} completely."}
      """
    And the repository contains:
      | path                         | content               |
      | AGENTS.md                    | Canonical instruction |
      | .agents/agents/writer.md     | Canonical agent       |
      | .agents/skills/write/SKILL.md | Canonical skill      |
    When I invoke the CLI with "harness|adapters|generate"
    Then the exit code is 2
    And stderr contains "profile `beta` cannot represent required capability `write`"
    And the repository is unchanged by the inspection

  Scenario: Agent adapters render a declared canonical list
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      harness:
        canonical:
          agents: {name: name, description: description, grants: capabilities, denials: denies, constraints: constraints}
        profiles:
          - id: alpha
            agent-adapter:
              path: adapters/alpha/agents/{name}.md
              format: front-matter
              route-field: body
              route: Read {path} completely.
              identity: {name: name}
              lists: {skills: skills}
          - id: beta
            agent-adapter:
              path: adapters/beta/agents/{name}.toml
              format: toml
              route-field: developer_instructions
              route: Read {path} completely.
              identity: {name: name}
              lists: {preload: skills}
          - id: gamma
            agent-adapter:
              path: adapters/gamma/agents/{name}.md
              format: front-matter
              route-field: body
              route: Read {path} completely.
              identity: {name: name}
      """
    And the repository contains:
      | path                       | content                                                                                           |
      | AGENTS.md                  | Canonical instruction                                                                             |
      | .agents/agents/reviewer.md | ---\nname: reviewer\ndescription: Review changes\nskills:\n  - zeta-check\n  - alpha-check\n---\nCanonical agent |
      | .agents/agents/writer.md   | ---\nname: writer\ndescription: Write changes\n---\nCanonical agent                               |
    When I invoke the CLI with "harness|adapters|generate"
    Then the exit code is 0
    And the generated adapter at "adapters/alpha/agents/reviewer.md" is exactly:
      """
      ---
      name: reviewer
      skills:
        - zeta-check
        - alpha-check
      ---

      Read .agents/agents/reviewer.md completely.
      """
    And the generated adapter at "adapters/beta/agents/reviewer.toml" is exactly:
      """
      developer_instructions = "Read .agents/agents/reviewer.md completely."
      name = "reviewer"
      preload = ["zeta-check", "alpha-check"]
      """
    And the generated adapter at "adapters/alpha/agents/writer.md" does not contain "skills"

  Scenario: An adapter list naming a disallowed key refuses
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      harness:
        canonical:
          agents: {name: name, description: description, grants: capabilities, denials: denies, constraints: constraints}
        profiles:
          - id: alpha
            agent-adapter: {path: "adapters/alpha/agents/{name}.md", format: front-matter, route-field: body, route: "Read {path} completely.", lists: {tools: capabilities}}
          - id: beta
            agent-adapter: {path: "adapters/beta/agents/{name}.md", format: front-matter, route-field: body, route: "Read {path} completely."}
          - id: gamma
            agent-adapter: {path: "adapters/gamma/agents/{name}.md", format: front-matter, route-field: body, route: "Read {path} completely."}
      """
    And the repository contains:
      | path                       | content                                                                                 |
      | AGENTS.md                  | Canonical instruction                                                                   |
      | .agents/agents/reviewer.md | ---\nname: reviewer\ndescription: Review changes\ncapabilities:\n  - repository-read\n---\nCanonical agent |
    When I invoke the CLI with "harness|adapters|generate"
    Then the exit code is 2
    And stderr contains "unknown variant `capabilities`"
    And the repository is unchanged by the inspection

  Scenario: An adapter without lists renders unchanged
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      harness:
        canonical:
          agents: {name: name, description: description, grants: capabilities, denials: denies, constraints: constraints}
        profiles:
          - id: alpha
            agent-adapter: {path: "adapters/alpha/agents/{name}.md", format: front-matter, route-field: body, route: "Read {path} completely.", identity: {name: name, description: description}}
          - id: beta
            agent-adapter: {path: "adapters/beta/agents/{name}.toml", format: toml, route-field: developer_instructions, route: "Read {path} completely.", identity: {name: name, description: description}}
          - id: gamma
            agent-adapter: {path: "adapters/gamma/agents/{name}.md", format: front-matter, route-field: body, route: "Read {path} completely."}
      """
    And the repository contains:
      | path                       | content                                                                                 |
      | AGENTS.md                  | Canonical instruction                                                                   |
      | .agents/agents/reviewer.md | ---\nname: reviewer\ndescription: Review changes\nskills:\n  - zeta-check\n---\nCanonical agent |
    When I invoke the CLI with "harness|adapters|generate"
    Then the exit code is 0
    And the generated adapter at "adapters/alpha/agents/reviewer.md" is exactly:
      """
      ---
      description: Review changes
      name: reviewer
      ---

      Read .agents/agents/reviewer.md completely.
      """
    And the generated adapter at "adapters/beta/agents/reviewer.toml" is exactly:
      """
      description = "Review changes"
      developer_instructions = "Read .agents/agents/reviewer.md completely."
      name = "reviewer"
      """

  Scenario: A profile renders only its selected agents
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      harness:
        canonical:
          agents: {name: name, description: description, grants: capabilities, denials: denies, constraints: constraints}
        profiles:
          - id: alpha
            agent-adapter: {path: "adapters/alpha/agents/{name}.md", format: front-matter, route-field: body, route: "Read {path} completely.", identity: {name: name}, agents: [reviewer]}
          - id: beta
            agent-adapter: {path: "adapters/beta/agents/{name}.md", format: front-matter, route-field: body, route: "Read {path} completely.", identity: {name: name}}
          - id: gamma
            agent-adapter: {path: "adapters/gamma/agents/{name}.md", format: front-matter, route-field: body, route: "Read {path} completely.", identity: {name: name}}
      """
    And the repository contains:
      | path                       | content                                                             |
      | AGENTS.md                  | Canonical instruction                                               |
      | .agents/agents/reviewer.md | ---\nname: reviewer\ndescription: Review changes\n---\nCanonical agent |
      | .agents/agents/writer.md   | ---\nname: writer\ndescription: Write changes\n---\nCanonical agent    |
    When I invoke the CLI with "harness|adapters|generate"
    Then the exit code is 0
    And the generated adapter at "adapters/alpha/agents/reviewer.md" contains "name: reviewer"
    And no generated adapter exists at "adapters/alpha/agents/writer.md"
    And the generated adapter at "adapters/alpha/agents/catalog.json" does not contain "writer"
    And the generated adapter at "adapters/alpha/agents/provenance.json" does not contain "writer"
    And the generated adapter at "adapters/beta/agents/writer.md" contains "name: writer"

  Scenario: A selected agent without a canonical source refuses
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      harness:
        canonical:
          agents: {name: name, description: description, grants: capabilities, denials: denies, constraints: constraints}
        profiles:
          - id: alpha
            agent-adapter: {path: "adapters/alpha/agents/{name}.md", format: front-matter, route-field: body, route: "Read {path} completely.", agents: [reviewer, ghost]}
          - id: beta
            agent-adapter: {path: "adapters/beta/agents/{name}.md", format: front-matter, route-field: body, route: "Read {path} completely."}
          - id: gamma
            agent-adapter: {path: "adapters/gamma/agents/{name}.md", format: front-matter, route-field: body, route: "Read {path} completely."}
      """
    And the repository contains:
      | path                       | content                                                             |
      | AGENTS.md                  | Canonical instruction                                               |
      | .agents/agents/reviewer.md | ---\nname: reviewer\ndescription: Review changes\n---\nCanonical agent |
    When I invoke the CLI with "harness|adapters|generate"
    Then the exit code is 2
    And stderr contains "profile `alpha` selects agent `ghost` with no canonical source"
    And the repository is unchanged by the inspection

  Scenario: A file outside the selection is stale
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      harness:
        canonical:
          agents: {name: name, description: description, grants: capabilities, denials: denies, constraints: constraints}
        profiles:
          - id: alpha
            agent-adapter: {path: "adapters/alpha/agents/{name}.md", format: front-matter, route-field: body, route: "Read {path} completely.", agents: [reviewer]}
          - id: beta
            agent-adapter: {path: "adapters/beta/agents/{name}.md", format: front-matter, route-field: body, route: "Read {path} completely."}
          - id: gamma
            agent-adapter: {path: "adapters/gamma/agents/{name}.md", format: front-matter, route-field: body, route: "Read {path} completely."}
      """
    And the repository contains:
      | path                            | content                                                             |
      | AGENTS.md                       | Canonical instruction                                               |
      | .agents/agents/reviewer.md      | ---\nname: reviewer\ndescription: Review changes\n---\nCanonical agent |
      | .agents/agents/writer.md        | ---\nname: writer\ndescription: Write changes\n---\nCanonical agent    |
      | adapters/alpha/agents/writer.md | Previously generated adapter                                        |
    When I invoke the CLI with "harness|adapters|validate"
    Then the exit code is 1
    And stderr contains "adapters/alpha/agents/writer.md: stale-adapter"

  Scenario: An agent without a tier is refused
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      harness:
        canonical:
          agents: {name: name, description: description, tier: tier, grants: capabilities, denials: denies, constraints: constraints}
        profiles:
          - id: alpha
            agent-adapter: {path: "adapters/alpha/agents/{name}.md", format: front-matter, route-field: body, route: "Read {path} completely.", identity: {name: name}, tier-fields: {model: model, effort: effort}}
            tiers: {plan: {model: grand, effort: high}}
          - id: beta
            agent-adapter: {path: "adapters/beta/agents/{name}.md", format: front-matter, route-field: body, route: "Read {path} completely."}
          - id: gamma
            agent-adapter: {path: "adapters/gamma/agents/{name}.md", format: front-matter, route-field: body, route: "Read {path} completely."}
      """
    And the repository contains:
      | path                       | content                                                             |
      | AGENTS.md                  | Canonical instruction                                               |
      | .agents/agents/reviewer.md | ---\nname: reviewer\ndescription: Review changes\n---\nCanonical agent |
    When I invoke the CLI with "harness|adapters|validate|--output|json"
    Then the exit code is 2
    And stderr contains "rhino.harness.refused"
    And stderr contains "harness-tier-missing"
    And stderr contains "canonical agent `.agents/agents/reviewer.md` declares no tier"

  Scenario: A tier the profile does not declare is refused
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      harness:
        canonical:
          agents: {name: name, description: description, tier: tier, grants: capabilities, denials: denies, constraints: constraints}
        profiles:
          - id: alpha
            agent-adapter: {path: "adapters/alpha/agents/{name}.md", format: front-matter, route-field: body, route: "Read {path} completely.", identity: {name: name}, tier-fields: {model: model, effort: effort}}
            tiers: {plan: {model: grand, effort: high}, execution: {model: steady, effort: medium}}
          - id: beta
            agent-adapter: {path: "adapters/beta/agents/{name}.md", format: front-matter, route-field: body, route: "Read {path} completely."}
          - id: gamma
            agent-adapter: {path: "adapters/gamma/agents/{name}.md", format: front-matter, route-field: body, route: "Read {path} completely."}
      """
    And the repository contains:
      | path                     | content                                                                    |
      | AGENTS.md                | Canonical instruction                                                      |
      | .agents/agents/runner.md | ---\nname: runner\ndescription: Run checks\ntier: fast\n---\nCanonical agent |
    When I invoke the CLI with "harness|adapters|validate|--output|json"
    Then the exit code is 2
    And stderr contains "rhino.harness.refused"
    And stderr contains "harness-tier-undeclared"
    And stderr contains "profile `alpha` declares no tier `fast` for canonical agent `.agents/agents/runner.md`"

  Scenario: A tier mapping that pins a model without an effort is refused
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      harness:
        canonical:
          agents: {name: name, description: description, tier: tier, grants: capabilities, denials: denies, constraints: constraints}
        profiles:
          - id: alpha
            agent-adapter: {path: "adapters/alpha/agents/{name}.md", format: front-matter, route-field: body, route: "Read {path} completely.", identity: {name: name}, tier-fields: {model: model, effort: effort}}
            tiers: {fast: {model: luna}}
          - id: beta
            agent-adapter: {path: "adapters/beta/agents/{name}.md", format: front-matter, route-field: body, route: "Read {path} completely."}
          - id: gamma
            agent-adapter: {path: "adapters/gamma/agents/{name}.md", format: front-matter, route-field: body, route: "Read {path} completely."}
      """
    And the repository contains:
      | path                     | content                                                                    |
      | AGENTS.md                | Canonical instruction                                                      |
      | .agents/agents/runner.md | ---\nname: runner\ndescription: Run checks\ntier: fast\n---\nCanonical agent |
    When I invoke the CLI with "harness|adapters|validate"
    Then the exit code is 2
    And stderr contains "harness.profiles.alpha.tiers.fast"
    And stderr contains "pins both or neither"

  Scenario: An explicitly empty tier renders only the profile's empty-tier fields
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      harness:
        canonical:
          agents: {name: name, description: description, tier: tier, grants: capabilities, denials: denies, constraints: constraints}
        profiles:
          - id: alpha
            agent-adapter: {path: "adapters/alpha/agents/{name}.md", format: front-matter, route-field: body, route: "Read {path} completely.", identity: {name: name}, tier-fields: {model: model, effort: effort}, empty-tier: {model: inherit}}
            tiers: {plan: {}}
          - id: beta
            agent-adapter: {path: "adapters/beta/agents/{name}.md", format: front-matter, route-field: body, route: "Read {path} completely."}
          - id: gamma
            agent-adapter: {path: "adapters/gamma/agents/{name}.md", format: front-matter, route-field: body, route: "Read {path} completely."}
      """
    And the repository contains:
      | path                      | content                                                                      |
      | AGENTS.md                 | Canonical instruction                                                        |
      | .agents/agents/planner.md | ---\nname: planner\ndescription: Plan changes\ntier: plan\n---\nCanonical agent |
    When I invoke the CLI with "harness|adapters|generate"
    Then the exit code is 0
    And the generated adapter at "adapters/alpha/agents/planner.md" is exactly:
      """
      ---
      model: inherit
      name: planner
      ---

      Read .agents/agents/planner.md completely.
      """

  Scenario: An explicitly empty tier renders no tier field when its profile declares no empty-tier fields
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      harness:
        canonical:
          agents: {name: name, description: description, tier: tier, grants: capabilities, denials: denies, constraints: constraints}
        profiles:
          - id: alpha
            agent-adapter: {path: "adapters/alpha/agents/{name}.md", format: front-matter, route-field: body, route: "Read {path} completely.", identity: {name: name}, tier-fields: {model: model, effort: effort}}
            tiers: {plan: {}}
          - id: beta
            agent-adapter: {path: "adapters/beta/agents/{name}.md", format: front-matter, route-field: body, route: "Read {path} completely."}
          - id: gamma
            agent-adapter: {path: "adapters/gamma/agents/{name}.md", format: front-matter, route-field: body, route: "Read {path} completely."}
      """
    And the repository contains:
      | path                      | content                                                                      |
      | AGENTS.md                 | Canonical instruction                                                        |
      | .agents/agents/planner.md | ---\nname: planner\ndescription: Plan changes\ntier: plan\n---\nCanonical agent |
    When I invoke the CLI with "harness|adapters|generate"
    Then the exit code is 0
    And the generated adapter at "adapters/alpha/agents/planner.md" is exactly:
      """
      ---
      name: planner
      ---

      Read .agents/agents/planner.md completely.
      """

  Scenario: A pinned fast tier renders model and effort
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      harness:
        canonical:
          agents: {name: name, description: description, tier: tier, grants: capabilities, denials: denies, constraints: constraints}
        profiles:
          - id: alpha
            agent-adapter: {path: "adapters/alpha/agents/{name}.md", format: front-matter, route-field: body, route: "Read {path} completely.", identity: {name: name}, tier-fields: {model: model, effort: effort}, empty-tier: {model: inherit}}
            tiers: {plan: {}, fast: {model: luna, effort: xhigh}}
          - id: beta
            agent-adapter: {path: "adapters/beta/agents/{name}.md", format: front-matter, route-field: body, route: "Read {path} completely."}
          - id: gamma
            agent-adapter: {path: "adapters/gamma/agents/{name}.md", format: front-matter, route-field: body, route: "Read {path} completely."}
      """
    And the repository contains:
      | path                     | content                                                                    |
      | AGENTS.md                | Canonical instruction                                                      |
      | .agents/agents/runner.md | ---\nname: runner\ndescription: Run checks\ntier: fast\n---\nCanonical agent |
    When I invoke the CLI with "harness|adapters|generate"
    Then the exit code is 0
    And the generated adapter at "adapters/alpha/agents/runner.md" is exactly:
      """
      ---
      effort: xhigh
      model: luna
      name: runner
      ---

      Read .agents/agents/runner.md completely.
      """

  Scenario: A resolving tier renders the newest matching model
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      harness:
        canonical:
          agents: {name: name, description: description, tier: tier, grants: capabilities, denials: denies, constraints: constraints}
        profiles:
          - id: alpha
            agent-adapter: {path: "adapters/alpha/agents/{name}.md", format: front-matter, route-field: body, route: "Read {path} completely.", identity: {name: name}, tier-fields: {model: model, effort: effort}}
            tiers:
              fast:
                model-resolve: {command: [models/list-models.sh], pattern: "m-*-x", fallback: m-0-x}
                effort: high
          - id: beta
            agent-adapter: {path: "adapters/beta/agents/{name}.md", format: front-matter, route-field: body, route: "Read {path} completely."}
          - id: gamma
            agent-adapter: {path: "adapters/gamma/agents/{name}.md", format: front-matter, route-field: body, route: "Read {path} completely."}
      """
    And the repository contains:
      | path                     | content                                                                    |
      | AGENTS.md                | Canonical instruction                                                      |
      | .agents/agents/runner.md | ---\nname: runner\ndescription: Run checks\ntier: fast\n---\nCanonical agent |
    And the model command "list-models" prints:
      """
      m-1-x m-2-x m-1.5-x
      """
    When I invoke the CLI with "harness|adapters|generate"
    Then the exit code is 0
    And the model command "list-models" was started
    And the generated adapter at "adapters/alpha/agents/runner.md" contains "model: m-2-x"
    And the generated adapter at "adapters/alpha/agents/provenance.json" contains "m-2-x"

  Scenario: A resolving tier finds model slugs inside compact JSON output
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      harness:
        canonical:
          agents: {name: name, description: description, tier: tier, grants: capabilities, denials: denies, constraints: constraints}
        profiles:
          - id: alpha
            agent-adapter: {path: "adapters/alpha/agents/{name}.md", format: front-matter, route-field: body, route: "Read {path} completely.", identity: {name: name}, tier-fields: {model: model, effort: effort}}
            tiers:
              fast:
                model-resolve: {command: [models/list-models.sh], pattern: "m-*-x", fallback: m-0-x}
                effort: high
          - id: beta
            agent-adapter: {path: "adapters/beta/agents/{name}.md", format: front-matter, route-field: body, route: "Read {path} completely."}
          - id: gamma
            agent-adapter: {path: "adapters/gamma/agents/{name}.md", format: front-matter, route-field: body, route: "Read {path} completely."}
      """
    And the repository contains:
      | path                     | content                                                                    |
      | AGENTS.md                | Canonical instruction                                                      |
      | .agents/agents/runner.md | ---\nname: runner\ndescription: Run checks\ntier: fast\n---\nCanonical agent |
    And the model command "list-models" prints:
      """
      {"models":[{"slug":"m-1-x"},{"slug":"m-2-x"}]}
      """
    When I invoke the CLI with "harness|adapters|generate"
    Then the exit code is 0
    And the generated adapter at "adapters/alpha/agents/runner.md" contains "model: m-2-x"

  Scenario: A resolving tier falls back to the last resolved model without failing
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      harness:
        canonical:
          agents: {name: name, description: description, tier: tier, grants: capabilities, denials: denies, constraints: constraints}
        profiles:
          - id: alpha
            agent-adapter: {path: "adapters/alpha/agents/{name}.md", format: front-matter, route-field: body, route: "Read {path} completely.", identity: {name: name}, tier-fields: {model: model, effort: effort}}
            tiers:
              fast:
                model-resolve: {command: [models/list-models.sh], pattern: "m-*-x", fallback: m-0-x}
                effort: high
          - id: beta
            agent-adapter: {path: "adapters/beta/agents/{name}.md", format: front-matter, route-field: body, route: "Read {path} completely."}
          - id: gamma
            agent-adapter: {path: "adapters/gamma/agents/{name}.md", format: front-matter, route-field: body, route: "Read {path} completely."}
      """
    And the repository contains:
      | path                     | content                                                                    |
      | AGENTS.md                | Canonical instruction                                                      |
      | .agents/agents/runner.md | ---\nname: runner\ndescription: Run checks\ntier: fast\n---\nCanonical agent |
    And the model command "list-models" prints:
      """
      m-2-x
      """
    When I invoke the CLI with "harness|adapters|generate"
    Then the exit code is 0
    Given the model command "list-models" cannot be started
    When I invoke the CLI with "harness|adapters|generate"
    Then the exit code is 0
    And stderr contains "warning"
    And stderr contains "m-2-x"
    And the generated adapter at "adapters/alpha/agents/runner.md" contains "model: m-2-x"

  Scenario: A tier whose model never resolves uses its declared fallback model
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      harness:
        canonical:
          agents: {name: name, description: description, tier: tier, grants: capabilities, denials: denies, constraints: constraints}
        profiles:
          - id: alpha
            agent-adapter: {path: "adapters/alpha/agents/{name}.md", format: front-matter, route-field: body, route: "Read {path} completely.", identity: {name: name}, tier-fields: {model: model, effort: effort}}
            tiers:
              fast:
                model-resolve: {command: [models/list-models.sh], pattern: "m-*-x", fallback: m-0-x}
                effort: high
          - id: beta
            agent-adapter: {path: "adapters/beta/agents/{name}.md", format: front-matter, route-field: body, route: "Read {path} completely."}
          - id: gamma
            agent-adapter: {path: "adapters/gamma/agents/{name}.md", format: front-matter, route-field: body, route: "Read {path} completely."}
      """
    And the repository contains:
      | path                     | content                                                                    |
      | AGENTS.md                | Canonical instruction                                                      |
      | .agents/agents/runner.md | ---\nname: runner\ndescription: Run checks\ntier: fast\n---\nCanonical agent |
    And the model command "list-models" cannot be started
    When I invoke the CLI with "harness|adapters|generate"
    Then the exit code is 0
    And stderr contains "warning"
    And stderr contains "m-0-x"
    And the generated adapter at "adapters/alpha/agents/runner.md" contains "model: m-0-x"

  Scenario: Harness validation starts no model command
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      harness:
        canonical:
          agents: {name: name, description: description, tier: tier, grants: capabilities, denials: denies, constraints: constraints}
        profiles:
          - id: alpha
            agent-adapter: {path: "adapters/alpha/agents/{name}.md", format: front-matter, route-field: body, route: "Read {path} completely.", identity: {name: name}, tier-fields: {model: model, effort: effort}}
            tiers:
              fast:
                model-resolve: {command: [models/list-models.sh], pattern: "m-*-x", fallback: m-0-x}
                effort: high
          - id: beta
            agent-adapter: {path: "adapters/beta/agents/{name}.md", format: front-matter, route-field: body, route: "Read {path} completely."}
          - id: gamma
            agent-adapter: {path: "adapters/gamma/agents/{name}.md", format: front-matter, route-field: body, route: "Read {path} completely."}
      """
    And the repository contains:
      | path                     | content                                                                    |
      | AGENTS.md                | Canonical instruction                                                      |
      | .agents/agents/runner.md | ---\nname: runner\ndescription: Run checks\ntier: fast\n---\nCanonical agent |
    And the model command "list-models" prints:
      """
      m-2-x
      """
    When I invoke the CLI with "harness|adapters|generate"
    Then the exit code is 0
    Given the model command "list-models" prints:
      """
      m-3-x
      """
    When I invoke the CLI with "harness|adapters|validate"
    Then the exit code is 0
    And the model command "list-models" was not started

  Scenario: A declared dispatch list renders as one native tools member
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      harness:
        canonical:
          agents: {name: name, description: description, grants: capabilities, denials: denies, constraints: constraints, dispatches: dispatches}
        profiles:
          - id: alpha
            agent-adapter:
              path: adapters/alpha/agents/{name}.md
              format: front-matter
              route-field: body
              route: Read {path} completely.
              identity: {name: name}
              dispatches: {field: tools, format: "Agent({names})"}
              translations:
                - {when: always, field: tools, members: [Read]}
          - id: beta
            agent-adapter: {path: "adapters/beta/agents/{name}.md", format: front-matter, route-field: body, route: "Read {path} completely."}
          - id: gamma
            agent-adapter: {path: "adapters/gamma/agents/{name}.md", format: front-matter, route-field: body, route: "Read {path} completely."}
      """
    And the repository contains:
      | path                     | content                                                                                          |
      | AGENTS.md                | Canonical instruction                                                                            |
      | .agents/agents/lead.md   | ---\nname: lead\ndescription: Lead changes\ndispatches:\n  - writer\n  - tester\n---\nCanonical agent |
      | .agents/agents/writer.md | ---\nname: writer\ndescription: Write changes\n---\nCanonical agent                              |
      | .agents/agents/tester.md | ---\nname: tester\ndescription: Test changes\n---\nCanonical agent                               |
    When I invoke the CLI with "harness|adapters|generate"
    Then the exit code is 0
    And the generated adapter at "adapters/alpha/agents/lead.md" is exactly:
      """
      ---
      name: lead
      tools: |-
        Read, Agent(writer, tester)
      ---

      Read .agents/agents/lead.md completely.
      """

  Scenario: A declared dispatch list renders as a native allow map
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      harness:
        canonical:
          agents: {name: name, description: description, grants: capabilities, denials: denies, constraints: constraints, dispatches: dispatches}
        profiles:
          - id: alpha
            agent-adapter: {path: "adapters/alpha/agents/{name}.md", format: front-matter, route-field: body, route: "Read {path} completely."}
          - id: beta
            agent-adapter: {path: "adapters/beta/agents/{name}.md", format: front-matter, route-field: body, route: "Read {path} completely."}
          - id: gamma
            agent-adapter:
              path: adapters/gamma/agents/{name}.md
              format: front-matter
              route-field: body
              route: Read {path} completely.
              identity: {name: name}
              dispatches: {field: permission.task, format: allow-map}
              translations:
                - {when: always, field: permission, entries: {read: allow}}
      """
    And the repository contains:
      | path                     | content                                                                                          |
      | AGENTS.md                | Canonical instruction                                                                            |
      | .agents/agents/lead.md   | ---\nname: lead\ndescription: Lead changes\ndispatches:\n  - writer\n  - tester\n---\nCanonical agent |
      | .agents/agents/writer.md | ---\nname: writer\ndescription: Write changes\n---\nCanonical agent                              |
      | .agents/agents/tester.md | ---\nname: tester\ndescription: Test changes\n---\nCanonical agent                               |
    When I invoke the CLI with "harness|adapters|generate"
    Then the exit code is 0
    And the generated adapter at "adapters/gamma/agents/lead.md" is exactly:
      """
      ---
      name: lead
      permission:
        read: allow
        task:
          "*": deny
          tester: allow
          writer: allow
      ---

      Read .agents/agents/lead.md completely.
      """

  Scenario: A profile without a dispatches key renders nothing for the list
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      harness:
        canonical:
          agents: {name: name, description: description, grants: capabilities, denials: denies, constraints: constraints, dispatches: dispatches}
        profiles:
          - id: alpha
            agent-adapter: {path: "adapters/alpha/agents/{name}.md", format: front-matter, route-field: body, route: "Read {path} completely.", identity: {name: name}, dispatches: {field: tools, format: "Agent({names})"}}
          - id: beta
            agent-adapter: {path: "adapters/beta/agents/{name}.toml", format: toml, route-field: developer_instructions, route: "Read {path} completely.", identity: {name: name}}
          - id: gamma
            agent-adapter: {path: "adapters/gamma/agents/{name}.md", format: front-matter, route-field: body, route: "Read {path} completely."}
      """
    And the repository contains:
      | path                     | content                                                                                          |
      | AGENTS.md                | Canonical instruction                                                                            |
      | .agents/agents/lead.md   | ---\nname: lead\ndescription: Lead changes\ndispatches:\n  - writer\n---\nCanonical agent       |
      | .agents/agents/writer.md | ---\nname: writer\ndescription: Write changes\n---\nCanonical agent                              |
    When I invoke the CLI with "harness|adapters|generate"
    Then the exit code is 0
    And the generated adapter at "adapters/beta/agents/lead.toml" is exactly:
      """
      developer_instructions = "Read .agents/agents/lead.md completely."
      name = "lead"
      """

  Scenario: An agent without a dispatch list receives the conditional entries
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      harness:
        canonical:
          agents: {name: name, description: description, grants: capabilities, denials: denies, constraints: constraints, dispatches: dispatches}
        profiles:
          - id: alpha
            agent-adapter: {path: "adapters/alpha/agents/{name}.md", format: front-matter, route-field: body, route: "Read {path} completely."}
          - id: beta
            agent-adapter: {path: "adapters/beta/agents/{name}.md", format: front-matter, route-field: body, route: "Read {path} completely."}
          - id: gamma
            agent-adapter:
              path: adapters/gamma/agents/{name}.md
              format: front-matter
              route-field: body
              route: Read {path} completely.
              identity: {name: name}
              translations:
                - {when: no-dispatches, field: permission, entries: {task: deny}}
      """
    And the repository contains:
      | path                     | content                                                             |
      | AGENTS.md                | Canonical instruction                                               |
      | .agents/agents/writer.md | ---\nname: writer\ndescription: Write changes\n---\nCanonical agent |
    When I invoke the CLI with "harness|adapters|generate"
    Then the exit code is 0
    And the generated adapter at "adapters/gamma/agents/writer.md" is exactly:
      """
      ---
      name: writer
      permission:
        task: deny
      ---

      Read .agents/agents/writer.md completely.
      """

  Scenario: An agent with a dispatch list does not receive them
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      harness:
        canonical:
          agents: {name: name, description: description, grants: capabilities, denials: denies, constraints: constraints, dispatches: dispatches}
        profiles:
          - id: alpha
            agent-adapter: {path: "adapters/alpha/agents/{name}.md", format: front-matter, route-field: body, route: "Read {path} completely."}
          - id: beta
            agent-adapter: {path: "adapters/beta/agents/{name}.md", format: front-matter, route-field: body, route: "Read {path} completely."}
          - id: gamma
            agent-adapter:
              path: adapters/gamma/agents/{name}.md
              format: front-matter
              route-field: body
              route: Read {path} completely.
              identity: {name: name}
              dispatches: {field: permission.task, format: allow-map}
              translations:
                - {when: no-dispatches, field: permission, entries: {task: deny}}
      """
    And the repository contains:
      | path                     | content                                                                              |
      | AGENTS.md                | Canonical instruction                                                                |
      | .agents/agents/lead.md   | ---\nname: lead\ndescription: Lead changes\ndispatches:\n  - writer\n---\nCanonical agent |
      | .agents/agents/writer.md | ---\nname: writer\ndescription: Write changes\n---\nCanonical agent                  |
    When I invoke the CLI with "harness|adapters|generate"
    Then the exit code is 0
    And the generated adapter at "adapters/gamma/agents/lead.md" is exactly:
      """
      ---
      name: lead
      permission:
        task:
          "*": deny
          writer: allow
      ---

      Read .agents/agents/lead.md completely.
      """

  Scenario: A conditional translation that names a capability is refused
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      harness:
        canonical:
          agents: {name: name, description: description, grants: capabilities, denials: denies, constraints: constraints}
        profiles:
          - id: alpha
            agent-adapter: {path: "adapters/alpha/agents/{name}.md", format: front-matter, route-field: body, route: "Read {path} completely."}
          - id: beta
            agent-adapter: {path: "adapters/beta/agents/{name}.md", format: front-matter, route-field: body, route: "Read {path} completely."}
          - id: gamma
            agent-adapter:
              path: adapters/gamma/agents/{name}.md
              format: front-matter
              route-field: body
              route: Read {path} completely.
              translations:
                - {when: no-dispatches, capability: shell, field: permission, entries: {task: deny}}
      """
    And the repository contains:
      | path                     | content                                                             |
      | AGENTS.md                | Canonical instruction                                               |
      | .agents/agents/writer.md | ---\nname: writer\ndescription: Write changes\n---\nCanonical agent |
    When I invoke the CLI with "harness|adapters|validate"
    Then the exit code is 2
    And stderr contains "profile `gamma` has an invalid capability translation"

  Scenario: A bare spawn member on an agent without a list is refused
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      harness:
        canonical:
          agents: {name: name, description: description, grants: capabilities, denials: denies, constraints: constraints, dispatches: dispatches}
        profiles:
          - id: alpha
            agent-adapter:
              path: adapters/alpha/agents/{name}.md
              format: front-matter
              route-field: body
              route: Read {path} completely.
              identity: {name: name}
              dispatches: {field: tools, format: "Agent({names})"}
              translations:
                - {when: requires, capability: subagent, field: tools, members: [Agent]}
          - id: beta
            agent-adapter: {path: "adapters/beta/agents/{name}.md", format: front-matter, route-field: body, route: "Read {path} completely."}
          - id: gamma
            agent-adapter: {path: "adapters/gamma/agents/{name}.md", format: front-matter, route-field: body, route: "Read {path} completely."}
      """
    And the repository contains:
      | path                     | content                                                                                  |
      | AGENTS.md                | Canonical instruction                                                                    |
      | .agents/agents/helper.md | ---\nname: helper\ndescription: Help changes\ncapabilities:\n  - subagent\n---\nCanonical agent |
    When I invoke the CLI with "harness|adapters|validate"
    Then the exit code is 2
    And stderr contains "harness-dispatch-unscoped"
    And stderr contains ".agents/agents/helper.md"

  Scenario: A bare spawn member beside a scoped list is refused
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      harness:
        canonical:
          agents: {name: name, description: description, grants: capabilities, denials: denies, constraints: constraints, dispatches: dispatches}
        profiles:
          - id: alpha
            agent-adapter:
              path: adapters/alpha/agents/{name}.md
              format: front-matter
              route-field: body
              route: Read {path} completely.
              identity: {name: name}
              dispatches: {field: tools, format: "Agent({names})"}
              translations:
                - {when: requires, capability: subagent, field: tools, members: [Agent]}
          - id: beta
            agent-adapter: {path: "adapters/beta/agents/{name}.md", format: front-matter, route-field: body, route: "Read {path} completely."}
          - id: gamma
            agent-adapter: {path: "adapters/gamma/agents/{name}.md", format: front-matter, route-field: body, route: "Read {path} completely."}
      """
    And the repository contains:
      | path                     | content                                                                                                         |
      | AGENTS.md                | Canonical instruction                                                                                           |
      | .agents/agents/lead.md   | ---\nname: lead\ndescription: Lead changes\ncapabilities:\n  - subagent\ndispatches:\n  - writer\n---\nCanonical agent |
      | .agents/agents/writer.md | ---\nname: writer\ndescription: Write changes\n---\nCanonical agent                                             |
    When I invoke the CLI with "harness|adapters|validate"
    Then the exit code is 2
    And stderr contains "harness-dispatch-unscoped"
    And stderr contains ".agents/agents/lead.md"

  Scenario: A scoped list alone passes
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      harness:
        canonical:
          agents: {name: name, description: description, grants: capabilities, denials: denies, constraints: constraints, dispatches: dispatches}
        profiles:
          - id: alpha
            agent-adapter:
              path: adapters/alpha/agents/{name}.md
              format: front-matter
              route-field: body
              route: Read {path} completely.
              identity: {name: name}
              dispatches: {field: tools, format: "Agent({names})"}
          - id: beta
            agent-adapter: {path: "adapters/beta/agents/{name}.md", format: front-matter, route-field: body, route: "Read {path} completely."}
          - id: gamma
            agent-adapter: {path: "adapters/gamma/agents/{name}.md", format: front-matter, route-field: body, route: "Read {path} completely."}
      """
    And the repository contains:
      | path                     | content                                                                              |
      | AGENTS.md                | Canonical instruction                                                                |
      | .agents/agents/lead.md   | ---\nname: lead\ndescription: Lead changes\ndispatches:\n  - writer\n---\nCanonical agent |
      | .agents/agents/writer.md | ---\nname: writer\ndescription: Write changes\n---\nCanonical agent                  |
    When I invoke the CLI with "harness|adapters|generate"
    Then the exit code is 0
    When I invoke the CLI with "harness|adapters|validate"
    Then the exit code is 0
    And the generated adapter at "adapters/alpha/agents/lead.md" contains "Agent(writer)"

  # Behaviour: RB-35
  Scenario: An agent's dispatch list passes metadata validation
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      policies:
        markdown:
          metadata:
            surfaces:
              - glob: ".agents/agents/*.md"
                schema: agent
      """
    And the repository contains:
      | path                   | content |
      | .agents/agents/lead.md | ---\nname: lead\ndescription: Leads the work by dispatching each part to a teammate.\nwhen_to_use: >-\n  Use when a goal spans several agents and needs one coordinator.\ntier: plan\ncapabilities:\n  - repository-read\nconstraints:\n  - inline-result-only\ndispatches:\n  - writer\n  - tester\n---\nCanonical agent |
    When I run the "metadata" validator
    Then the exit code is 0

  # Behaviour: RB-18
  Scenario: Harness adapter validation reports a generated marker no adapter writes
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      harness:
        canonical:
          agents: {name: name, description: description, grants: capabilities, denials: denies, constraints: constraints}
        marker-surfaces: [".codex/config.toml"]
        profiles:
          - id: alpha
            agent-adapter: {path: "adapters/alpha/agents/{name}.md", format: front-matter, route-field: body, route: "Read {path} completely.", identity: {name: name}}
          - id: beta
            agent-adapter: {path: "adapters/beta/agents/{name}.md", format: front-matter, route-field: body, route: "Read {path} completely."}
          - id: gamma
            agent-adapter: {path: "adapters/gamma/agents/{name}.md", format: front-matter, route-field: body, route: "Read {path} completely."}
      """
    And the repository contains:
      | path                       | content                                                             |
      | AGENTS.md                  | Canonical instruction                                               |
      | .agents/agents/reviewer.md | ---\nname: reviewer\ndescription: Review changes\n---\nCanonical agent |
      | .codex/config.toml         | [agents]\n# Rhino generated: codex agents\n                         |
    When I invoke the CLI with "harness|adapters|validate"
    Then the exit code is 1
    And stderr contains ".codex/config.toml: stale-marker"

  # Behaviour: RB-19
  Scenario: Harness adapter generation writes its adapters and refuses a generated marker it does not own
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      harness:
        canonical:
          agents: {name: name, description: description, grants: capabilities, denials: denies, constraints: constraints}
        marker-surfaces: [".codex/config.toml"]
        profiles:
          - id: alpha
            agent-adapter: {path: "adapters/alpha/agents/{name}.md", format: front-matter, route-field: body, route: "Read {path} completely.", identity: {name: name}}
          - id: beta
            agent-adapter: {path: "adapters/beta/agents/{name}.md", format: front-matter, route-field: body, route: "Read {path} completely."}
          - id: gamma
            agent-adapter: {path: "adapters/gamma/agents/{name}.md", format: front-matter, route-field: body, route: "Read {path} completely."}
      """
    And the repository contains:
      | path                       | content                                                             |
      | AGENTS.md                  | Canonical instruction                                               |
      | .agents/agents/reviewer.md | ---\nname: reviewer\ndescription: Review changes\n---\nCanonical agent |
      | .codex/config.toml         | [agents]\n# Rhino generated: codex agents\n                         |
    When I invoke the CLI with "harness|adapters|generate"
    Then the exit code is 2
    And stderr contains ".codex/config.toml: stale-marker"
    And the generated adapter at "adapters/alpha/agents/reviewer.md" contains "name: reviewer"

  Scenario: Harness adapter generation refuses a generated marker it does not own under the harness code
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      harness:
        canonical:
          agents: {name: name, description: description, grants: capabilities, denials: denies, constraints: constraints}
        marker-surfaces: [".codex/config.toml"]
        profiles:
          - id: alpha
            agent-adapter: {path: "adapters/alpha/agents/{name}.md", format: front-matter, route-field: body, route: "Read {path} completely.", identity: {name: name}}
          - id: beta
            agent-adapter: {path: "adapters/beta/agents/{name}.md", format: front-matter, route-field: body, route: "Read {path} completely."}
          - id: gamma
            agent-adapter: {path: "adapters/gamma/agents/{name}.md", format: front-matter, route-field: body, route: "Read {path} completely."}
      """
    And the repository contains:
      | path                       | content                                                             |
      | AGENTS.md                  | Canonical instruction                                               |
      | .agents/agents/reviewer.md | ---\nname: reviewer\ndescription: Review changes\n---\nCanonical agent |
      | .codex/config.toml         | [agents]\n# Rhino generated: codex agents\n                         |
    When I invoke the CLI with "harness|adapters|generate|--output|json"
    Then the exit code is 2
    And stderr contains "rhino.harness.refused"
    And stderr contains ".codex/config.toml: stale-marker"

  Scenario: A native-shaped agent adapter path generates and validates
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      harness:
        canonical:
          agents: {name: name, description: description, grants: capabilities, denials: denies, constraints: constraints}
        profiles:
          - id: muse
            agent-adapter: {path: ".agents/agents/{name}/AGENT.md", format: front-matter, route-field: body, route: "Read {path} completely.", identity: {name: name, description: description}}
      """
    And the repository contains:
      | path                       | content                                                                 |
      | AGENTS.md                  | Canonical instruction                                                   |
      | .agents/agents/reviewer.md | ---\nname: reviewer\ndescription: Review changes\n---\nCanonical agent |
    When I invoke the CLI with "harness|adapters|generate"
    Then the exit code is 0
    And the generated adapter at ".agents/agents/reviewer/AGENT.md" contains "Read .agents/agents/reviewer.md completely."
    When I invoke the CLI with "harness|adapters|validate"
    Then the exit code is 0

  Scenario: A flat agent adapter path under the canonical tree refuses validation
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      harness:
        canonical:
          agents: {name: name, description: description, grants: capabilities, denials: denies, constraints: constraints}
        profiles:
          - id: muse
            agent-adapter: {path: ".agents/agents/{name}.md", format: front-matter, route-field: body, route: "Read {path} completely.", identity: {name: name, description: description}}
      """
    And the repository contains:
      | path                       | content                                                                 |
      | AGENTS.md                  | Canonical instruction                                                   |
      | .agents/agents/reviewer.md | ---\nname: reviewer\ndescription: Review changes\n---\nCanonical agent |
    When I invoke the CLI with "harness|adapters|validate"
    Then the exit code is 2
    And stderr contains "profile `muse` has an invalid adapter path"
    And the repository is unchanged by the inspection

  Scenario: A flat agent adapter path refuses generation before adapter writes
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      harness:
        canonical:
          agents: {name: name, description: description, grants: capabilities, denials: denies, constraints: constraints}
        profiles:
          - id: muse
            agent-adapter: {path: ".agents/agents/{name}.md", format: front-matter, route-field: body, route: "Read {path} completely.", identity: {name: name, description: description}}
      """
    And the repository contains:
      | path                       | content                                                                 |
      | AGENTS.md                  | Canonical instruction                                                   |
      | .agents/agents/reviewer.md | ---\nname: reviewer\ndescription: Review changes\n---\nCanonical agent |
    When I invoke the CLI with "harness|adapters|generate"
    Then the exit code is 2
    And stderr contains "profile `muse` has an invalid adapter path"
    And the repository is unchanged by the inspection

  Scenario: A native-shaped agent adapter generation preserves canonical sources
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      harness:
        canonical:
          agents: {name: name, description: description, grants: capabilities, denials: denies, constraints: constraints}
        profiles:
          - id: muse
            agent-adapter: {path: ".agents/agents/{name}/AGENT.md", format: front-matter, route-field: body, route: "Read {path} completely.", identity: {name: name, description: description}}
      """
    And the repository contains:
      | path                       | content                                                                 |
      | AGENTS.md                  | Canonical instruction                                                   |
      | .agents/agents/reviewer.md | ---\nname: reviewer\ndescription: Review changes\n---\nCanonical agent |
    When I invoke the CLI with "harness|adapters|generate"
    Then the exit code is 0
    And the generated adapter at ".agents/agents/reviewer/AGENT.md" contains "Read .agents/agents/reviewer.md completely."
    And the file ".agents/agents/reviewer.md" still contains "Canonical agent"
    And the file "AGENTS.md" still contains "Canonical instruction"

  Scenario: An exact agent adapter path merges unmanaged neighbours without stale findings
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      harness:
        canonical:
          agents: {name: name, description: description, grants: capabilities, denials: denies, constraints: constraints}
        profiles:
          - id: muse
            agent-adapter: {path: ".agents/agents/{name}/AGENT.md", format: front-matter, route-field: body, route: "Read {path} completely.", identity: {name: name, description: description}}
      """
    And the repository contains:
      | path                                | content                                                                 |
      | AGENTS.md                           | Canonical instruction                                                   |
      | .agents/agents/reviewer.md          | ---\nname: reviewer\ndescription: Review changes\n---\nCanonical agent |
      | .agents/agents/reviewer/notes.txt   | Local notes                                                             |
      | .agents/agents/notes.txt            | Tree notes                                                              |
    When I invoke the CLI with "harness|adapters|generate"
    Then the exit code is 0
    And the generated adapter at ".agents/agents/reviewer/AGENT.md" contains "Read .agents/agents/reviewer.md completely."
    And the file ".agents/agents/reviewer/notes.txt" still contains "Local notes"
    And the file ".agents/agents/notes.txt" still contains "Tree notes"
    And the file ".agents/agents/reviewer.md" still contains "Canonical agent"
    When I invoke the CLI with "harness|adapters|validate"
    Then the exit code is 0

  Scenario: An exact agent adapter regeneration refreshes managed files alone
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      harness:
        canonical:
          agents: {name: name, description: description, grants: capabilities, denials: denies, constraints: constraints}
        profiles:
          - id: muse
            agent-adapter: {path: ".agents/agents/{name}/AGENT.md", format: front-matter, route-field: body, route: "Read {path} completely.", identity: {name: name, description: description}}
      """
    And the repository contains:
      | path                              | content                                                                 |
      | AGENTS.md                         | Canonical instruction                                                   |
      | .agents/agents/reviewer.md        | ---\nname: reviewer\ndescription: Review changes\n---\nCanonical agent |
      | .agents/agents/reviewer/AGENT.md  | Old adapter                                                             |
      | .agents/agents/notes.txt          | Tree notes                                                              |
    When I invoke the CLI with "harness|adapters|generate"
    Then the exit code is 0
    And the generated adapter at ".agents/agents/reviewer/AGENT.md" contains "Read .agents/agents/reviewer.md completely."
    And the file ".agents/agents/notes.txt" still contains "Tree notes"
    And the file ".agents/agents/reviewer.md" still contains "Canonical agent"
    When I invoke the CLI with "harness|adapters|validate"
    Then the exit code is 0

  Scenario: A root agent adapter path refuses generation before adapter writes
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      harness:
        canonical:
          agents: {name: name, description: description, grants: capabilities, denials: denies, constraints: constraints}
        profiles:
          - id: muse
            agent-adapter: {path: "AGENTS.md", format: front-matter, route-field: body, route: "Read {path} completely.", identity: {name: name, description: description}}
      """
    And the repository contains:
      | path                       | content                                                                 |
      | AGENTS.md                  | Canonical instruction                                                   |
      | .agents/agents/reviewer.md | ---\nname: reviewer\ndescription: Review changes\n---\nCanonical agent |
    When I invoke the CLI with "harness|adapters|generate"
    Then the exit code is 2
    And stderr contains "profile `muse` has an invalid adapter path"
    And the repository is unchanged by the inspection

  Scenario: A declared marker surface holding no generated marker is clean
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      harness:
        canonical:
          agents: {name: name, description: description, grants: capabilities, denials: denies, constraints: constraints}
        marker-surfaces: [".codex/config.toml"]
        profiles:
          - id: alpha
            agent-adapter: {path: "adapters/alpha/agents/{name}.md", format: front-matter, route-field: body, route: "Read {path} completely.", identity: {name: name}}
          - id: beta
            agent-adapter: {path: "adapters/beta/agents/{name}.md", format: front-matter, route-field: body, route: "Read {path} completely."}
          - id: gamma
            agent-adapter: {path: "adapters/gamma/agents/{name}.md", format: front-matter, route-field: body, route: "Read {path} completely."}
      """
    And the repository contains:
      | path                       | content                                                             |
      | AGENTS.md                  | Canonical instruction                                               |
      | .agents/agents/reviewer.md | ---\nname: reviewer\ndescription: Review changes\n---\nCanonical agent |
      | .codex/config.toml         | [agents]\nmax_threads = 4\n                                         |
    When I invoke the CLI with "harness|adapters|generate"
    Then the exit code is 0

  # Behaviour: RB-48
  Scenario: Toolchain provisioning requires an explicit apply contract
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      toolchains: {}
      """
    When I invoke the CLI with "toolchain|provision|--apply"
    Then the exit code is 0

  # Behaviour: RB-28
  Scenario: Toolchain provisioning plans before an explicit mutation
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      toolchains: {}
      """
    When I invoke the CLI with "toolchain|provision"
    Then the exit code is 0
    And stdout contains "planned 0"

  Scenario: Toolchain provisioning exits 127 when an applied provision child is not found
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      toolchains:
        entries:
          - id: absent-installer
            executable: absent-tool
            probe: [--version]
            required: false
            provision:
              - {platform: linux, executable: ./absent-installer, arguments: [install]}
              - {platform: macos, executable: ./absent-installer, arguments: [install]}
              - {platform: windows, executable: ./absent-installer, arguments: [install]}
      """
    When I invoke the CLI with "toolchain|provision|--apply|--output|json"
    Then the exit code is 127
    And stderr contains "rhino.toolchain.failed"

  Scenario: Toolchain provisioning exits 126 when an applied provision child is not executable
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      toolchains:
        entries:
          - id: unrunnable-installer
            executable: absent-tool
            probe: [--version]
            required: false
            provision:
              - {platform: linux, executable: ./unrunnable-installer, arguments: [install]}
              - {platform: macos, executable: ./unrunnable-installer, arguments: [install]}
              - {platform: windows, executable: ./unrunnable-installer, arguments: [install]}
      """
    And the repository contains:
      | path                 | content      |
      | unrunnable-installer | echo install |
    When I invoke the CLI with "toolchain|provision|--apply|--output|json"
    Then the exit code is 126
    And stderr contains "rhino.toolchain.failed"

  Scenario: Toolchain provisioning plans as one JSON object
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      toolchains:
        entries:
          - id: planned-tool
            executable: planned-tool
            probe: [--version]
            required: false
            provision:
              - {platform: linux, executable: planned-installer, arguments: [install]}
              - {platform: macos, executable: planned-installer, arguments: [install]}
              - {platform: windows, executable: planned-installer, arguments: [install]}
      """
    When I invoke the CLI with "toolchain|provision|--output|json"
    Then the exit code is 0
    And stdout JSON property "schemaVersion" is 1
    And stdout JSON property "count" is 1
    And stdout contains "planned-tool"

  # Behaviour: RB-27
  Scenario: Toolchain validation reports a required unavailable probe without output bytes
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      toolchains:
        entries:
          - id: unavailable
            executable: unavailable-tool
            probe: [--version]
            required: true
      """
    When I invoke the CLI with "toolchain|validate"
    Then the exit code is 1
    And stderr contains "unavailable"

  # Behaviour: RB-78
  Scenario: Environment validation accepts a declared Rust key
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      environment:
        contracts:
          - path: .env.example
            keys: [RUST_KEY]
        detectors:
          - language: rust
            paths: [src/main.rs]
      """
    And the repository contains:
      | path        | content                            |
      | src/main.rs | std::env::var("RUST_KEY");         |
    When I invoke the CLI with "env|validate"
    Then the exit code is 0

  Scenario: Environment validation accepts a declared TypeScript schema key
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      environment:
        contracts:
          - path: .env.example
            keys: [SERVICE_TOKEN]
        detectors:
          - language: type-script
            paths: [src/env.ts]
      """
    And the repository contains:
      | path       | content                                                   |
      | src/env.ts | export const environment = {\n  SERVICE_TOKEN: text(),\n}; |
    When I invoke the CLI with "env|validate"
    Then the exit code is 0

  Scenario: Environment validation accepts an injected Go lookup key
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      environment:
        contracts:
          - path: .env.example
            keys: [SERVICE_PORT]
        detectors:
          - language: go
            paths: [cmd/service/main.go]
      """
    And the repository contains:
      | path                | content                                                        |
      | cmd/service/main.go | func main() { resolve(os.LookupEnv, "SERVICE_PORT") }         |
    When I invoke the CLI with "env|validate"
    Then the exit code is 0

  Scenario: Environment validation redacts a dynamic injected Go lookup
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      environment:
        detectors:
          - language: go
            paths: [cmd/service/main.go]
      """
    And the repository contains:
      | path                | content                                                |
      | cmd/service/main.go | func main() { resolve(os.LookupEnv, variableName) }    |
    When I invoke the CLI with "env|validate"
    Then the exit code is 1
    And stderr contains "unsupported-dynamic-access"

  Scenario: Environment validation redacts unsupported dynamic access
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      environment:
        detectors:
          - language: rust
            paths: [src/main.rs]
      """
    And the repository contains:
      | path        | content                                  |
      | src/main.rs | std::env::var(dynamic_name); SYNTHETIC=x |
    When I invoke the CLI with "env|validate"
    Then the exit code is 1
    And stderr contains "unsupported-dynamic-access"

  Scenario: Environment validation reports an explicitly empty policy clean
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      environment: {}
      """
    When I invoke the CLI with "env|validate"
    Then the exit code is 0

  Scenario: Environment initialization refuses a policy with no targets
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      environment: {}
      """
    When I invoke the CLI with "env|init|--apply"
    Then the exit code is 2
    And stderr contains "declares no example targets"

  Scenario: Environment initialization refuses a symbolic-link source before writing
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      environment:
        examples:
          - source: .env.example
            target: .env.generated
      """
    And the repository contains a symbolic link at ".env.example"
    When I invoke the CLI with "env|init|--apply"
    Then the exit code is 2
    And stderr contains "environment example `.env.example` is unreadable"

  Scenario: Environment initialization plans as one JSON object
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      environment:
        examples:
          - source: .env.example
            target: .env.generated
      """
    And the repository contains:
      | path         | content                 |
      | .env.example | EXAMPLE_KEY=placeholder |
    When I invoke the CLI with "env|init|--output|json"
    Then the exit code is 0
    And stdout JSON property "schemaVersion" is 1
    And stdout JSON property "count" is 1
    And stdout contains ".env.generated"
    And the repository is unchanged by the inspection

  # Behaviour: RB-37
  # Behaviour: RB-73
  Scenario: License policy comes only from the repository's configuration
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      policies:
        conventions:
          license:
            paths:
              - path: LICENSE
                identifiers: ["License-Identifier: MIT"]
      """
    And the repository contains:
      | path    | content                         |
      | LICENSE | License-Identifier: MIT\nSynthetic |
    When I invoke the CLI with "convention|license|validate"
    Then the exit code is 0

  Scenario: License policy reports only its configured identifier mismatch
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      policies:
        conventions:
          license:
            paths:
              - path: LICENSE
                identifiers: ["License-Identifier: MIT"]
      """
    And the repository contains:
      | path    | content                            |
      | LICENSE | License-Identifier: Other\nSynthetic |
    When I invoke the CLI with "convention|license|validate|--output|json"
    Then the exit code is 1
    And the first stdout JSON violation kind is "license-identifier-mismatch"

  Scenario: License policy reports a configured digest mismatch
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      policies:
        conventions:
          license:
            paths:
              - path: LICENSE
                sha256: 0000000000000000000000000000000000000000000000000000000000000000
      """
    And the repository contains:
      | path    | content                         |
      | LICENSE | License-Identifier: MIT\nSynthetic |
    When I invoke the CLI with "convention|license|validate|--output|json"
    Then the exit code is 1
    And the first stdout JSON violation kind is "license-digest-mismatch"

  # Behaviour: RB-34
  Scenario: README index requires only declared direct-child links and annotations
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      policies:
        markdown:
          readme-index:
            trees:
              - path: docs
                require-direct-children: true
                annotations:
                  - path: README.md
                    text: Synthetic index
      """
    And the repository contains:
      | path           | content                                |
      | docs/README.md | # Docs\n\nSynthetic index\n\n- [Guide](guide.md) |
      | docs/guide.md  | # Guide                                |
    When I invoke the CLI with "md|readme-index|validate"
    Then the exit code is 0

  Scenario: README index reports an omitted declared direct child
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      policies:
        markdown:
          readme-index:
            trees:
              - path: docs
                require-direct-children: true
      """
    And the repository contains:
      | path           | content    |
      | docs/README.md | # Docs     |
      | docs/guide.md  | # Guide    |
    When I invoke the CLI with "md|readme-index|validate|--output|json"
    Then the exit code is 1
    And the first stdout JSON violation kind is "missing-readme-index-child"

  Scenario: README index excludes only a declared direct-child subtree
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      policies:
        markdown:
          readme-index:
            trees:
              - path: docs
                require-direct-children: true
                exclusions: [generated]
      """
    And the repository contains:
      | path                    | content     |
      | docs/README.md          | # Docs      |
      | docs/generated/item.md  | # Generated |
    When I invoke the CLI with "md|readme-index|validate"
    Then the exit code is 0

  Scenario: README index in every-directory mode accepts a complete tree
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      policies:
        markdown:
          readme-index:
            trees:
              - path: docs
                require-direct-children: every-directory
      """
    And the repository contains:
      | path                  | content                                                                        |
      | docs/README.md        | # Docs\n\n- [Guide](guide.md)\n- [Topics](topics/README.md)\n- [Area](area.md) |
      | docs/guide.md         | # Guide                                                                        |
      | docs/logo.txt         | not an index target                                                            |
      | docs/topics/README.md | # Topics\n\n- [Page](page.md)                                                  |
      | docs/topics/page.md   | # Page                                                                         |
      | docs/area.md          | # Area                                                                         |
      | docs/area/README.md   | # Area index                                                                   |
    When I invoke the CLI with "md|readme-index|validate"
    Then the exit code is 0

  Scenario: README index in every-directory mode reports a nested directory with no index
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      policies:
        markdown:
          readme-index:
            trees:
              - path: docs
                require-direct-children: every-directory
      """
    And the repository contains:
      | path                | content                       |
      | docs/README.md      | # Docs\n\n- [Topics](topics/) |
      | docs/topics/page.md | # Page                        |
    When I invoke the CLI with "md|readme-index|validate|--output|json"
    Then the exit code is 1
    And the first stdout JSON violation kind is "missing-readme-index"

  Scenario: README index in every-directory mode reports a nested index that omits a Markdown file
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      policies:
        markdown:
          readme-index:
            trees:
              - path: docs
                require-direct-children: every-directory
      """
    And the repository contains:
      | path                  | content                                |
      | docs/README.md        | # Docs\n\n- [Topics](topics/README.md) |
      | docs/topics/README.md | # Topics                               |
      | docs/topics/page.md   | # Page                                 |
    When I invoke the CLI with "md|readme-index|validate|--output|json"
    Then the exit code is 1
    And the first stdout JSON violation kind is "missing-readme-index-child"

  Scenario: README index in every-directory mode reports an index link that resolves to nothing
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      policies:
        markdown:
          readme-index:
            trees:
              - path: docs
                require-direct-children: every-directory
      """
    And the repository contains:
      | path           | content                                          |
      | docs/README.md | # Docs\n\n- [Guide](guide.md)\n- [Gone](gone.md) |
      | docs/guide.md  | # Guide                                          |
    When I invoke the CLI with "md|readme-index|validate|--output|json"
    Then the exit code is 1
    And the first stdout JSON violation kind is "missing-readme-index-target"

  Scenario: README index in every-directory mode skips a directory the scan excludes
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      scan:
        exclude-directories: [generated]
      policies:
        markdown:
          readme-index:
            trees:
              - path: docs
                require-direct-children: every-directory
      """
    And the repository contains:
      | path                         | content                    |
      | docs/README.md               | # Docs\n\n- [Guide](guide.md) |
      | docs/guide.md                | # Guide                    |
      | docs/generated/page.md       | # Generated                |
      | docs/generated/deep/other.md | # Deeper                   |
    When I invoke the CLI with "md|readme-index|validate"
    Then the exit code is 0

  Scenario: README index with direct children required still inspects only the declared root
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      policies:
        markdown:
          readme-index:
            trees:
              - path: docs
                require-direct-children: true
      """
    And the repository contains:
      | path                | content                                          |
      | docs/README.md      | # Docs\n\n- [Topics](topics/)\n- [Gone](gone.md) |
      | docs/topics/page.md | # Page                                           |
    When I invoke the CLI with "md|readme-index|validate"
    Then the exit code is 0

  Scenario: README index refuses an escaping exclusion
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      policies:
        markdown:
          readme-index:
            trees:
              - path: docs
                exclusions: [../outside]
      """
    And the repository contains:
      | path           | content |
      | docs/README.md | # Docs  |
    When I invoke the CLI with "md|readme-index|validate"
    Then the exit code is 2
    And stderr contains "exact paths"

  # Behaviour: RB-16
  # Behaviour: RB-69
  Scenario: Grouped governance word budgets retain declared scan exclusions
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      scan:
        exclude-directories: [generated]
      policies:
        governance:
          word-budget:
            count: letters-and-digits
            surfaces:
              - glob: "**/*.md"
                fail: 3
      """
    And the repository contains:
      | path                     | content                 |
      | docs/README.md           | one two three           |
      | generated/ignored.md     | one two three four five |
    When I invoke the CLI with "governance|word-budget|validate"
    Then the exit code is 0

  Scenario: Grouped scan exclusions preserve Markdown validator scope
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      scan:
        exclude-directories: [generated]
      policies:
        markdown:
          internal-link:
            exclude-sources: []
      """
    And the repository contains:
      | path                 | content                 |
      | docs/README.md       | # Documentation         |
      | generated/ignored.md | [Missing](missing.md)   |
    When I invoke the CLI with "md|internal-link|validate"
    Then the exit code is 0

  # Behaviour: RB-30
  # Behaviour: RB-63
  Scenario: Grouped scan exclusions silence the heading-hierarchy validator
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      scan:
        exclude-directories: [generated]
      policies:
        markdown:
          heading-hierarchy:
            surfaces:
              - glob: "**/*.md"
            single-h1: true
            max-level-jump: 1
      """
    And the repository contains:
      | path               | content                        |
      | docs/page.md       | # Page                         |
      | generated/draft.md | ## Draft without a level one   |
    When I invoke the CLI with "md|heading-hierarchy|validate"
    Then the exit code is 0

  # Behaviour: RB-17
  # Behaviour: RB-70
  Scenario: Grouped governance directory maps retain their declared trees
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      policies:
        governance:
          directory-map:
            trees:
              - path: docs
      """
    And the repository contains:
      | path           | content                                  |
      | docs/README.md | # Docs\n\n## Directory Map\n\n- [Guide](guide.md) |
      | docs/guide.md  | # Guide                                  |
    When I invoke the CLI with "governance|directory-map|validate"
    Then the exit code is 0

  # Behaviour: RB-12
  Scenario: Vendor policy permits only an exact declared vocabulary exception
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      policies:
        governance:
          vendor:
            roots: [docs]
            excluded-binding-roots: [docs/bindings]
            forbidden-terms: [ExampleVendor]
            vocabulary-exceptions:
              - term: ExampleVendor
                paths: [docs/README.md]
      """
    And the repository contains:
      | path                | content                 |
      | docs/README.md      | ExampleVendor reference |
      | docs/bindings/a.txt | ExampleVendor binding   |
    When I invoke the CLI with "governance|vendor|validate"
    Then the exit code is 0

  Scenario: Vendor policy reports an undeclared forbidden term
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      policies:
        governance:
          vendor:
            roots: [docs]
            forbidden-terms: [ExampleVendor]
      """
    And the repository contains:
      | path           | content                 |
      | docs/README.md | ExampleVendor reference |
    When I invoke the CLI with "governance|vendor|validate|--output|json"
    Then the exit code is 1
    And the first stdout JSON violation kind is "forbidden-vendor-term"

  Scenario: Vendor policy refuses an escaping exception path
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      policies:
        governance:
          vendor:
            roots: [docs]
            forbidden-terms: [ExampleVendor]
            vocabulary-exceptions:
              - term: ExampleVendor
                paths: [../outside]
      """
    And the repository contains:
      | path           | content                 |
      | docs/README.md | ExampleVendor reference |
    When I invoke the CLI with "governance|vendor|validate"
    Then the exit code is 2
    And stderr contains "exact repository-relative paths"

  # Behaviour: RB-13
  # Behaviour: RB-72
  Scenario: Layer policy validates only the declared layer order and categories
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      policies:
        governance:
          layers:
            root: policy
            order: [foundation, practice]
            categories:
              foundation: [shared]
              practice: [guides]
      """
    And the repository contains:
      | path                              | content |
      | policy/foundation/shared/item.md  | # Item  |
      | policy/practice/guides/item.md    | # Item  |
    When I invoke the CLI with "governance|layers|validate"
    Then the exit code is 0

  Scenario: Layer policy reports a missing declared category
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      policies:
        governance:
          layers:
            root: policy
            order: [foundation]
            categories:
              foundation: [shared]
      """
    And the repository contains:
      | path                          | content |
      | policy/foundation/README.md   | # Item  |
    When I invoke the CLI with "governance|layers|validate|--output|json"
    Then the exit code is 1
    And the first stdout JSON violation kind is "missing-governance-category"

  Scenario: Layer policy reports an undeclared layer
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      policies:
        governance:
          layers:
            root: policy
            order: [foundation]
            categories:
              foundation: [shared]
      """
    And the repository contains:
      | path                              | content |
      | policy/foundation/shared/item.md  | # Item  |
      | policy/extra/local/item.md        | # Item  |
    When I invoke the CLI with "governance|layers|validate|--output|json"
    Then the exit code is 1
    And the first stdout JSON violation kind is "unexpected-governance-layer"

  Scenario: Layer policy refuses an escaping category
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      policies:
        governance:
          layers:
            root: policy
            order: [foundation]
            categories:
              foundation: [../outside]
      """
    When I invoke the CLI with "governance|layers|validate"
    Then the exit code is 2
    And stderr contains "simple names"

  # Behaviour: RB-14
  Scenario: Traceability policy validates a declared artifact relationship
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      policies:
        governance:
          traceability:
            artifacts:
              - id: requirements
                path: requirements.md
              - id: design
                path: design.md
            relationships:
              - from: design
                to: requirements
      """
    And the repository contains:
      | path            | content                                    |
      | requirements.md | # Requirements                             |
      | design.md       | # Design\n\n[Requirements](requirements.md) |
    When I invoke the CLI with "governance|traceability|validate"
    Then the exit code is 0

  Scenario: Traceability policy reports an omitted declared relationship
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      policies:
        governance:
          traceability:
            artifacts:
              - id: requirements
                path: requirements.md
              - id: design
                path: design.md
            relationships:
              - from: design
                to: requirements
      """
    And the repository contains:
      | path            | content          |
      | requirements.md | # Requirements   |
      | design.md       | # Design         |
    When I invoke the CLI with "governance|traceability|validate|--output|json"
    Then the exit code is 1
    And the first stdout JSON violation kind is "missing-traceability-relationship"

  Scenario: Traceability policy reports a missing declared artifact
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      policies:
        governance:
          traceability:
            artifacts:
              - id: requirements
                path: requirements.md
      """
    When I invoke the CLI with "governance|traceability|validate|--output|json"
    Then the exit code is 1
    And the first stdout JSON violation kind is "missing-traceability-artifact"

  # Behaviour: RB-29
  Scenario: Frontmatter policy accepts a declared required key
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      policies:
        markdown:
          frontmatter:
            surfaces:
              - glob: notes/**/*.md
                require: [title]
      """
    And the repository contains:
      | path           | content                         |
      | notes/entry.md | ---\ntitle: Entry\n---\n\n# Entry |
    When I invoke the CLI with "md|frontmatter|validate"
    Then the exit code is 0

  Scenario: Frontmatter policy reports an absent declared key
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      policies:
        markdown:
          frontmatter:
            surfaces:
              - glob: notes/**/*.md
                require: [title]
      """
    And the repository contains:
      | path           | content            |
      | notes/entry.md | ---\n---\n\n# Entry |
    When I invoke the CLI with "md|frontmatter|validate|--output|json"
    Then the exit code is 1
    And the first stdout JSON violation kind is "missing-frontmatter-key"

  # Behaviour: RB-31
  # Behaviour: RB-64
  Scenario: Internal-link policy accepts a declared local target
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      policies:
        markdown:
          internal-link:
            exclude-sources: []
      """
    And the repository contains:
      | path          | content                 |
      | docs/readme.md | [Guide](guide.md)       |
      | docs/guide.md  | # Guide                 |
    When I invoke the CLI with "md|internal-link|validate"
    Then the exit code is 0

  Scenario: Internal-link policy reports a missing local target
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      policies:
        markdown:
          internal-link:
            exclude-sources: []
      """
    And the repository contains:
      | path          | content              |
      | docs/readme.md | [Missing](guide.md)  |
    When I invoke the CLI with "md|internal-link|validate|--output|json"
    Then the exit code is 1
    And the first stdout JSON violation kind is "internal-link-missing"

  Scenario Outline: An omitted policy is refused as undeclared configuration
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      """
    When I invoke the CLI with "<command>"
    Then the exit code is 2
    And stderr contains "rhino.config.undeclared"

    Examples:
      | command                                            |
      | md\|internal-link\|validate\|--output\|json          |
      | convention\|license\|validate\|--output\|json        |
      | governance\|word-budget\|validate\|--output\|json    |
      | harness\|adapters\|validate\|--output\|json          |

  Scenario: A selected file that does not exist is refused as missing
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      policies:
        markdown:
          mermaid:
            authoring-rule: plain-text
            node-label-graphemes: 32
            edge-label-graphemes: 24
            fill-colors: []
            edge-colors: []
            text-colors: []
      """
    When I invoke the CLI with "md|mermaid|validate|--file|docs/absent.md|--output|json"
    Then the exit code is 2
    And stderr contains "rhino.file.missing"

  Scenario: A selected file that cannot be opened is refused as unreadable
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      policies:
        markdown:
          mermaid:
            authoring-rule: plain-text
            node-label-graphemes: 32
            edge-label-graphemes: 24
            fill-colors: []
            edge-colors: []
            text-colors: []
      """
    And file "docs/sealed.md" cannot be opened
    When I invoke the CLI with "md|mermaid|validate|--file|docs/sealed.md|--output|json"
    Then the exit code is 2
    And stderr contains "rhino.file.unreadable"

  # Behaviour: RB-46
  Scenario: A selected directory that does not exist is refused as missing
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      policies:
        governance:
          directory-map:
            trees:
              - path: docs
      """
    When I invoke the CLI with "governance|directory-map|validate|--directory|absent|--output|json"
    Then the exit code is 2
    And stderr contains "rhino.file.missing"

  Scenario: An inspected file that cannot be opened is refused as unreadable
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      policies:
        markdown:
          internal-link:
            exclude-sources: []
      """
    And file "docs/sealed.md" cannot be opened
    When I invoke the CLI with "md|internal-link|validate|--output|json"
    Then the exit code is 2
    And stderr contains "rhino.file.unreadable"

  Scenario: Environment initialization reports a target it cannot write
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      environment:
        examples:
          - source: .env.example
            target: blocked/.env.generated
      """
    And the repository contains:
      | path         | content                 |
      | .env.example | EXAMPLE_KEY=placeholder |
      | blocked      | a file, not a directory |
    When I invoke the CLI with "env|init|--apply|--output|json"
    Then the exit code is 2
    And stderr contains "rhino.file.unwritable"
    And the file "blocked" still contains "a file, not a directory"

  Scenario: Environment backup reports a destination it cannot write
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      environment:
        examples:
          - source: .env.example
            target: .env.saved
      """
    And the repository contains:
      | path       | content                 |
      | .env.saved | SAVED_KEY=placeholder   |
      | blocked    | a file, not a directory |
    When I invoke the CLI with "env|backup|--dir|blocked|--output|json"
    Then the exit code is 2
    And stderr contains "rhino.file.unwritable"
    And the file "blocked" still contains "a file, not a directory"

  Scenario: Environment restore reports a target it cannot write
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      environment:
        examples:
          - source: .env.example
            target: blocked/.env.saved
      """
    And the repository contains:
      | path                     | content                 |
      | saved/blocked/.env.saved | SAVED_KEY=placeholder   |
      | blocked                  | a file, not a directory |
    When I invoke the CLI with "env|restore|--dir|saved|--output|json"
    Then the exit code is 2
    And stderr contains "rhino.file.unwritable"
    And the file "blocked" still contains "a file, not a directory"

  Scenario: An unknown lifecycle surface is an unrecognized option value
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      gates: {}
      """
    When I invoke the CLI with "gate|run|--surface|nightly|--output|json"
    Then the exit code is 2
    And stderr contains "rhino.args.unrecognized"

  Scenario: A range bound that names no commit is an unrecognized option value
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      gates:
        entries:
          - id: changed-files-check
            type: check
            inputs:
              files: { kind: files }
            command:
              executable: runner
              args:
                - { input: files.paths, expand: repeat }
            run-on:
              pre-commit:
                bind:
                  files: { source: git-index }
              pull-request:
                bind:
                  files: { source: explicit-range, range: explicit }
        composition:
          pull-request:
            relation: exact
      """
    When I invoke the CLI with "gate|run|--surface|pull-request|--base|main|--head|feature|--output|json"
    Then the exit code is 2
    And stderr contains "rhino.args.unrecognized"

  Scenario: A range input the repository cannot answer is refused as an unusable repository
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      gates:
        entries:
          - id: changed-files-check
            type: check
            inputs:
              files: { kind: files }
            command:
              executable: runner
              args:
                - { input: files.paths, expand: repeat }
            run-on:
              pre-commit:
                bind:
                  files: { source: git-index }
              pull-request:
                bind:
                  files: { source: explicit-range, range: explicit }
        composition:
          pull-request:
            relation: exact
      """
    When I invoke the CLI with "gate|run|--surface|pull-request|--base|aaaaaaaa|--head|bbbbbbbb|--output|json"
    Then the exit code is 2
    And stderr contains "rhino.repository.unusable"

  Scenario: A hook message file outside Git's hook boundary is refused as unreadable
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      gates:
        entries:
          - id: conventional-commit
            type: check
            inputs:
              message: { kind: commit-message }
            command:
              executable: ./check-conventional-commit
              args:
                - { input: message.text, expand: single }
            run-on:
              commit-msg:
                bind:
                  message: { source: hook-message-file }
              pull-request:
                bind:
                  message: { source: explicit-range, range: explicit }
        composition:
          pull-request:
            relation: exact
      """
    When I invoke the CLI with "gate|run|--surface|commit-msg|--message-file|message.txt|--output|json"
    Then the exit code is 2
    And stderr contains "rhino.file.unreadable"

  Scenario: An inconsistent toolchain policy is refused as unusable configuration
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      toolchains:
        entries:
          - id: twice
            executable: first-tool
            probe: [--version]
          - id: twice
            executable: second-tool
            probe: [--version]
      """
    When I invoke the CLI with "toolchain|validate|--output|json"
    Then the exit code is 2
    And stderr contains "rhino.config.unusable"

  Scenario: A staging guard in a repository with no Git index is refused as an unusable repository
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      environment:
        staged:
          forbidden: [".env*"]
          allowed: []
      """
    When I invoke the CLI with "env|validate|--output|json"
    Then the exit code is 2
    And stderr contains "rhino.repository.unusable"

  Scenario: A staged deletion of a forbidden path is not a staging finding
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      environment:
        staged:
          forbidden: [".claude/agents/**"]
          allowed: []
      """
    And the Git repository tracks ".claude/agents/reviewer.md" with the content "name: reviewer"
    And the Git index removes ".claude/agents/reviewer.md"
    When I invoke the CLI with "env|validate"
    Then the exit code is 0

  Scenario: A staged addition of a forbidden path is a staging finding
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      environment:
        staged:
          forbidden: [".claude/agents/**"]
          allowed: []
      """
    And the Git index stages ".claude/agents/reviewer.md" with the content "name: reviewer"
    When I invoke the CLI with "env|validate"
    Then the exit code is 1
    And stderr contains "staged-environment-file"

  Scenario: A root file matches a double-star forbidden pattern
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      environment:
        staged:
          forbidden: ["**/*.local.yml"]
          allowed: []
      """
    And the Git index stages "agent-context.local.yml" with the content "contexts: []"
    When I invoke the CLI with "env|validate"
    Then the exit code is 1
    And stderr contains "staged-environment-file"

  Scenario: An allowed exact path is not a staging finding
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      environment:
        staged:
          forbidden: [".claude/agents/**"]
          allowed: [".claude/agents/README.md"]
      """
    And the Git index stages ".claude/agents/README.md" with the content "# Agents"
    When I invoke the CLI with "env|validate"
    Then the exit code is 0

  Scenario: Internal-link policy reports a target behind a symbolic link as outside the repository
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      policies:
        markdown:
          internal-link:
            exclude-sources: []
      """
    And the repository contains:
      | path           | content                    |
      | docs/readme.md | [Held](outside/held.md)    |
    And the repository contains a symbolic link at "docs/outside" to a directory outside it holding "held.md"
    When I invoke the CLI with "md|internal-link|validate|--output|json"
    Then the exit code is 1
    And the first stdout JSON violation kind is "internal-link-outside-repository"

  Scenario: A declared file behind a symbolic link is refused rather than read
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      policies:
        conventions:
          license:
            paths:
              - path: vendor/outside/LICENSE
                identifiers: [MIT]
      """
    And the repository contains a symbolic link at "vendor/outside" to a directory outside it holding "LICENSE"
    When I invoke the CLI with "convention|license|validate"
    Then the exit code is 2
    And stderr contains "symbolic link"

  Scenario: A selected file behind a symbolic link escapes the repository root
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      policies:
        markdown:
          mermaid:
            authoring-rule: plain-text
            node-label-graphemes: 32
            edge-label-graphemes: 24
            fill-colors: []
            edge-colors: []
            text-colors: []
      """
    And the repository contains a symbolic link at "docs/outside" to a directory outside it holding "held.md"
    When I invoke the CLI with "md|mermaid|validate|--file|docs/outside/held.md|--output|json"
    Then the exit code is 2
    And stderr contains "rhino.path.escapes-root"

  Scenario: A selected directory behind a symbolic link escapes the repository root
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      policies:
        governance:
          directory-map:
            trees:
              - path: docs
      """
    And the repository contains:
      | path           | content                         |
      | docs/README.md | # Docs\n\n## Directory Map\n    |
    And the repository contains a symbolic link at "docs/outside" to a directory outside it holding "held.md"
    When I invoke the CLI with "governance|directory-map|validate|--directory|docs/outside|--output|json"
    Then the exit code is 2
    And stderr contains "rhino.path.escapes-root"

  Scenario Outline: A declared directory-map tree outside the repository root is refused
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      policies:
        governance:
          directory-map:
            trees:
              - path: <path>
      """
    When I invoke the CLI with "governance|directory-map|validate|--output|json"
    Then the exit code is 2
    And stderr contains "rhino.config.unusable"
    And stderr contains "policies.governance.directory-map.trees"

    Examples:
      | path       |
      | ../outside |
      | /etc       |

  Scenario Outline: A declared glob outside the repository root is refused
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      <group>
      """
    When I invoke the CLI with "<command>"
    Then the exit code is 2
    And stderr contains "rhino.config.unusable"
    And stderr contains "<key>"

    Examples:
      | group                                                                                                        | command                                           | key                              |
      | policies: {markdown: {naming: {surfaces: [], exempt: ["../**"]}}}                                            | md\|naming\|validate\|--output\|json              | md-naming.exempt                 |
      | policies: {markdown: {internal-link: {exclude-sources: ["/generated/**"]}}}                                  | md\|internal-link\|validate\|--output\|json       | md-internal-link.exclude-sources |
      | policies: {conventions: {emoji: {prohibited: [{glob: "../**/*.md"}]}}}                                       | convention\|emoji\|validate\|--output\|json       | convention-emoji.prohibited      |
      | policies: {governance: {word-budget: {count: letters-and-digits, surfaces: [{glob: "/docs/**", fail: 10}]}}} | governance\|word-budget\|validate\|--output\|json | governance-word-budget.surfaces  |
      | environment: {staged: {forbidden: ["../.env*"]}}                                                             | env\|validate\|--output\|json                     | environment staging guard        |

  Scenario: A declared directory-map tree behind a symbolic link is refused rather than skipped
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      policies:
        governance:
          directory-map:
            trees:
              - path: mapped
      """
    And the repository contains a symbolic link at "mapped" to a directory outside it holding "README.md"
    When I invoke the CLI with "governance|directory-map|validate|--output|json"
    Then the exit code is 2
    And stderr contains "rhino.file.unreadable"

  Scenario: A declared vendor root behind a symbolic link is refused rather than skipped
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      policies:
        governance:
          vendor:
            roots: [vendored]
            forbidden-terms: [MIT]
      """
    And the repository contains a symbolic link at "vendored" to a directory outside it holding "held.md"
    When I invoke the CLI with "governance|vendor|validate|--output|json"
    Then the exit code is 2
    And stderr contains "rhino.file.unreadable"

  Scenario: A declared layer root behind a symbolic link is refused rather than skipped
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      policies:
        governance:
          layers:
            root: governance
            order: []
      """
    And the repository contains a symbolic link at "governance" to a directory outside it holding "held.md"
    When I invoke the CLI with "governance|layers|validate|--output|json"
    Then the exit code is 2
    And stderr contains "rhino.file.unreadable"

  Scenario: A declared environment source behind a symbolic link is refused rather than reported unread
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      environment:
        detectors:
          - language: rust
            paths: [linked/main.rs]
      """
    And the repository contains a symbolic link at "linked" to a directory outside it holding "main.rs"
    When I invoke the CLI with "env|validate|--output|json"
    Then the exit code is 2
    And stderr contains "rhino.file.unreadable"

  Scenario Outline: A surface glob follows a symbolic link whose target stays inside the repository
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      <group>
      """
    And the repository contains:
      | path   | content   |
      | <held> | <content> |
    And the repository contains a symbolic link at "linked" to "held" inside it
    When I invoke the CLI with "<command>"
    Then the exit code is 1
    And the first stdout JSON violation kind is "<kind>"

    Examples:
      | group                                                                                                                 | held              | content                 | command                                           | kind                          |
      | policies: {governance: {word-budget: {count: letters-and-digits, surfaces: [{glob: "linked/**/*.md", fail: 3}]}}}     | held/long.md      | one two three four five | governance\|word-budget\|validate\|--output\|json | word-limit-exceeded           |
      | policies: {markdown: {heading-hierarchy: {surfaces: [{glob: "linked/**/*.md"}], single-h1: true, max-level-jump: 1}}} | held/twice.md     | # One\n\n# Two\n        | md\|heading-hierarchy\|validate\|--output\|json   | multiple-h1                   |
      | policies: {markdown: {frontmatter: {surfaces: [{glob: "linked/**/*.md", require: [title]}]}}}                         | held/untitled.md  | # Untitled\n            | md\|frontmatter\|validate\|--output\|json         | missing-frontmatter-key       |
      | policies: {markdown: {naming: {surfaces: [{glob: "linked/**/*.md", style: kebab-case}], exempt: []}}}                 | held/Not_Kebab.md | # Name\n                | md\|naming\|validate\|--output\|json              | invalid-md-name               |
      | policies: {markdown: {metadata: {surfaces: [{glob: "linked/**/*.md", schema: governance}]}}}                          | held/bare.md      | # Bare\n                | metadata\|validate\|--output\|json                | metadata-required-key-missing |

  Scenario: A surface glob behind a symbolic link that leaves the repository is refused
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      policies:
        governance:
          word-budget:
            count: letters-and-digits
            surfaces:
              - glob: "linked/**/*.md"
                fail: 3
      """
    And the repository contains a symbolic link at "linked" to a directory outside it holding "held.md"
    When I invoke the CLI with "governance|word-budget|validate|--output|json"
    Then the exit code is 2
    And stderr contains "rhino.path.escapes-root"

  Scenario: A symbolic-link cycle under a surface glob is refused
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      policies:
        governance:
          word-budget:
            count: letters-and-digits
            surfaces:
              - glob: "docs/**/*.md"
                fail: 3
      """
    And the repository contains:
      | path         | content   |
      | docs/next.md | one two   |
    And the repository contains a symbolic link at "docs/loop" to "docs" inside it
    When I invoke the CLI with "governance|word-budget|validate|--output|json"
    Then the exit code is 2
    And stderr contains "rhino.file.unreadable"

  Scenario: A symbolic link no surface glob reaches is neither followed nor refused
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      policies:
        governance:
          word-budget:
            count: letters-and-digits
            surfaces:
              - glob: "docs/**/*.md"
                fail: 3
      """
    And the repository contains:
      | path         | content   |
      | docs/next.md | one two   |
    And the repository contains a symbolic link at "vendor/outside" to a directory outside it holding "held.md"
    When I invoke the CLI with "governance|word-budget|validate|--output|json"
    Then the exit code is 0
    And stdout JSON property "inspected" is 1

  Scenario: A surface glob that matches nothing still passes
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      policies:
        governance:
          word-budget:
            count: letters-and-digits
            surfaces:
              - glob: "absent/**/*.md"
                fail: 3
      """
    And the repository contains:
      | path         | content                 |
      | docs/long.md | one two three four five |
    When I invoke the CLI with "governance|word-budget|validate|--output|json"
    Then the exit code is 0
    And stdout JSON property "inspected" is 0

  # Behaviour: RB-32
  Scenario: Mermaid policy accepts a declared plain-text repository with no diagrams
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      policies:
        markdown:
          mermaid:
            authoring-rule: plain-text
            node-label-graphemes: 32
            edge-label-graphemes: 24
            fill-colors: []
            edge-colors: []
            text-colors: []
      """
    And the repository contains:
      | path        | content |
      | docs/a.md   | # Text  |
    When I invoke the CLI with "md|mermaid|validate"
    Then the exit code is 0

  Scenario: Mermaid policy reports a diagram forbidden by its authoring rule
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      policies:
        markdown:
          mermaid:
            authoring-rule: plain-text
            node-label-graphemes: 32
            edge-label-graphemes: 24
            fill-colors: []
            edge-colors: []
            text-colors: []
      """
    And the repository contains:
      | path        | content                           |
      | docs/a.md   | ```mermaid\nflowchart LR\nA-->B\n``` |
    When I invoke the CLI with "md|mermaid|validate|--output|json"
    Then the exit code is 1
    And the first stdout JSON violation kind is "diagram-authoring-rule"

  Scenario: A mermaid exclude glob removes archived paths from the Mermaid scan only
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      scan:
        exclude-directories:
          - vendored
      policies:
        markdown:
          mermaid:
            authoring-rule: rendered
            node-label-graphemes: 32
            edge-label-graphemes: 24
            fill-colors: ["#0173B2", "#DE8F05", "#029E73", "#CC78BC", "#CA9161", "#808080", "#000000", "#FFFFFF"]
            edge-colors: ["#0173B2", "#DE8F05", "#029E73", "#CC78BC", "#CA9161", "#808080", "#000000", "#FFFFFF"]
            text-colors: ["#0173B2", "#DE8F05", "#029E73", "#CC78BC", "#CA9161", "#808080", "#000000", "#FFFFFF"]
            exclude:
              - "plans/done/**"
      """
    And the repository contains:
      | path                | content |
      | plans/done/old.md   | ```mermaid\nflowchart LR\nA-->B\n``` |
      | docs/new.md         | # Prose |
    When I invoke the CLI with "md|mermaid|validate|--output|json"
    Then the exit code is 0
    And stdout JSON property "inspected" is 0

  Scenario: A declared mermaid exclude replaces the shared scan exclusions for the Mermaid scan
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      scan:
        exclude-directories:
          - vendored
      policies:
        markdown:
          mermaid:
            authoring-rule: rendered
            node-label-graphemes: 32
            edge-label-graphemes: 24
            fill-colors: ["#0173B2", "#DE8F05", "#029E73", "#CC78BC", "#CA9161", "#808080", "#000000", "#FFFFFF"]
            edge-colors: ["#0173B2", "#DE8F05", "#029E73", "#CC78BC", "#CA9161", "#808080", "#000000", "#FFFFFF"]
            text-colors: ["#0173B2", "#DE8F05", "#029E73", "#CC78BC", "#CA9161", "#808080", "#000000", "#FFFFFF"]
            exclude:
              - "plans/done/**"
      """
    And the repository contains:
      | path                | content |
      | vendored/lib.md     | ```mermaid\nflowchart LR\nA-->B\n``` |
    When I invoke the CLI with "md|mermaid|validate|--output|json"
    Then the exit code is 1
    And the first stdout JSON violation kind is "mermaid-accessibility"

  Scenario: A selection naming an excluded path is not inspected
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      scan:
        exclude-directories:
          - vendored
      policies:
        markdown:
          mermaid:
            authoring-rule: rendered
            node-label-graphemes: 32
            edge-label-graphemes: 24
            fill-colors: ["#0173B2", "#DE8F05", "#029E73", "#CC78BC", "#CA9161", "#808080", "#000000", "#FFFFFF"]
            edge-colors: ["#0173B2", "#DE8F05", "#029E73", "#CC78BC", "#CA9161", "#808080", "#000000", "#FFFFFF"]
            text-colors: ["#0173B2", "#DE8F05", "#029E73", "#CC78BC", "#CA9161", "#808080", "#000000", "#FFFFFF"]
            exclude:
              - "plans/done/**"
      """
    And the repository contains:
      | path                | content |
      | plans/done/old.md   | ```mermaid\nflowchart LR\nA-->B\n``` |
    When I invoke the CLI with "md|mermaid|validate|--file|plans/done/old.md|--output|json"
    Then the exit code is 0
    And stdout JSON property "inspected" is 0

  # Behaviour: RB-65
  Scenario: A required default class is refused where a flowchart omits it and ignored for a state diagram
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      scan:
        exclude-directories:
          - vendored
      policies:
        markdown:
          mermaid:
            authoring-rule: rendered
            node-label-graphemes: 32
            edge-label-graphemes: 24
            fill-colors: ["#0173B2", "#DE8F05", "#029E73", "#CC78BC", "#CA9161", "#808080", "#000000", "#FFFFFF"]
            edge-colors: ["#0173B2", "#DE8F05", "#029E73", "#CC78BC", "#CA9161", "#808080", "#000000", "#FFFFFF"]
            text-colors: ["#0173B2", "#DE8F05", "#029E73", "#CC78BC", "#CA9161", "#808080", "#000000", "#FFFFFF"]
            require-default-class: true
      """
    And the repository contains:
      | path       | content |
      | docs/a.md  | ```mermaid\nflowchart LR\naccTitle: T\naccDescr: D\nA-->B\n``` |
      | docs/b.md  | ```mermaid\nstateDiagram-v2\naccTitle: T\naccDescr: D\n[*] --> Alpha\n``` |
    When I invoke the CLI with "md|mermaid|validate|--output|json"
    Then the exit code is 1
    And stdout contains "classDef default"

  Scenario: A default class missing its stroke or text colour is refused
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      scan:
        exclude-directories:
          - vendored
      policies:
        markdown:
          mermaid:
            authoring-rule: rendered
            node-label-graphemes: 32
            edge-label-graphemes: 24
            fill-colors: ["#0173B2", "#DE8F05", "#029E73", "#CC78BC", "#CA9161", "#808080", "#000000", "#FFFFFF"]
            edge-colors: ["#0173B2", "#DE8F05", "#029E73", "#CC78BC", "#CA9161", "#808080", "#000000", "#FFFFFF"]
            text-colors: ["#0173B2", "#DE8F05", "#029E73", "#CC78BC", "#CA9161", "#808080", "#000000", "#FFFFFF"]
            require-default-class: true
      """
    And the repository contains:
      | path       | content |
      | docs/a.md  | ```mermaid\nflowchart LR\naccTitle: T\naccDescr: D\nA-->B\nclassDef default fill:#FFFFFF\n``` |
    When I invoke the CLI with "md|mermaid|validate|--output|json"
    Then the exit code is 1
    And stdout contains "stroke"

  Scenario: A complete default class satisfies the requirement
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      scan:
        exclude-directories:
          - vendored
      policies:
        markdown:
          mermaid:
            authoring-rule: rendered
            node-label-graphemes: 32
            edge-label-graphemes: 24
            fill-colors: ["#0173B2", "#DE8F05", "#029E73", "#CC78BC", "#CA9161", "#808080", "#000000", "#FFFFFF"]
            edge-colors: ["#0173B2", "#DE8F05", "#029E73", "#CC78BC", "#CA9161", "#808080", "#000000", "#FFFFFF"]
            text-colors: ["#0173B2", "#DE8F05", "#029E73", "#CC78BC", "#CA9161", "#808080", "#000000", "#FFFFFF"]
            require-default-class: true
      """
    And the repository contains:
      | path       | content |
      | docs/a.md  | ```mermaid\nflowchart LR\naccTitle: T\naccDescr: D\nA-->B\nclassDef default fill:#FFFFFF,stroke:#000000,color:#000000\n``` |
    When I invoke the CLI with "md|mermaid|validate|--output|json"
    Then the exit code is 0

  Scenario: An undeclared diagram type is refused and a declared unparsed type receives the universal checks
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      scan:
        exclude-directories:
          - vendored
      policies:
        markdown:
          mermaid:
            authoring-rule: rendered
            node-label-graphemes: 32
            edge-label-graphemes: 24
            fill-colors: ["#0173B2", "#DE8F05", "#029E73", "#CC78BC", "#CA9161", "#808080", "#000000", "#FFFFFF"]
            edge-colors: ["#0173B2", "#DE8F05", "#029E73", "#CC78BC", "#CA9161", "#808080", "#000000", "#FFFFFF"]
            text-colors: ["#0173B2", "#DE8F05", "#029E73", "#CC78BC", "#CA9161", "#808080", "#000000", "#FFFFFF"]
            allowed-types:
              - flowchart
              - sequenceDiagram
      """
    And the repository contains:
      | path       | content |
      | docs/a.md  | ```mermaid\nmindmap\naccTitle: T\naccDescr: D\n  root\n``` |
      | docs/b.md  | ```mermaid\nsequenceDiagram\nrect rgb(1, 2, 3)\nA->>B: hi\nend\n``` |
    When I invoke the CLI with "md|mermaid|validate|--output|json"
    Then the exit code is 1
    And stdout contains "mindmap"
    And stdout contains "accessible title"
    And stdout contains "outside a classDef"

  Scenario: A pull-request number in a label is not read as a colour
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      scan:
        exclude-directories:
          - vendored
      policies:
        markdown:
          mermaid:
            authoring-rule: rendered
            node-label-graphemes: 32
            edge-label-graphemes: 24
            fill-colors: ["#0173B2", "#DE8F05", "#029E73", "#CC78BC", "#CA9161", "#808080", "#000000", "#FFFFFF"]
            edge-colors: ["#0173B2", "#DE8F05", "#029E73", "#CC78BC", "#CA9161", "#808080", "#000000", "#FFFFFF"]
            text-colors: ["#0173B2", "#DE8F05", "#029E73", "#CC78BC", "#CA9161", "#808080", "#000000", "#FFFFFF"]
            allowed-types:
              - sequenceDiagram
      """
    And the repository contains:
      | path       | content |
      | docs/a.md  | ```mermaid\nsequenceDiagram\naccTitle: T\naccDescr: D\nA->>B: fixes PR #123\n``` |
    When I invoke the CLI with "md|mermaid|validate|--output|json"
    Then the exit code is 0

  Scenario: A theme override is refused wherever it appears
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      scan:
        exclude-directories:
          - vendored
      policies:
        markdown:
          mermaid:
            authoring-rule: rendered
            node-label-graphemes: 32
            edge-label-graphemes: 24
            fill-colors: ["#0173B2", "#DE8F05", "#029E73", "#CC78BC", "#CA9161", "#808080", "#000000", "#FFFFFF"]
            edge-colors: ["#0173B2", "#DE8F05", "#029E73", "#CC78BC", "#CA9161", "#808080", "#000000", "#FFFFFF"]
            text-colors: ["#0173B2", "#DE8F05", "#029E73", "#CC78BC", "#CA9161", "#808080", "#000000", "#FFFFFF"]
            forbid-theme-overrides: true
      """
    And the repository contains:
      | path       | content |
      | docs/a.md  | ```mermaid\n%%{init: {"theme": "dark"}}%%\nflowchart LR\naccTitle: T\naccDescr: D\nA-->B\n``` |
      | docs/b.md  | ```mermaid\n---\nconfig:\n  theme: forest\n  themeVariables:\n    fontSize: 12px\n---\nflowchart LR\naccTitle: T\naccDescr: D\nA-->B\n``` |
    When I invoke the CLI with "md|mermaid|validate|--output|json"
    Then the exit code is 1
    And stdout contains "theme override"

  Scenario: A class invisible on a declared canvas is refused with its measured ratio
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      scan:
        exclude-directories:
          - vendored
      policies:
        markdown:
          mermaid:
            authoring-rule: rendered
            node-label-graphemes: 32
            edge-label-graphemes: 24
            fill-colors: ["#0173B2", "#DE8F05", "#029E73", "#CC78BC", "#CA9161", "#808080", "#000000", "#FFFFFF"]
            edge-colors: ["#0173B2", "#DE8F05", "#029E73", "#CC78BC", "#CA9161", "#808080", "#000000", "#FFFFFF"]
            text-colors: ["#0173B2", "#DE8F05", "#029E73", "#CC78BC", "#CA9161", "#808080", "#000000", "#FFFFFF"]
            canvas-colors: ["#FFFFFF", "#0D1117"]
      """
    And the repository contains:
      | path       | content |
      | docs/a.md  | ```mermaid\nflowchart LR\naccTitle: T\naccDescr: D\nA-->B\nclassDef shy fill:#000000,stroke:#000000,color:#FFFFFF\nclass A shy\n``` |
    When I invoke the CLI with "md|mermaid|validate|--output|json"
    Then the exit code is 1
    And stdout contains "#0D1117"
    And stdout contains "ratio"

  Scenario: A fill that passes a canvas only through its outline is accepted
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      scan:
        exclude-directories:
          - vendored
      policies:
        markdown:
          mermaid:
            authoring-rule: rendered
            node-label-graphemes: 32
            edge-label-graphemes: 24
            fill-colors: ["#0173B2", "#DE8F05", "#029E73", "#CC78BC", "#CA9161", "#808080", "#000000", "#FFFFFF"]
            edge-colors: ["#0173B2", "#DE8F05", "#029E73", "#CC78BC", "#CA9161", "#808080", "#000000", "#FFFFFF"]
            text-colors: ["#0173B2", "#DE8F05", "#029E73", "#CC78BC", "#CA9161", "#808080", "#000000", "#FFFFFF"]
            canvas-colors: ["#FFFFFF", "#0D1117"]
      """
    And the repository contains:
      | path       | content |
      | docs/a.md  | ```mermaid\nflowchart LR\naccTitle: T\naccDescr: D\nA-->B\nclassDef warm fill:#DE8F05,stroke:#000000,color:#000000\nclass A warm\n``` |
    When I invoke the CLI with "md|mermaid|validate|--output|json"
    Then the exit code is 0

  Scenario: A configuration with none of the new keys behaves as v0.7.0 did
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      scan:
        exclude-directories:
          - vendored
      policies:
        markdown:
          mermaid:
            authoring-rule: rendered
            node-label-graphemes: 32
            edge-label-graphemes: 24
            fill-colors: ["#0173B2", "#DE8F05", "#029E73", "#CC78BC", "#CA9161", "#808080", "#000000", "#FFFFFF"]
            edge-colors: ["#0173B2", "#DE8F05", "#029E73", "#CC78BC", "#CA9161", "#808080", "#000000", "#FFFFFF"]
            text-colors: ["#0173B2", "#DE8F05", "#029E73", "#CC78BC", "#CA9161", "#808080", "#000000", "#FFFFFF"]
      """
    And the repository contains:
      | path                | content |
      | plans/done/old.md   | ```mermaid\nflowchart LR\naccTitle: T\naccDescr: D\nA-->B\n``` |
      | docs/seq.md         | ```mermaid\nsequenceDiagram\nrect rgb(1, 2, 3)\nA->>B: fixes PR #123\nend\n``` |
      | docs/flow.md        | ```mermaid\n%%{init: {"theme": "dark"}}%%\nflowchart LR\naccTitle: T\naccDescr: D\nA-->B\n``` |
    When I invoke the CLI with "md|mermaid|validate|--output|json"
    Then the exit code is 0
    And stdout JSON property "inspected" is 2

  Scenario: Adapter generation without a configured agents root keeps the current tree
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      harness:
        canonical:
          agents: {name: name, description: description, grants: capabilities, denials: denies, constraints: constraints}
        profiles:
          - id: muse
            agent-adapter: {path: ".agents/agents/{name}/AGENT.md", format: front-matter, route-field: body, route: "Read {path} completely.", identity: {name: name, description: description}}
      """
    And the repository contains:
      | path                       | content                                                                 |
      | AGENTS.md                  | Canonical instruction                                                   |
      | .agents/agents/reviewer.md | ---\nname: reviewer\ndescription: Review changes\n---\nCanonical agent |
    When I invoke the CLI with "harness|adapters|generate"
    Then the exit code is 0
    And the generated adapter at ".agents/agents/reviewer/AGENT.md" contains "Read .agents/agents/reviewer.md completely."
    When I invoke the CLI with "harness|adapters|generate"
    Then the exit code is 0
    And the last adapter generation makes no repository change
    And the two runs are byte-identical
    When I invoke the CLI with "harness|adapters|validate"
    Then the exit code is 0

  Scenario: A configured canonical agents root moves discovery and adapter outputs
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      harness:
        agents-root: agents
        canonical:
          agents: {name: name, description: description, grants: capabilities, denials: denies, constraints: constraints}
        profiles:
          - id: muse
            agent-adapter: {path: "adapters/muse/agents/{name}.md", format: front-matter, route-field: body, route: "Read {path} completely.", identity: {name: name}}
      """
    And the repository contains:
      | path                       | content                                                                 |
      | AGENTS.md                  | Canonical instruction                                                   |
      | agents/reviewer.md         | ---\nname: reviewer\ndescription: Review changes\n---\nCanonical agent |
      | .agents/agents/stale.md    | Not a canonical agent                                                   |
    When I invoke the CLI with "harness|adapters|generate"
    Then the exit code is 0
    And the generated adapter at "adapters/muse/agents/reviewer.md" contains "Read agents/reviewer.md completely."
    And the generated adapter at "adapters/muse/agents/reviewer.md" does not contain ".agents/agents"
    And no generated adapter exists at ".agents/agents/reviewer/AGENT.md"
    When I invoke the CLI with "harness|adapters|validate"
    Then the exit code is 0

  Scenario Outline: A declared canonical agents root that does not exist refuses before adapter writes
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      harness:
        agents-root: agents
        canonical:
          agents: {name: name, description: description, grants: capabilities, denials: denies, constraints: constraints}
        profiles:
          - id: muse
            agent-adapter: {path: "adapters/muse/agents/{name}.md", format: front-matter, route-field: body, route: "Read {path} completely.", identity: {name: name}}
      """
    And the repository contains:
      | path      | content               |
      | AGENTS.md | Canonical instruction |
    When I invoke the CLI with "<command>"
    Then the exit code is 2
    And stderr contains "canonical agents root `agents` is missing"
    And the repository is unchanged by the inspection

    Examples:
      | command                     |
      | harness\|adapters\|generate |
      | harness\|adapters\|validate |

  Scenario Outline: A canonical agents root outside the repository refuses before adapter writes
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      harness:
        agents-root: ../outside
        canonical:
          agents: {name: name, description: description, grants: capabilities, denials: denies, constraints: constraints}
        profiles:
          - id: muse
            agent-adapter: {path: "adapters/muse/agents/{name}.md", format: front-matter, route-field: body, route: "Read {path} completely.", identity: {name: name}}
      """
    And the repository contains:
      | path      | content               |
      | AGENTS.md | Canonical instruction |
    When I invoke the CLI with "<command>"
    Then the exit code is 2
    And stderr contains "invalid canonical agents root `../outside`"
    And the repository is unchanged by the inspection

    Examples:
      | command                     |
      | harness\|adapters\|generate |
      | harness\|adapters\|validate |

  # Behaviour: RB-33
  Scenario: A path-prefixed naming surface accepts a file that carries its directory prefix
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      policies:
        markdown:
          naming:
            surfaces:
              - glob: "areas/**/*.md"
                style: path-prefixed
                separator: "--"
            exempt: []
      """
    And the repository contains:
      | path                        | content  |
      | areas/billing/bi--ledger.md | # Ledger |
    When I run the "naming" validator
    Then the exit code is 0

  Scenario: A path-prefixed naming surface reports a file whose prefix names another directory
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      policies:
        markdown:
          naming:
            surfaces:
              - glob: "areas/**/*.md"
                style: path-prefixed
                separator: "--"
            exempt: []
      """
    And the repository contains:
      | path                              | content    |
      | areas/billing/ledger--overview.md | # Overview |
    When I run the "naming" validator
    Then the exit code is 1
    And stderr contains "path-prefixed style"
    And stderr contains "prefix=bi"

  # Behaviour: RB-66
  Scenario: A kebab-case naming surface that declares a separator is refused with exit 2
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      policies:
        markdown:
          naming:
            surfaces:
              - glob: "docs/**/*.md"
                style: kebab-case
                separator: "--"
            exempt: []
      """
    When I run the "naming" validator
    Then the exit code is 2
    And stderr contains "separator"

  Scenario: A path-prefixed naming surface that declares no separator is refused with exit 2
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      policies:
        markdown:
          naming:
            surfaces:
              - glob: "areas/**/*.md"
                style: path-prefixed
            exempt: []
      """
    When I run the "naming" validator
    Then the exit code is 2
    And stderr contains "declares no separator"

  Scenario: A frontmatter iso-date key that is not a calendar date is reported
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      policies:
        markdown:
          frontmatter:
            surfaces:
              - glob: "notes/*.md"
                require: [title]
                iso-date: [published]
      """
    And the repository contains:
      | path       | content                                    |
      | notes/a.md | ---\ntitle: A\npublished: yesterday\n---\n# A |
    When I invoke the CLI with "md|frontmatter|validate"
    Then the exit code is 1
    And stderr contains "published"

  # Behaviour: RB-67
  Scenario: A frontmatter enum key outside its permitted values is reported
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      policies:
        markdown:
          frontmatter:
            surfaces:
              - glob: "notes/*.md"
                require: [title]
                enum:
                  status: [draft, final]
      """
    And the repository contains:
      | path       | content                           |
      | notes/a.md | ---\ntitle: A\nstatus: maybe\n---\n# A |
    When I invoke the CLI with "md|frontmatter|validate"
    Then the exit code is 1
    And stderr contains "status"

  # Behaviour: RB-77
  Scenario: A toolchain probe whose first output line matches its declared version passes
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      toolchains:
        entries:
          - id: probe-tool
            executable: tools/probe
            probe: [--version]
            parser: first-line
            version: "1.2.3"
            required: true
      """
    And the repository contains an executable "tools/probe" with the body:
      """
      #!/bin/sh
      echo 1.2.3
      """
    When I invoke the CLI with "toolchain|validate"
    Then the exit code is 0

  Scenario: A toolchain probe whose first output line differs from its declared version is reported
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      toolchains:
        entries:
          - id: probe-tool
            executable: tools/probe
            probe: [--version]
            parser: first-line
            version: "1.2.3"
            required: true
      """
    And the repository contains an executable "tools/probe" with the body:
      """
      #!/bin/sh
      echo 1.2.4
      """
    When I invoke the CLI with "toolchain|validate"
    Then the exit code is 1
    And stderr contains "probe-tool"

  Scenario: A toolchain probe that declares a parser without a version is refused with exit 2
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      toolchains:
        entries:
          - id: probe-tool
            executable: tools/probe
            probe: [--version]
            parser: first-line
            required: true
      """
    When I invoke the CLI with "toolchain|validate"
    Then the exit code is 2
    And stderr contains "must declare both parser and version, or neither"
