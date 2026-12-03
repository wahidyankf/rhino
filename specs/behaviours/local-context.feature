Feature: Machine-local agent context

  A repository declares its machine-local agent context under `context`. `context list` reads that file safely and
  prints the contexts and the dispatch machines that apply to this machine. A refused file names its file and field,
  never a value. The placeholder {machine} stands for this machine's own short hostname.

  Scenario: A repository that declares no context is refused as not configured
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      """
    When I invoke the CLI with "context|list|--output|json"
    Then the exit code is 2
    And stderr contains ""code":"rhino.config.undeclared""

  Scenario: A declared context with no local file reports none and exits 0
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      context:
        file: agent-context.local.yml
        example: agent-context.local.example.yml
      """
    When I invoke the CLI with "context|list"
    Then the exit code is 0
    And stdout contains "context: none"

  Scenario: The listing prints each entry that applies to this machine
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      context:
        file: agent-context.local.yml
        example: agent-context.local.example.yml
      """
    And the repository holds the file "agent-context.local.yml" with this text:
      """
      projects_root: "~/example-projects"
      contexts:
        - name: example-vault
          when_to_use: When a task needs my personal notes.
          path: ~/vaults/example-vault
          access: read_only
          notes:
            - Prefer the agent that runs there.
      """
    When I invoke the CLI with "context|list"
    Then the exit code is 0
    And stdout contains "projects_root: ~/example-projects"
    And stdout contains "- example-vault [read_only]"
    And stdout contains "  path: ~/vaults/example-vault"
    And stdout contains "  note: Prefer the agent that runs there."
    And stdout contains "machines: none"

  Scenario: The JSON listing is schema version 1 and states its status
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      context:
        file: agent-context.local.yml
        example: agent-context.local.example.yml
      """
    And the repository holds the file "agent-context.local.yml" with this text:
      """
      contexts:
        - name: example-vault
          when_to_use: When a task needs my personal notes.
          path: ~/vaults/example-vault
          access: read_only
      """
    When I invoke the CLI with "context|list|--output|json"
    Then the exit code is 0
    And stdout JSON property "schemaVersion" is 1
    And stdout contains ""status":"listed""

  Scenario: An entry limited to other hosts is not listed here
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      context:
        file: agent-context.local.yml
        example: agent-context.local.example.yml
      """
    And the repository holds the file "agent-context.local.yml" with this text:
      """
      contexts:
        - name: local-entry
          when_to_use: When this machine needs its notes.
          path: ~/vaults/local-entry
          access: read_only
          hosts: ["{machine}"]
        - name: other-entry
          when_to_use: When another machine needs its notes.
          path: ~/vaults/other-entry
          access: read_only
          hosts: [elsewhere-box]
      """
    When I invoke the CLI with "context|list"
    Then the exit code is 0
    And stdout contains "- local-entry [read_only]"
    And stdout does not contain "other-entry"

  Scenario: This machine is named as self and is not a dispatch target
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      context:
        file: agent-context.local.yml
        example: agent-context.local.example.yml
      """
    And the repository holds the file "agent-context.local.yml" with this text:
      """
      machines:
        - name: this-desk
          when_to_use: When this desk runs a long check.
          ssh: this-desk
          path: ~/example-projects
          hostname: "{machine}"
      """
    When I invoke the CLI with "context|list"
    Then the exit code is 0
    And stdout contains "self: this-desk"
    And stdout contains "machines: none"

  Scenario: Another machine is a dispatch target when no entry names this one
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      context:
        file: agent-context.local.yml
        example: agent-context.local.example.yml
      """
    And the repository holds the file "agent-context.local.yml" with this text:
      """
      machines:
        - name: example-server
          when_to_use: When a long check should run off this machine.
          ssh: example-server
          path: ~/example-projects
      """
    When I invoke the CLI with "context|list"
    Then the exit code is 0
    And stdout contains "self: none"
    And stdout contains "- example-server"

  Scenario: An unknown field is refused and nothing from it is printed
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      context:
        file: agent-context.local.yml
        example: agent-context.local.example.yml
      """
    And the repository holds the file "agent-context.local.yml" with this text:
      """
      surprise: example-value-123
      """
    When I invoke the CLI with "context|list"
    Then the exit code is 2
    And stderr contains "agent-context.local.yml"
    And stderr contains "unknown field"
    And stderr does not contain "surprise"
    And stderr does not contain "example-value-123"

  Scenario: A duplicate context name is refused
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      context:
        file: agent-context.local.yml
        example: agent-context.local.example.yml
      """
    And the repository holds the file "agent-context.local.yml" with this text:
      """
      contexts:
        - name: example-vault
          when_to_use: When a task needs my personal notes.
          path: ~/vaults/example-vault
          access: read_only
        - name: example-vault
          when_to_use: When a task needs the same notes again.
          path: ~/vaults/example-vault-two
          access: read_only
      """
    When I invoke the CLI with "context|list"
    Then the exit code is 2
    And stderr contains "duplicate"

  Scenario: An ssh alias that starts with a dash is refused
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      context:
        file: agent-context.local.yml
        example: agent-context.local.example.yml
      """
    And the repository holds the file "agent-context.local.yml" with this text:
      """
      machines:
        - name: example-server
          when_to_use: When a long check should run off this machine.
          ssh: "-example"
          path: ~/example-projects
      """
    When I invoke the CLI with "context|list"
    Then the exit code is 2
    And stderr contains "ssh"

  Scenario: An ssh value that is an IP address is refused
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      context:
        file: agent-context.local.yml
        example: agent-context.local.example.yml
      """
    And the repository holds the file "agent-context.local.yml" with this text:
      """
      machines:
        - name: example-server
          when_to_use: When a long check should run off this machine.
          ssh: "192.0.2.10"
          path: ~/example-projects
      """
    When I invoke the CLI with "context|list"
    Then the exit code is 2
    And stderr contains "ssh"

  Scenario: A machine path outside the tilde form is refused and its value is not printed
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      context:
        file: agent-context.local.yml
        example: agent-context.local.example.yml
      """
    And the repository holds the file "agent-context.local.yml" with this text:
      """
      machines:
        - name: example-server
          when_to_use: When a long check should run off this machine.
          ssh: example-server
          path: "/srv/example"
      """
    When I invoke the CLI with "context|list"
    Then the exit code is 2
    And stderr contains "path"
    And stderr does not contain "/srv/example"

  Scenario: A projects root outside the tilde form is refused
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      context:
        file: agent-context.local.yml
        example: agent-context.local.example.yml
      """
    And the repository holds the file "agent-context.local.yml" with this text:
      """
      projects_root: "/srv/example"
      """
    When I invoke the CLI with "context|list"
    Then the exit code is 2
    And stderr contains "projects_root"

  Scenario: A local file that is a symbolic link is refused as unsafe
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      context:
        file: agent-context.local.yml
        example: agent-context.local.example.yml
      """
    And the repository contains a symbolic link at "agent-context.local.yml" to "real-context.yml" inside it
    When I invoke the CLI with "context|list"
    Then the exit code is 2
    And stderr contains "agent-context.local.yml"

  Scenario: A local file over 64 KiB is refused before it is parsed
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      context:
        file: agent-context.local.yml
        example: agent-context.local.example.yml
      """
    And the repository contains a file "agent-context.local.yml" of 65537 bytes
    When I invoke the CLI with "context|list"
    Then the exit code is 2
    And stderr contains "agent-context.local.yml"

  Scenario: The tracked example validates when context list reads it
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      context:
        file: agent-context.local.yml
        example: agent-context.local.example.yml
      """
    And the repository holds the file "agent-context.local.example.yml" with this text:
      """
      contexts:
        - name: example-vault
          when_to_use: When a task needs my personal notes.
          path: ~/vaults/example-vault
          access: read_only
      """
    When I invoke the CLI with "context|list|--example"
    Then the exit code is 0
    And stdout contains "- example-vault [read_only]"

  Scenario: A missing tracked example is refused and nothing is listed
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      context:
        file: agent-context.local.yml
        example: agent-context.local.example.yml
      """
    When I invoke the CLI with "context|list|--example"
    Then the exit code is 2
    And stderr contains "agent-context.local.example.yml"
    And stderr contains "tracked example is absent"

  Scenario: A local file with a second YAML document is refused
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      context:
        file: agent-context.local.yml
        example: agent-context.local.example.yml
      """
    And the repository holds the file "agent-context.local.yml" with this text:
      """
      contexts:
        - name: example-vault
          when_to_use: When a task needs my personal notes.
          path: ~/vaults/example-vault
          access: read_only
      ---
      contexts: []
      """
    When I invoke the CLI with "context|list"
    Then the exit code is 2
    And stderr contains "more than one YAML document"

  Scenario: repo-config validate refuses a bad context declaration
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      context:
        file: sub/agent-context.local.yml
        example: agent-context.local.example.yml
      """
    When I invoke the CLI with "repo-config|validate"
    Then the exit code is 2
    And stderr contains "context.file"

  Scenario: A null context group is undeclared and repo-config validate accepts it
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      context:
      """
    When I invoke the CLI with "repo-config|validate"
    Then the exit code is 0

  Scenario: A linked worktree with no local file of its own reads the primary checkout's file
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      context:
        file: agent-context.local.yml
        example: agent-context.local.example.yml
      """
    And the repository is a linked worktree of a primary checkout
    And the primary checkout holds the file "repo-config.yml" with this text:
      """
      schema: rhino/repo-config/v2
      """
    And the primary checkout holds the file "agent-context.local.yml" with this text:
      """
      contexts:
        - name: example-primary
          when_to_use: When a task needs the notes.
          path: ~/vaults/example-primary
          access: read_only
      """
    When I invoke the CLI with "context|list"
    Then the exit code is 0
    And stdout contains "- example-primary [read_only]"

  Scenario: A linked worktree with relative links reads the primary checkout's file
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      context:
        file: agent-context.local.yml
        example: agent-context.local.example.yml
      """
    And the repository is a linked worktree of a primary checkout with relative links
    And the primary checkout holds the file "repo-config.yml" with this text:
      """
      schema: rhino/repo-config/v2
      """
    And the primary checkout holds the file "agent-context.local.yml" with this text:
      """
      contexts:
        - name: example-primary
          when_to_use: When a task needs the notes.
          path: ~/vaults/example-primary
          access: read_only
      """
    When I invoke the CLI with "context|list"
    Then the exit code is 0
    And stdout contains "- example-primary [read_only]"

  Scenario: The worktree's own local file wins over the primary checkout's
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      context:
        file: agent-context.local.yml
        example: agent-context.local.example.yml
      """
    And the repository is a linked worktree of a primary checkout
    And the primary checkout holds the file "repo-config.yml" with this text:
      """
      schema: rhino/repo-config/v2
      """
    And the primary checkout holds the file "agent-context.local.yml" with this text:
      """
      contexts:
        - name: example-primary
          when_to_use: When a task needs the notes.
          path: ~/vaults/example-primary
          access: read_only
      """
    And the repository holds the file "agent-context.local.yml" with this text:
      """
      contexts:
        - name: example-own
          when_to_use: When a task needs the own notes.
          path: ~/vaults/example-own
          access: read_only
      """
    When I invoke the CLI with "context|list"
    Then the exit code is 0
    And stdout contains "- example-own [read_only]"

  Scenario: A linked worktree whose primary has no repo-config reads nothing
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      context:
        file: agent-context.local.yml
        example: agent-context.local.example.yml
      """
    And the repository is a linked worktree of a primary checkout
    And the primary checkout holds the file "agent-context.local.yml" with this text:
      """
      contexts:
        - name: example-primary
          when_to_use: When a task needs the notes.
          path: ~/vaults/example-primary
          access: read_only
      """
    When I invoke the CLI with "context|list"
    Then the exit code is 0
    And stdout contains "context: none"

  Scenario: A group-writable primary file is refused in a linked worktree
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      context:
        file: agent-context.local.yml
        example: agent-context.local.example.yml
      """
    And the repository is a linked worktree of a primary checkout
    And the primary checkout holds the file "repo-config.yml" with this text:
      """
      schema: rhino/repo-config/v2
      """
    And the primary checkout holds the file "agent-context.local.yml" with this text:
      """
      contexts:
        - name: example-primary
          when_to_use: When a task needs the notes.
          path: ~/vaults/example-primary
          access: read_only
      """
    And the primary checkout file "agent-context.local.yml" is group-writable
    When I invoke the CLI with "context|list"
    Then the exit code is 2
    And stderr contains "run chmod go-w on it"

  Scenario: A primary repo-config larger than the local file limit still counts
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      context:
        file: agent-context.local.yml
        example: agent-context.local.example.yml
      """
    And the repository is a linked worktree of a primary checkout
    And the primary checkout holds the file "repo-config.yml" of 256000 bytes
    And the primary checkout holds the file "agent-context.local.yml" with this text:
      """
      contexts:
        - name: example-primary
          when_to_use: When a task needs the notes.
          path: ~/vaults/example-primary
          access: read_only
      """
    When I invoke the CLI with "context|list"
    Then the exit code is 0
    And stdout contains "- example-primary [read_only]"

  Scenario: A linked worktree whose commondir names an unrelated repository reads nothing
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      context:
        file: agent-context.local.yml
        example: agent-context.local.example.yml
      """
    And the repository is a linked worktree of an unrelated repository that holds a context
    When I invoke the CLI with "context|list"
    Then the exit code is 0
    And stdout contains "context: none"

  Scenario: --example in a linked worktree never reads the primary checkout's example
    Given the configuration file is this text:
      """
      schema: rhino/repo-config/v2
      context:
        file: agent-context.local.yml
        example: agent-context.local.example.yml
      """
    And the repository is a linked worktree of a primary checkout
    And the primary checkout holds the file "repo-config.yml" with this text:
      """
      schema: rhino/repo-config/v2
      """
    And the primary checkout holds the file "agent-context.local.example.yml" with this text:
      """
      contexts: []
      """
    When I invoke the CLI with "context|list|--example"
    Then the exit code is 2
    And stderr contains "tracked example is absent"
