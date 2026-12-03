# Command line

Every command except `version` and `help` reads `repo-config.yml` from the selected repository root.
`rhino/repo-config/v2` is the active grouped v0.4 contract. An omitted policy group is refused by the leaf that needs
it; RHINO does not invent a policy or route an old command through a replacement.

## Grouped v0.4 leaves

- **Configuration** — `repo-config validate`
- **Lifecycle gates** — `gate list`, `gate validate`, `gate wiring validate`, `gate run --surface <name>`
- **Harness adapters** — `harness adapters validate`, `harness adapters generate`
- **Environment** — `env validate`, `env init --apply`, `env backup --dir <path>`, `env restore --dir <path> [--force]`,
  `env pull [--entry <path>] [--force]`, `env push [--entry <path>] [--overwrite]`, `env diff [--entry <path>]`
- **Toolchains** — `toolchain validate`, `toolchain provision --apply`
- **Context** — `context list [--example]`
- **Markdown** — `md frontmatter validate`, `md heading-hierarchy validate`, `md internal-link validate`,
  `md mermaid validate`, `md naming validate`, `md readme-index validate`
- **Metadata** — `metadata validate`
- **Behaviour** — `behaviour coverage validate [--rules <id,...>]`
- **Governance** — `governance word-budget validate`, `governance directory-map validate`, `governance vendor validate`,
  `governance layers validate`, `governance traceability validate`, `governance quality-gates validate`
- **Conventions** — `convention emoji validate`, `convention license validate`
- **Build identity** — `version`, `version --json`
- **Help** — `help`, `help <command path>`

`gate run` accepts only a declared closed surface: `pre-commit`, `commit-msg`, `pre-push`, `pull-request`, `main`,
`scheduled`, or `manual`. Its configuration declares every typed input, argv token, and environment projection.
Arguments after `--` are refused, so a caller cannot replace or extend a declared command.

Tree validators read files, write nothing, and use no network. Their only child processes are read-only Git queries,
such as the staging check of `env validate`. Adapter generation (including a declared `model-resolve` command), declared
gate execution, environment operations, and toolchain provision use their own explicit boundaries.

In a repository that declares `harness.machine-local`, `harness adapters generate` reads the declared override file the
way `context list` reads its own file, below. `harness adapters validate` reads only the tracked examples, never a local
file, and asks Git which files are tracked. See [machine-local adapters](v0-4-configuration.md#machine-local-adapters).

`context list` reads one declared machine-local file at the repository root. It opens the file without following a link,
refuses a file that is not regular or is over 64 KiB, starts no process, and writes nothing. In a linked worktree with
no local file, it reads the primary checkout's file only when the worktree's `.git` file, the git directory's
`commondir`, and its back-link agree. The primary's `repo-config.yml` must exist. `--example` never reads the primary.

## Options

- `-h`, `--help`
  - Accepted by: Every command
  - Meaning: Print help for the command path given, on stdout, and exit `0`.
- `-V`, `--version`
  - Accepted by: Every command
  - Meaning: Print the release identity, as `version` does, and exit `0`.
- `--root <path>`
  - Accepted by: Every command
  - Meaning: Select a repository root.
- `--output <text|json>`
  - Accepted by: Every command
  - Meaning: Select text or JSON rendering.
- `--quiet`, `--verbose`, `--no-color`
  - Accepted by: Every command
  - Meaning: Presentation-only compatibility options.
- `--file <path>`
  - Accepted by: `md mermaid validate`
  - Meaning: Repeatable repository-relative input; `-` reads standard input.
- `--directory <path>`
  - Accepted by: `governance directory-map validate`
  - Meaning: Replace the legacy directory-map tree selection.
- `--dir <path>`
  - Accepted by: `env backup`, `env restore`
  - Meaning: Required repository-relative backup directory.
- `--apply`
  - Accepted by: `env init`, `toolchain provision`
  - Meaning: Authorize the declared mutation after planning.
- `--force`
  - Accepted by: `env pull`, `env restore`
  - Meaning: Authorize replacement. `env restore` replaces only after a recoverable backup plan; `env pull` replaces a
    local file that differs from the vault. `env pull` still refuses a local file that holds no UTF-8 text, with exit
    `2`, when it reads that file. It reads a file only after the vault items for its entry are found, so with an item
    missing it reports `item-missing` and exits `1` without reading the file. Such a file must be moved or removed by
    hand.
- `--entry <path>`
  - Accepted by: `env pull`, `env push`, `env diff`
  - Meaning: Narrow the run to one declared vault entry. Repeatable. A path that is not a declared vault entry refuses
    the run.
- `--overwrite`
  - Accepted by: `env push`
  - Meaning: Replace a differing vault value. A login keeps its previous password in its history; a file keeps its
    newest previous generation and removes every older one, and only after the new generation verifies.
- `--surface <name>`
  - Accepted by: `gate run`
  - Meaning: Select one closed lifecycle surface.
- `--message-file <path>`
  - Accepted by: `gate run` at `commit-msg`
  - Meaning: Pass Git's current `COMMIT_EDITMSG` hook path only.
- `--push-updates-stdin`
  - Accepted by: `gate run` at `pre-push`
  - Meaning: Read Git update records from standard input, and hand them to each gate child.
- `--base <sha> --head <sha>`
  - Accepted by: `gate run` at `pull-request`
  - Meaning: Supply the immutable pull-request range.
- `--entry <id>`
  - Accepted by: `gate run`
  - Meaning: Run only the named gate on the surface, in declaration order. Repeatable, and a single flag is enough. With
    no `--entry`, the run takes every gate on the surface. A gate id the surface does not declare refuses the run with
    exit `2`, so a named gate is never skipped. The pull-request workflow uses it to run each level as its own parallel
    job.
- `--rules <id,...>`
  - Accepted by: `behaviour coverage validate`
  - Meaning: Run only the named rules, separated by commas, from B01 to B09. Without the flag every rule runs. A name
    that is not a rule refuses the run with exit `2`.
- `--example`
  - Accepted by: `context list`
  - Meaning: List the tracked example file, `context.example`, instead of the local file. The same validation runs over
    it. A missing example is refused.
- `--local`
  - Accepted by: `harness adapters generate`
  - Meaning: Write only the machine-local adapter families, so no tracked file changes. Without `harness.machine-local`
    the run exits `2`.
- `--json`
  - Accepted by: `version`
  - Meaning: Shorthand for `--output json`.

A flag a leaf does not accept is an invocation error. Repository-relative paths cannot be absolute or escape the
selected root.

## Exit codes

| Code    | Meaning                                                                                                |
| ------- | ------------------------------------------------------------------------------------------------------ |
| `0`     | The command completed cleanly.                                                                         |
| `1`     | A declared policy found a violation, a vault command reported a finding, or a `gate run` child failed. |
| `2`     | The invocation, root, configuration, or declared boundary was unusable.                                |
| `126`   | A required child could not be executed: a gate child, `bw`, or a provision child.                      |
| `127`   | A required child was not found: a gate child, `bw`, or a provision child.                              |
| `128+N` | RHINO was ended by signal `N`; `130` is an interrupt, `143` a termination, `141` a closed pipe.        |

## Related

- [Configuration](./configuration.md)
- [Grouped v2 Configuration](./v0-4-configuration.md)
- [Migrate to v0.4](../how-to/migrate-to-v0-4.md)
- [Exit codes](./exit-codes.md)
