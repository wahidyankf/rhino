# Changelog

All notable changes to RHINO are recorded here. This project follows
[Semantic Versioning](https://semver.org/spec/v2.0.0.html), and released tags
are immutable — a published release is never rebuilt or replaced.

Entries describe what a consumer can observe: commands, flags, exit codes,
finding kinds, configuration keys, and output. They are not a commit list. For
the commits behind any release, see its
[comparison on GitHub](https://github.com/wahidyankf/rhino/releases).

## [Unreleased]

### Changed

- The Go directive is now 1.27.5 instead of 1.26.1, so building RHINO from source needs Go 1.27.5. Release binaries are
  built with it. No command, flag, output, or exit code changes.
- Contributors now lint with golangci-lint 2.16.0 and scan with govulncheck 1.11.0, both pinned in `go.mod`.
- The YAML library is now `go.yaml.in/yaml/v3`. No command output changes.
- The repository's public-safety scan now blocks when Git cannot list the files to screen.
- The repository's public-safety gate is now a Go program behind the same shell scripts, flags, and exit statuses, so
  running it needs the Go toolchain that `go.mod` names. It no longer needs `jq`, and it lists findings in byte order.
- The repository's JavaScript toolchain check now refuses an unfrozen install run as `pnpm with <version> install`.
- The repository's public-safety gate now screens by shape the files that hold NUL bytes or invalid UTF-8, and screens
  files whose type changed, such as a symbolic link that became a regular file.
- The public-safety `diff` surface now screens what the index holds rather than the working-tree copy, and lists the
  whole index whatever `diff.relative` says.
- The `public-safety-tests` gate now also downloads and proves the real pinned scanner on every pull request.

## [v0.20.0] — 2026-12-03

A minor release: `context list` prints this machine's agent context from a machine-local file that a repository declares
under the new `context` group, and `harness.machine-local` makes every agent-adapter family machine-local, so each
person binds their own models in a local override file that is never committed. `harness adapters generate --local`
writes only those families, for Git hooks, and `env validate` no longer reports a staged deletion. No existing command,
flag, finding kind, or configuration key is removed or renamed, and no exit code changes meaning. A repository that
declares neither new key reads and writes its adapters as before. A `context` declaration that is not valid makes
`repo-config validate`, `context list`, `harness adapters validate`, and `harness adapters generate` exit `2`. Older
binaries refuse the new keys: `context` in every command that reads the configuration, and `harness.machine-local` in
the `harness adapters` commands. Move every pinned consumer of the configuration to this release before declaring either
one.

### Added

- `context list` prints this machine's agent context from a machine-local file that the repository declares under
  `context`. The file is a plain root name and is never committed. The listing names the contexts, and the dispatch
  machines, that apply to this machine. `--example` validates the tracked example instead. A missing file prints
  `context: none` and exits `0`. An invalid file exits `2` and names the file, and the entry and field where it can. An
  unknown key is refused by its position. No message shows a value. The listing is text, or JSON with `schemaVersion`
  `1`. In a linked worktree with no local file of its own, the primary checkout's file is read, under owner and
  permission checks.
- The grouped configuration accepts the `context` group, with `file` and `example`, in `rhino/repo-config/v2`.
- `harness.machine-local`, with `file` and `example`, makes every agent-adapter family machine-local.
  `harness adapters generate` applies the local override file, which binds models per tier or per agent and can move an
  agent to another declared tier. A refusal names the key, never a value.
- `harness adapters generate --local` writes only the machine-local families, for use in Git hooks. It exits `2` and
  writes nothing when Git tracks a file it would write or remove, in any letter case, or when it cannot ask Git.
- With `harness.machine-local`: `tier-fields` may omit `effort` or name `effort-suffix`; an agent adapter may list
  `effort-values`; a profile may declare grants, denials, or constraints `unsupported`, and the agents that need one are
  not rendered for it and are named on stderr.
- With `harness.machine-local`, `harness adapters validate` reports `tracked-adapter`, `tracked-local-file`,
  `missing-example`, and `invalid-example`, and needs a Git repository.

### Changed

- With `harness.machine-local` declared, `validate` compares committed adapters only, `generate` writes only what
  changed and removes only the adapters a family's `catalog.json` records, names every other file in a family folder,
  leaves unrendered agents out of dispatch lists, and a model or effort that YAML could misread is written
  double-quoted. `generate` also exits `2` and writes nothing, rather than overwrite a differing file at an adapter path
  that no earlier generation recorded. A repository that does not declare `harness.machine-local` is read and written as
  in v0.19.0.

### Migration

To adopt `harness.machine-local`, follow [the how-to](docs/how-to/adopt-machine-local-context-and-models.md):

1. Declare `harness.machine-local` and commit the tracked example.
2. Ignore the local files and every agent-adapter family in `.gitignore`, and add them to
   `environment.staged.forbidden`.
3. Untrack the adapters with `git rm --cached`, including the files of one-file-per-agent families, in the same commit.
4. Run `rhino harness adapters generate` on each machine, and `generate --local` from hooks.

Older releases refuse `harness.machine-local` as an unknown key, so move every pinned consumer of the configuration to
this release before declaring it.

### Fixed

- `env validate` no longer reports a staged deletion under `environment.staged`. Before, committing the removal of a
  tracked file that matched `forbidden` was refused as `staged-environment-file`, so a tracked agent adapter could not
  be removed. A staged addition or change that matches `forbidden` is still reported, and `allowed` still names exact
  paths only. Gate inputs that read the Git index are unchanged.

## [v0.19.0] — 2026-11-21

A minor release: `gate wiring validate` checks a repository's registry against its hook and workflow files,
`behaviour coverage validate` checks that every scenario has its test bindings or a valid exemption, and
`gate run --entry <id>` (repeatable) runs only the named gates of a surface, so each CI level can run as its own job. A
repository's registry now keeps hooks to staged-file formatting at `pre-commit`, commit-message lint at `commit-msg`,
and the leak scan at `pre-push`, which scans the pushed range only. Everything else (tests, lint, document checks, and
the tree scan) runs at the pull-request surface, except the end-to-end target `test:e2e`, which runs on the schedule.
`scripts/test-quick.sh` now also runs lint and prints the unit coverage percentage. No existing command, flag, finding
kind, or configuration key is removed or renamed, and no exit code changes meaning. A stricter `md mermaid validate` and
the moved hooks can still change what a pinned repository sees, so read **Changed** before upgrading.

### Added

- `gate wiring validate` checks the declared lifecycle against the hook and workflow files. Rules W01 to W07 report
  findings with exit `1`. An undeclared `gates.wiring` section exits `2` with `rhino.config.undeclared`, and an
  unusable one exits `2` with `rhino.config.unusable`. The new `gates.wiring` section names `hooks.directory`, a `ci`
  that is a `directory` or a `none` reason, and an optional `local-surfaces` map of allowed lists.
- `behaviour coverage validate` checks that every scenario in a declared corpus has a unit `@scenario` reference, and
  an integration and an e2e reference or a valid exemption. Rules B01 to B09 are static: the command reads text and
  runs no test. `--rules <id,...>` runs only the named rules. The new `policies.behaviour` section declares the corpus,
  fixtures, whole-file globs, and per-level test globs.
- `gate run --entry <id>` runs only the named gates of a surface, in declaration order. The flag repeats. Without it, a
  run takes every gate on the surface. An id that the surface does not declare exits `2` with `rhino.config.undeclared`,
  so a named gate is never skipped.
- Finding kinds W01 to W07 and B01 to B09, listed in the findings reference.

### Changed

- The `pre-commit`, `commit-msg`, and `pre-push` hooks now hold only `format-staged`, `commit-message`, and
  `public-safety-range`. Before, `pre-commit` ran `format-staged`, `public-safety-tree`, and `remote-dispatch-refusal`;
  `commit-msg` ran `commit-message` and `public-safety-message`; and `pre-push` ran `public-safety-range`,
  `public-safety-tree`, `remote-dispatch-refusal`, `quick`, and the repository and document checks (`repo-config`,
  `word-budget`, `directory-map`, `quality-gates`, `harness-adapters`, `internal-link`, `mermaid`,
  `markdown-line-length`, `md-naming`, `heading-hierarchy`, and `convention-emoji`). The checks that left a hook now run
  at the pull-request surface.
- `test:quick` (`scripts/test-quick.sh`) now runs `golangci-lint` at warning severity and ends with
  `behaviour coverage validate`. Its race run covers `cmd`, `internal`, and `scripts/release-archive`, so `tests/bdd`
  and `tests/e2e` no longer run there: `tests/bdd` runs at `test:integration` on pull requests, and `tests/e2e` at
  `test:e2e` on the schedule. Its coverage line now reads `unit coverage N%` (was `deterministic-core coverage N%`).
- `md mermaid validate` measures each line of a label separately, split at line breaks such as `<br>` and `\n`, as the
  findings reference describes. It used to measure one character at a time, so a label longer than its limit was never
  reported. A label that passed before can now report `mermaid-legibility`.

## [v0.18.0] — 2026-11-14

A minor release: an `environment.vault` key may set an optional `env` to read the vault item another entry owns, so a
shared secret has one stored copy. `env pull` writes that value under the key's own name, `env push` never writes
through the reference, `env diff` compares it, and `env validate` refuses a reference that resolves to no other entry's
item. Nothing breaks: the field is optional, a manifest without it behaves as before, and no rule name, finding class,
or error code is new.

### Added

- `environment.vault` keys accept an optional `env` beside `key`, `app`, `secret`, and `field`. A key that sets `env` is
  a reference: its item is named with that environment, so it reads an item another entry owns. `env pull` writes the
  referenced item's value under the key's own name. `env push` skips the reference and never creates, edits, or compares
  the item, so the owning entry is its only writer. `env diff` compares the reference like any key. `env validate`
  reports `vault-manifest-invalid` for a reference that names no item another entry owns, whether it names no declared
  entry, an item of its own entry, or an item that only another reference names. It reports `vault-name-grammar` for an
  `env` outside the declared `environments`, and `vault-manifest-invalid` too unless another entry owns that item.
  `env pull`, `env push`, and `env diff` exit `2` on the same breach before they read the vault. A manifest without
  `env` on any key validates and runs exactly as before, and no rule name, finding class, or error code is new.

## [v0.17.0] — 2026-11-13

A minor release: `env pull`, `env push`, and `env diff` move declared secrets between the local files and the vault,
and `env validate` checks the vault manifest. A repository that declares the vault should move to this version. A
repository without an `environment.vault` key sees no change from the vault commands.

This release also contains breaking exit-status changes: `harness adapters generate` exits `2`, not `1`, when a
generated marker remains, and `toolchain provision --apply` exits `127` or `126`, not `2`, when an applied child cannot
start. Consumers that branch on those codes must update before they move to this version. The version moves in the minor
position because RHINO is in `0.x`; read **Changed — breaking** before upgrading a pinned version.

### Added

- `env pull`, `env push`, and `env diff` move the vault entries of `environment.vault` between the local files and an
  unlocked Bitwarden CLI session. `pull` writes each declared file with mode `0600` unless its entry declares one, and
  replaces a differing file only with `--force`; `push` seeds missing items. With `--overwrite`, it replaces differing
  login values, and for each file entry it uploads a new generation and keeps the newest previous one; `diff` reports
  every difference by name. Each command reports names and counts only, and refuses an unusable session before it writes
  anything. Exit codes: `0` when every selected entry is clean, identical, or written; `1` for a vault finding; `2` for
  a refusal, such as an unusable session, server, manifest, or local file, or a vault answer this build does not
  understand; `127` or `126` when `bw` is missing or cannot be executed.
- `env pull`, `env push`, and `env diff` accept `--entry <path>`, which may repeat. `env push` accepts `--overwrite`.
- New error codes `rhino.vault.unavailable` (the vault cannot be used) and `rhino.vault.refused` (the vault answered
  something the build does not understand).
- `environment.vault` declares a manifest of the secrets a repository holds: its provider and server, the item prefix,
  the closed environment set, the secret-bearing path patterns, the entries, the tracked templates, and the GitHub
  workflow references. An absent `vault` key changes nothing.
- `env validate` checks the manifest and reports six finding kinds: `vault-manifest-invalid`, `vault-name-grammar`,
  `vault-unclassified-ignored-file`, `vault-unclassified-template`, `vault-github-unlisted-reference`, and
  `vault-github-source-unknown`. Each names a path or a name, never a value. They take no allowlist entry.
- The vault check reads only Git names: the tracked and ignored paths, and the secret and variable names in tracked
  workflows. It never opens an ignored file. A tree without a Git name boundary refuses the check with exit `2`.
- `vault-github-unlisted-reference` reads the bracket forms `secrets['X']` and `secrets["X"]`, and reports the
  references it cannot resolve to one name: `secrets[dynamic]`, `secrets (whole context)`, and `secrets: inherit`.
- `vault-manifest-invalid` reports an exact entry path that another entry's glob covers, a `templates` row whose `path`
  or `for` is a glob or whose `for` names no entry, a `github.workflows` glob that is absolute, climbs with `..`, or
  leaves a `[` unclosed, a `mode` string that is not an octal file mode, and each field an entry's class never reads.
  A `prefix` has one or more kebab-case segments. An unquoted `mode`, such as `mode: 0600`, is not a finding: the
  configuration is refused when it loads (exit `2`, `rhino.config.unusable`).
- The workflow scan reads only `${{ }}` expressions and bare `if:` values. A `secrets` or `vars` word elsewhere in a
  workflow is not reported. A quoted string literal inside an expression is not read. Listed names compare
  case-insensitively, as GitHub documents for secrets and configuration variables; `findings.md` gives the sources.

### Changed

- The `--force` help text now says that `env restore` plans a backup first.

### Changed — breaking

- **`harness adapters generate` exits `2`, not `1`, when a generated marker remains.** It writes its adapters first,
  then refuses with `rhino.harness.refused`, naming each marker. `harness adapters validate` still reports the same
  marker as a finding with exit `1`.
- **`toolchain provision --apply` exits `127` or `126` when an applied child cannot start.** `127` means the child was
  not found, and `126` that it cannot be executed. Both used to exit `2` with `rhino.toolchain.failed`, which keeps its
  code. Provision children declared before it already ran.

## [v0.16.7] — 2026-11-01

A patch release: `md readme-index validate` finishes in a fraction of a second on a repository of about 3,800 files.
Users with a `readme-index` policy should move to this version.

### Fixed

- `md readme-index validate` no longer slows down quadratically with the size of the repository. It used to walk the
  whole repository again for every directory and every link it checked, so its cost grew with the square of the
  repository size. It now lists the repository once. On the maintainer's machine, a repository of about 3,800 files took
  roughly 30 seconds, and the same check now takes roughly 0.06 seconds. Other machines differ, but the cost no longer
  grows with the square. Findings, their order, and exit codes are unchanged.

## [v0.16.6] — 2026-11-01

A patch release: `--root` accepts any existing directory again, so users of v0.16.5 should move to this version.

### Fixed

- `--root` accepts any existing directory again, as v0.15.0 did. A directory reached through `..`, or one outside the
  working directory, names the repository to inspect. v0.16.5 refused such a root with "escapes the repository root".
  A root that names nothing, or names a file, is still refused with exit `2` and `rhino.repository.unusable`, and a
  `--file`, `--directory`, or `--dir` value still stays inside the chosen root.

## [v0.16.5] — 2026-10-31

Mutation gates, the toolchain runner, symbolic-link handling, and several refusal wordings are corrected. The Gherkin
behaviour suite now runs against the built binary, and CI runs the same checks as the shared structural template.

### Fixed

- A `type: mutation` gate no longer fails every commit and push in the Go port. Pre-commit runs the formatter against a
  snapshot of the staged files and writes changed bytes back to the index, keeping unstaged edits. Pull-request replays
  the candidate revision in a disposable checkout and reports a finding when a selected file changes. Mutators find
  tools in the project's `node_modules/.bin`, and they see `RHINO_GATE_SURFACE` as check children do.
- A mutation refuses a selected symbolic link, or a change outside its selection, before any write. A deleted selected
  file is removed from the index as well as the working tree.
- `gate run --output json` writes one `[gate]` finding line on stderr, not two, and reports `surface` and `completed`
  next to the documented fields.
- A model-command probe no longer fails intermittently with "file already closed" under load.
- A `toolchain validate` or `toolchain provision` run no longer fails intermittently with "could not read toolchain
  output: read |0: file already closed" when a declared tool exits quickly. A tool that prints more than the 64 KiB
  bound is now refused as emitting too much output, where it could previously hang until its timeout.
- A declared surface glob follows a symbolic link only when the link's target stays inside the repository root. A link
  that leaves the root refuses with `rhino.path.escapes-root`. A link that loops back on itself, or leads to nothing,
  refuses with `rhino.file.unreadable`.
- A file read through a directory symbolic link is refused instead of read through the link.
- `repo-config validate` checks quality-gate declarations. Gate inputs and commands are checked when the configuration
  loads, and a run-on membership key other than `reason` or `bind` is refused.
- A license digest written as all zeros keeps its text, instead of loading as a number.
- A run that a termination signal (`SIGTERM`) ends exits `143`, as `128+N` requires, instead of `130`.
- Toolchain provisioning matches on macOS. The Go port named the host `darwin`, but the contract names it `macos`, so
  every provision declaration was refused as undeclared there. Declare `platform: macos`.
- `--root` accepts a subdirectory of a repository reached through a symbolic link, such as a temporary directory under
  `/tmp` on macOS. It refused with "escapes the repository root" when the working directory kept the link's spelling.

### Added

- `repo-config` accepts `type: mutation` with a paired `mutation` contract: `apply-index` locally and `verify-clean` in
  CI. A gate that omits either half, names another operation, or runs outside pre-commit and pull-request is refused.
- `scripts/test.sh`, the full gate: the quick gate, the public-safety wrapper's suite, and a vulnerability scan with
  `govulncheck`, pinned in `go.mod`.
- The Main Test workflow runs the full gate on `ubuntu-24.04` and `macos-15` after each push to `main`, builds the
  Linux archives, and requires a macOS rebuild to match their checksums byte for byte.
- The release workflow refuses a tag whose commit has no passing Main Test run.
- The [release notes standard](https://github.com/wahidyankf/rhino/blob/01fe5c64342463b38099d2d9d2e8b30455b61c6f/repo-governance/workflows/maintenance/release-notes.md): five required sections, a
  verification block, and a full-changelog link.
- `tests/bdd`, a behaviour suite that runs all 265 scenarios in `specs/behaviours` against the built binary. Its run
  fails on a skipped or unbound scenario, and `scripts/test.sh` runs it under `-race`.
- `specs/behaviours/cli-surface.feature` covers the `version` identity, the gate child exit codes `126` and `127`, a
  gate child that interrupts RHINO, scan exclusion for Markdown validators, and toolchain output and timeout bounds.

### Changed

- The pull-request, scheduled, and release-size workflows pin `ubuntu-24.04` instead of `ubuntu-latest`.
- Refusals for an unknown quality-gate key read `unknown field`, and for an unknown harness profile list read
  `unknown variant`, as the contract's parser does.
- The emoji prohibition refusal key is `convention-emoji.prohibited`, where the Go port previously reported
  `policies.conventions.emoji.prohibited`.
- The test suite is portable to macOS.

## [v0.16.4] — 2026-10-31

Known defects: see v0.16.5; pin v0.16.5 or newer.

Every Markdown corpus honours the shared exclusion list.

### Fixed

- The shared `scan.exclude-directories` setting applies in every Markdown corpus.

## [v0.16.3] — 2026-10-31

Known defects: see v0.16.5; pin v0.16.5 or newer.

Gate arguments and environment values can name an input with `{input:...}`, and literal environment values are refused.

### Added

- `{input:...}` resolves in gate arguments and environment for the `git-index`, `explicit-range`,
  `hook-message-file`, and `push-updates` inputs.

### Changed

- Literal environment values are refused.

## [v0.16.2] — 2026-10-31

Known defects: see v0.16.5; pin v0.16.5 or newer.

Gate children receive the surface and the projected environment.

### Fixed

- Gate children receive `RHINO_GATE_SURFACE` and the projected environment.

## [v0.16.1] — 2026-10-30

Known defects: see v0.16.5; pin v0.16.5 or newer.

Release archives are assembled by the Go archiver, and the release rehearsal workflow's `tar` flag is corrected.

### Changed

- Release archives are assembled by the Go archiver under `rhino-<target>.tar.gz` names.

### Fixed

- The release rehearsal workflow's `tar` flag is corrected.

## [v0.16.0] — 2026-10-30

Known defects: see v0.16.5; pin v0.16.5 or newer. The automated build failed at this tag, so its archives were
assembled by hand.

A Go module now ships the same public contract and replaces the Rust binary: identical commands, flags, exit codes
(`0` clean, `1` findings from validators only, `2` unusable), and the same `version --json` shape
(`schemaVersion`, `version`, `commit`). Tree validators stay read-only, network-free, process-free, and
path-contained; declared gate dispatch uses the explicit process launcher. Ported cores: command parsing, grouped
v2 configuration, `repo-config` validation, `gate` list/validate/run (literal-only projection), and the
`convention emoji` validator, and the `md naming` validator (kebab-case, path-prefixed, fragment shapes, required
exemptions, last-surface-wins), the `md frontmatter` validator (leading top-level declarations, required and
forbidden keys, closed value sets, ISO calendar dates), and the `md heading-hierarchy` validator (single level-1
heading, bounded drops, fence-aware reading), and the `md internal-link` validator (inline and reference targets
resolved inside the repository, excluded sources stay valid targets), and the `metadata` validator (path-selected
governance, workflow, skill, and agent schemas over a handwritten front-matter reader that keeps forms, lines, and
duplicate keys; canonical key order, required keys, and shared value rules), the `md mermaid` validator (label length
and colour contrast over declared syntaxes), and the `md readme-index` validator (declared, required-children, and
every-directory index completeness with exact-text annotations), the `convention license` validator (configured paths,
identifiers, and digests), and the `governance vendor` validator (declared portable roots with forbidden terms and
exact term-and-path exceptions over excluded binding roots), and the `governance quality-gates` validator
(declared workflow layout with paired module directories, ordered gate and propagation headings, declared verdicts,
retired inputs, and the 1-to-3 cycle ceiling, measuring splits against the declared word budget when one governs the
entrypoint),
the `toolchain validate` probe leaf (read-only apart from its declared probe, tool output never reported), and the
`toolchain provision` leaf (plan first, `--apply` runs each declared no-shell vector in declaration order and stops
after the first failure), and the `harness adapters validate` leaf (read-only; it keeps the model each binding
recorded and never starts the declared command), and the `harness adapters generate` leaf (plan first, then the
narrow write boundary replaces each adapter family atomically; resolving tiers run their declared no-shell vector
and fall back with a warning, and markers outside owned families report as stale). Existence, link awareness, and
directory navigation
live on the application `Tree` port; the disk adapter serves them without following links, the disk toolchain
runner serves declared probes and provision vectors, and the disk adapter store and model resolver serve canonical
adapter generation. Every stable leaf now runs in the Go module; the unported-leaf refusal remains only for
categories outside this stable release. No command, flag, exit code, or configuration key was removed or renamed.

The Rust implementation is removed from this tree: `src/`, the Cargo manifests and lockfile, the Rust toolchain and
lint configuration, `xtask/`, the Rust behavior corpus under `tests/`, and the staged-Rust formatter are gone, with the
workflows, hooks, gates, and docs in this release pointing at the Go module instead. The checked-in JSON Schema stays
as the source of truth with no generator until one is ported. Lifecycle replay (`gate run` over declared surfaces)
could not report clean in this release, because gate children lacked the surface, their inputs, and mutation
isolation. v0.16.2 to v0.16.5 close those gaps.

The repository layout follows the shared structural template, and governance documents are included in this release.

### Changed

- The release cut is Go-native: `scripts/build-release.sh` builds and checksums the archives, and the procedure in
  `repo-governance/workflows/maintenance/release-cut.md` replaces the retired `cargo xtask` steps.

## [v0.15.0] — 2026-10-19

Harness adapter generation can read canonical agents from a configured root instead of only `.agents/agents/`.

### Added

- `harness` accepts an optional `agents-root` relative path naming the repository root that holds the canonical agent
  definitions. Omitted, discovery reads the historical `.agents/agents/` tree and every adapter output is byte-identical
  to generation without the key. Declared, discovery and every `{path}` route resolve against that root instead, and the
  old tree is no longer read. A root that holds nothing, climbs out of the repository, or is empty refuses before any
  write.

## [v0.14.0] — 2026-10-19

Harness adapter generation supports per-agent exact-path outputs, so a repository can keep native agent files beside
canonical sources.

### Added

- An agent adapter may declare an exact output path shaped `.agents/agents/{name}/AGENT.md`: one `{name}` placeholder
  with a literal path segment after it, under the canonical agents tree. Each rendered file is managed individually:
  generation merges instead of replacing the directory, and validation never reports surviving neighbours as stale.
  Flat `.agents/agents/{name}.md` and root `AGENTS.md` paths are still refused, so a canonical source can never be
  overwritten.

## [v0.13.0] — 2026-10-16

Formatters can opt into regular Git destinations while preserving compatibility links and partial staging.

### Added

- Gate inputs accept `kind: regular-files` with `git-index` or an explicit immutable range. Selection uses Git
  destination modes: regular and executable files are included; symbolic links, gitlinks, and deletions are excluded.
  The input supports the existing path, argument, and environment projections.
- A mutation declaring `regular-files` passes without starting its child when all bound file inputs resolve to an
  empty combined selection. Nonempty mixed selections still run. Legacy `files` inputs and check gates retain their
  existing behavior.

## [v0.12.0] — 2026-10-07

Adapter rosters follow repository declarations, so a repository can generate one, three, four, or more profiles.

### Added

- `harness adapters validate` and `generate` accept any nonempty `harness.profiles` roster. Profile identifiers remain
  opaque, and each selected profile retains its declared capability, tier, dispatch, and output checks. An empty roster
  is still refused before any write. Existing three-profile configurations continue to work unchanged.

### Fixed

- Native distribution builds remap compiler source locations under the builder's home directory, keeping those private
  paths out of the packaged executable.

## [v0.11.0] — 2026-10-04

Spawn grants follow the dispatch list. A translation can now target agents without a list, and an agent whose binding
would grant a bare spawn tool is refused, so a profile that rendered one under `v0.10.0` fails here; read **Changed**
before upgrading a pinned version.

### Changed

- **An unscoped spawn grant is refused.** A profile whose agent-adapter `dispatches` format is a member template
  `<P>({names})` declares `<P>` as its spawn tool. `harness adapters validate` and `generate` now refuse, before any
  write, an agent whose rendered field still holds a bare `<P>` member, such as `Agent` beside or instead of
  `Agent(writer)`, with `harness-dispatch-unscoped`, exit `2`. Such an agent used to render and could spawn any agent.

### Added

- **A translation for agents without a dispatch list.** A capability translation may declare `when: no-dispatches`,
  which applies to every canonical agent with no dispatch list and takes no `capability`. A profile can deny its spawn
  tool to those agents, such as `{ when: no-dispatches, field: permission, entries: { task: deny } }`, while an agent
  with a list keeps its allow map.

## [v0.10.0] — 2026-10-03

Adapter generation gains resolved models and dispatch lists, and a quality-gate family can name its own agents. Two
harness checks now refuse a configuration that generated adapters before, so the next release moves in the minor
position; read **Changed — breaking** before upgrading a pinned version.

### Changed — breaking

- **A canonical agent without a tier is refused.** When `canonical.agents.tier` is declared, `harness adapters validate`
  and `generate` refuse an agent that names no tier with `harness-tier-missing`, exit `2`. An untiered agent used to
  render with no tier fields.
- **A tier the profile does not declare is refused.** A profile with a `tiers` block must map every tier its selected
  agents name; an unmapped tier is refused with `harness-tier-undeclared`, exit `2`, where it used to render no tier
  fields. A profile with no `tiers` block is unaffected.

### Added

- **Explicitly empty tiers.** A tier may map to `{}`, leaving the model and effort to the harness. An agent adapter's
  optional `empty-tier` names the values such an agent renders, such as `{ model: inherit }`. A tier that sets only one
  of a model and an effort is refused while the configuration is read.
- **Resolved tier models.** A tier may declare `model-resolve` (`command`, `pattern`, `fallback`) with an `effort`
  instead of a pinned `model`. `harness adapters generate` alone runs the command, with no shell and a 30-second
  timeout, renders the newest matching model, and records it in the family's `provenance.json`. When the command fails
  it renders the last recorded model, or the fallback, and warns on stderr instead of failing. `harness adapters
  validate` never starts the command.
- **Dispatch lists.** `canonical.agents.dispatches` names an agent's list of agents it may dispatch, and an agent
  adapter's `dispatches` renders it as one list member through a `{names}` template or as an `allow-map` of
  `"*": deny` and one `allow` per name. Canonical agent metadata accepts the optional `dispatches` list after
  `constraints`.
- **Named gate agents.** A `policies.governance.quality-gates.gates[]` entry may declare `judge` and `repairer` agent
  names. QG08 then requires those agent files instead of `<family>-checker.md` and `<family>-fixer.md`, which stay the
  default, and each `missing-gate-agent` finding carries `role` and `agent` details.

## [v0.9.1] — 2026-10-02

A configuration that `governance quality-gates validate` already accepted behaves exactly as it did under every
command. Only `repo-config validate` now refuses what that check already refused, which is the defect fixed below, so
the version moves in the patch position.

### Fixed

- **`repo-config validate` refuses a quality-gate declaration the structure check could not apply.** A non-exact `root`
  or `agents` path, `groups` that repeat a name, use a name that is not simple, or omit `gate-group`, a repeated or
  non-simple `gates[].family`, empty or repeated gate headings, propagation headings, or verdicts, a blank retired
  input, and a `verdict-heading` outside `gate-headings` were accepted by `repo-config validate` and refused only by
  `governance quality-gates validate`. Both commands now refuse them with `rhino.config.unusable` and exit `2`, before
  any file is read. A command that does not read the key is unchanged.
- **The `v2` schema states the same rules where JSON Schema can.** `groups`, `gate-headings`, `propagation-headings`,
  and `verdicts` require at least one unique entry, and `groups`, `gate-group`, and `gates[].family` take only lowercase
  letters, digits, and hyphens. `defaults.max-cycles` is described as the default a gate run reads: it never changes
  what a gate file may declare, which stays 1 to 3.

## [v0.9.0] — 2026-10-02

`governance quality-gates validate` is a new command reading a new optional key, `policies.governance.quality-gates`. A
configuration that does not declare the key validates exactly as it did, so the version moves in the minor position and
nothing breaks.

### Added

- **`governance quality-gates validate`.** Checks the structure of a repository's bounded quality gates against what
  `policies.governance.quality-gates` declares: the workflow root holds only its README and the declared groups, each
  declared family has its gate, propagation, checker, and fixer, named `<family>-quality-gate.md` and
  `<family>-propagation.md` in the gate group and `<family>-checker.md` and `<family>-fixer.md` in the agent directory,
  no gate or propagation sits outside the gate group or names an undeclared family, each gate carries the declared
  headings in order and names only declared verdicts, each propagation carries its declared headings, no gate allows
  more than three cycles or names a retired input, every module directory sits beside its workflow and lists its
  `NNN-*.md` modules in a README, and no split workflow fits its word budget as one file. Each finding carries its rule
  as a `rule` detail, `QG01` to `QG11` apart from `QG09`, the configuration error below. Its kinds, by rule:
  `unexpected-workflow-entry` (QG01); `missing-quality-gate-file` (QG02); `misplaced-quality-gate-file` and
  `undeclared-quality-gate-family` (QG03); `missing-gate-heading` and `gate-heading-out-of-order` (QG04);
  `missing-propagation-heading` (QG05); `unbounded-gate-cycles` and `retired-gate-input` (QG06); `unknown-gate-verdict`
  (QG07); `missing-gate-agent` (QG08); `unpaired-workflow-module-directory`, `unexpected-workflow-module-entry`,
  `missing-workflow-module-index`, and `unlisted-workflow-module` (QG10); and `unnecessary-workflow-split` (QG11). The
  [findings reference](docs/reference/findings.md#quality-gates) gives each one's meaning and details.
- **`policies.governance.quality-gates`.** The declaration that command reads, added to the `v2` schema as an optional
  key. Its `defaults.max-cycles` accepts only 1, 2, or 3, in the schema and at runtime; any other value is a
  configuration error with exit `2`.

## [v0.8.0] — 2026-10-01

`md mermaid validate` gains five optional keys under `policies.markdown.mermaid`. A configuration that declares none of
them reports the same findings as `v0.7.0`, minus any the fix below removes, so the version moves in the minor position
and nothing breaks.

### Added

- **`exclude`.** Path globs the Mermaid scan leaves out, replacing `scan.exclude-directories` for that command alone, so
  an archived tree can leave the diagram check without leaving the link or metadata checks.
- **`require-default-class`.** Reports a flowchart, class, entity-relationship, or requirement diagram with no complete
  `classDef default`.
- **`allowed-types`.** Reports a diagram type outside the declared list, and applies the title, description, colour, and
  theme checks to a listed type RHINO cannot parse. A label such as `PR #123` is no longer read as a colour once the
  key is declared.
- **`forbid-theme-overrides`.** Reports an initialization directive or a front-matter theme.
- **`canvas-colors`.** Reports a filled class whose fill and outline both fall below 3:1 against a declared canvas,
  with the measured `ratio`, the `threshold`, and the `canvas`.

### Fixed

- **Accessible prose is not a label.** `accTitle:` and `accDescr:` on one line, and a multi-line `{ ... }` block, are no longer
  measured by `mermaid-legibility`, so a description that mentions `(parenthesised)` text is not reported as an
  over-long node label. This removes findings and adds none.

## [v0.7.0] — 2026-09-26

A declared surface glob can no longer pass by reading nothing behind a
symbolic link: it follows a link whose target stays inside the repository and
refuses one it cannot follow. Harness adapter validation can also report a
`Rhino generated` marker that no adapter family owns, so a region labelled as
RHINO output cannot drift unchecked. A README index tree can now require a
complete index in every directory it holds. The version moves in the minor position
because RHINO is in `0.x`; read **Changed — breaking** before upgrading a
pinned version.

### Changed — breaking

- **A surface glob follows a symbolic link inside the repository.** A
  word-budget, front-matter, heading-hierarchy, naming, or metadata surface,
  or an emoji prohibition, whose glob passed through a symbolic link matched
  nothing and exited `0`, so the files it was declared to govern were never
  read. A glob now follows a link it reaches when the link's target resolves
  inside the repository root, and reports each file by the path the glob
  matched. A configuration that passed by inspecting nothing can now report
  findings. See
  [surface globs and symbolic links](docs/reference/v0-4-configuration.md#surface-globs-and-symbolic-links).
- **A surface glob refuses a link it cannot follow.** A reached link whose
  target lies outside the root refuses with exit `2` and
  `rhino.path.escapes-root`. One that loops back into a directory it is
  already inside, or whose target does not exist, refuses with exit `2` and
  `rhino.file.unreadable`. A link no surface glob reaches, or one in a
  directory `scan.exclude-directories` names, is neither followed nor
  refused. A glob that matches nothing still exits `0`, and every other read
  still never follows a link.

### Added

- **`marker-surfaces` under `harness`, and the `stale-marker` finding.** An
  optional list of globs naming files outside every adapter family, such as a
  harness settings file. `harness adapters validate` and
  `harness adapters generate` report a matched file holding a
  `Rhino generated` line as `stale-marker` and exit `1`: no RHINO release
  writes that marker, so a region labelled as RHINO output there is owned by
  nothing and could drift unchecked. Generation still writes its adapters
  first. A file under a family root or at an exact adapter path, or in a
  directory `scan.exclude-directories` names, is never inspected. Omitted, nothing is inspected, so an existing configuration
  behaves as before. The v2 configuration schema describes the key. See
  [marker surfaces](docs/reference/v0-4-configuration.md#marker-surfaces).
- **`require-direct-children: every-directory`, and the
  `missing-readme-index-target` finding.** A README index tree can set
  `require-direct-children` to `every-directory`. `md readme-index validate`
  then requires a `README.md` in the declared directory and every directory
  under it. Each index must link every Markdown file beside it and every
  subdirectory that has its own index; a Markdown file named after a
  subdirectory, beside it, also covers that subdirectory. An index link that
  resolves to nothing in the repository is reported as
  `missing-readme-index-target` and exits `1`. A directory
  `scan.exclude-directories` names is skipped. `true` and `false` keep their
  meaning, so an existing configuration behaves as before. The v2
  configuration schema describes the value. See
  [README index completeness](docs/reference/v0-4-configuration.md#readme-index-completeness).

### Fixed

- **A pre-push run reads its update records wherever `--root` or `--output`
  appears.** `rhino --root . gate run --surface pre-push --push-updates-stdin`,
  or the same command with `--output json` first, never read standard input
  and refused with exit `2` and `rhino.input.unreadable`, although a flag may
  come before or after the command path. The parsed command, not the raw
  argument order, now decides whether standard input is read.
- **A pre-push run reads standard input only when `--push-updates-stdin`
  selects it.** `gate run --surface pre-push` read standard input to its end
  with or without the flag, so a run by hand from a terminal waited for input
  nobody meant to give. Without the flag it now never reads or waits on
  standard input, and each gate child's standard input is empty. With it, each
  child still receives the update records unmodified.
- **RHINO builds on its declared minimum Rust version again.** `Cargo.toml`
  and the README declare Rust 1.85, but the source used `if let … && let …`
  chains, which Rust 1.85 rejects, so a source build on 1.85 through 1.87
  failed. The chains are rewritten, and the crate, its tests, and `xtask` now
  check on Rust 1.85.
- **`md readme-index validate` honours `scan.exclude-directories`.** With
  `require-direct-children: true`, a direct child directory the scan excludes
  had to be linked from the index like any other; it is now skipped, as every
  other scan-based Markdown leaf skips it.
- **A JSON gate run counts the paths it changed.** The `gate run` result
  document's `summary.changed` was always `0`, even beside a `changes` list
  naming the paths a mutation gate changed. It now carries the length of
  `changes`.

## [v0.6.0] — 2026-09-25

Agent adapters can now carry an agent's skills preload and render a
per-harness agent set, so a repository migrating hand-authored agents to
canonical sources can keep each harness's behaviour. Both keys are optional and
additive. A configuration that declares neither generates byte-identical
adapters. The version moves in the minor position because RHINO is in `0.x`.
See [agent lists and selection](docs/reference/v0-4-configuration.md#agent-lists-and-selection).

This release also brings the binary back in line with its published contract
where the two had drifted. Those corrections change what some invocations
report, so read **Changed — breaking** before upgrading a pinned version.

### Changed — breaking

- **An omitted `gates` group is refused.** `gate list`, `gate validate`, and
  `gate run` now exit `2` with `rhino.config.undeclared` when the
  configuration leaves the `gates` group out, as every other omitted group
  already did. They used to read the omission as an empty lifecycle and report
  clean. `gates: {}` still declares a repository that runs no gate, and still
  exits `0`.
- **Error codes now match their published meanings.** The exit status is
  unchanged in every case below; only `error.code` under `--output json`
  moves. A caller that branches on these codes should check each one.
  - An omitted policy on a tree validator, and an omitted `harness` group,
    report `rhino.config.undeclared`, as `env` and `toolchain` already did.
    They used to report `rhino.config.unusable` and `rhino.harness.refused`.
  - A `--file` or `--directory` selection that does not exist reports
    `rhino.file.missing`. A `--file` that exists and cannot be read still
    reports `rhino.file.unreadable`. Both used to report something else: an
    absent `--file` reported `rhino.file.unreadable`, and an absent
    `--directory` reported `rhino.config.unusable`.
  - A file the run had to read and could not open reports
    `rhino.file.unreadable` rather than `rhino.config.unusable`. This covers
    a Markdown file in the walk, a README a directory map reads, and a path a
    policy declares.
  - `gate run --surface` with an unknown surface reports
    `rhino.args.unrecognized`. Leaving `--surface` out still reports
    `rhino.args.incomplete`.
  - A `gate run` input the invocation cannot supply reports by cause: a
    missing `--base`, `--head`, `--message-file`, or `--push-updates-stdin`
    reports `rhino.args.incomplete`. A `--base` or `--head` that is not a
    commit ID reports `rhino.args.unrecognized`. A missing or unreadable
    message file reports `rhino.file.missing` or `rhino.file.unreadable`. A
    malformed pre-push update record reports `rhino.input.unreadable`. A Git
    index, range, or ref the repository cannot resolve reports
    `rhino.repository.unusable`. All of these used to report
    `rhino.config.unusable`.
  - An `environment.staged` guard in a repository with no Git index reports
    `rhino.repository.unusable` rather than `rhino.config.unusable`.
  - An inconsistent `toolchains` policy reports `rhino.config.unusable`
    rather than `rhino.toolchain.failed`.
  - `env init --apply`, `env backup`, and `env restore` that fail while
    writing, creating, or renaming a file report the new
    `rhino.file.unwritable` rather than `rhino.config.unusable`.

### Added

- **`lists` on an agent adapter.** Maps a native field to the canonical agent
  metadata list `skills`, rendered in authored order: a block sequence in
  `front-matter` format, an array in `toml` format. An agent without the list
  renders no field. Any other canonical list refuses the configuration.
- **`agents` on an agent adapter.** Names the canonical agents that profile
  renders. Its `catalog.json` and `provenance.json` list only those agents,
  `harness adapters validate` reports any other file under the family root as
  `stale-adapter`, and a name with no canonical source refuses before any
  write. Omitted, every canonical agent renders as before.
- The v2 configuration schema describes both keys.
- **`rhino.file.unwritable`.** A new error code: a file that had to be
  written could not be written. Adding a code moves the minor version, because
  a caller may treat the vocabulary as closed. A harness adapter that cannot be
  written still reports `rhino.harness.refused`.

### Fixed

- **A symbolic link is never followed out of the repository.** A tree
  validator could read outside the selected root when a path passed through a
  linked directory, although the walk already skipped links. No path is now
  read through a filesystem link at any component. An internal link whose
  target lies behind one is reported as `internal-link-outside-repository`. A
  declared path behind one is never read. A license path or an environment
  example source behind one refuses the run with exit `2` and
  `rhino.file.unreadable`. An environment target behind one also refuses with
  exit `2`: `rhino.file.unwritable` where the command would write it, and
  `rhino.file.unreadable` where `env backup` would read it. A `--file` or
  `--directory` selection behind one is refused with exit `2` and
  `rhino.path.escapes-root`.
- **`env init` and `toolchain provision` plans honour `--output json`.**
  Without `--apply`, both wrote their text plan line even under
  `--output json`, so a caller piping them into `jq` failed. They now write
  one object on one line, with `status` `planned`, the planned `count`, and
  the planned `targets` or `toolchains`. Text output is unchanged. See
  [operation status documents](docs/reference/json-output.md#operation-status-documents).
- **A declared path outside the root or behind a symbolic link is never a
  quiet pass.** A directory-map tree that was absolute or climbed out of the
  root matched nothing, so the run exited `0`. So did a naming exemption, an
  internal-link source exclusion, an emoji prohibition, a word-budget or other
  surface glob, or a staged-environment pattern that did the same. Each now
  refuses with exit `2` and `rhino.config.unusable`, naming the setting and
  the value, as a license path already did. A directory-map tree, vendor root, or layer root
  behind a symbolic link was skipped as if absent. It now refuses with exit `2`
  and `rhino.file.unreadable`. An environment detector source that exists and
  cannot be read, including one behind a link, refuses the same way.
  `declared-source-unread` now means only that the source does not exist.
- **`env backup` reports the copy it made.** After copying the declared files
  it reported `"status":"planned"` and the text line `planned declared files`.
  It now reports `completed`, the `count` of files written, and the written
  `files`, and its text line reads `completed <count> declared files`. A policy
  with no eligible file also reports `completed`, with a `count` of `0`.
  `status` names the invocation's mode, not its effect. Only `env init` and
  `toolchain provision` without `--apply` report `planned`. Every executing form
  reports `completed` when it finishes, and `env init --apply` and
  `env restore` now also carry `count` and the written `targets`, so a caller
  can tell whether anything was written.

## [v0.5.0] — 2026-09-22

RHINO now reports from one closed status vocabulary and one closed error-code
vocabulary, described in [exit codes](docs/reference/exit-codes.md) and
[error codes](docs/reference/error-codes.md). The version moves in the minor
position because RHINO is in `0.x`, where that is where a breaking change goes.

### Changed — breaking

- **Exit `3` is retired.** A gate child that could not be started now reports
  `127` when it was not found and `126` when it was found and could not be
  executed — the two statuses a shell already reports for these situations. A
  gate child refused for any other reason reports `2`. A caller matching on `3`
  must be updated.
- **An internal failure reports `2`.** A panic used to reach the caller as
  SIGABRT, so the process reported `134`. It now prints
  `rhino: internal error: …` on stderr and exits `2`. The backtrace stays
  behind `RUST_BACKTRACE`.
- **A closed pipe reports `141`.** Writing to a pipe whose reader has gone away
  ends the process the way the signal says to, rather than as `134`.
- **A failed `gate run` leaves stdout empty.** It used to write a result
  document describing a run that had not happened. A caller parsing stdout can
  now rely on it holding a result or holding nothing.

### Added

- **A namespaced `error.code` in the JSON error body.** Under `--output json`
  every refusal writes one document to stderr carrying `schemaVersion`,
  `error.code`, and `error.message`. The code is drawn from a closed,
  [published vocabulary](docs/reference/error-codes.md) and is stable; the
  message is for a person and is not.
- **`--version` and `-V`**, alongside the existing `version` command.
- **A `help` command**, alongside `--help` and `-h`.

### Fixed

- **A bare invocation is a usage mistake.** `rhino` with no command prints one
  line on stderr pointing to `rhino --help`, and exits `2` rather than
  reporting success.
- **A standard-input read failure is reported.** It used to be discarded, so a
  stream that failed halfway through was indistinguishable from an empty one
  and the caller was told its input held no findings.
- **`--json` is honoured by a refusal.** The shorthand now selects the JSON
  error body the same way `--output json` does.
- **`--` ends the options.** It used to mean "forward the rest to a child",
  which nothing consumed.
- **`--help` places `--json` on the leaf that accepts it** rather than in the
  global options block, and publishes every status RHINO can report.

## [v0.4.2] — 2026-09-20

### Fixed

- **Generated harness adapters are formatter-stable.** YAML scalar values that require quoting now use YAML literal
  blocks, and generated catalog and provenance JSON uses stable pretty formatting. Regeneration no longer rewrites
  consumer formatter output.

## [v0.4.1] — 2026-09-20

### Fixed

- **Environment initialization refuses symbolic-link sources before opening or writing.** A declared example source
  is now read through a no-follow boundary. `env init --apply` returns an invocation refusal and leaves declared
  targets absent when that source is a link.

## [v0.4.0] — 2026-09-19

Breaking. **New and migrated repositories use the closed grouped
`rhino/repo-config/v2` contract.** Stable rejects predecessor schemas and has
no compatibility aliases, wrappers, or migration command.

### Added

- **Grouped v2 configuration and schema** — one typed model owns closed core
  groups, portable extensions, the checked-in Draft 2020-12 schema, and local
  offline validation. Markdown, governance, convention, lifecycle, harness,
  environment, and toolchain policy is explicit and repository-neutral.
- **Explicit operation boundaries** — typed lifecycle gates, three-profile
  adapter validation/generation, environment transactions, and toolchain
  provision plan their work before a separately declared mutation boundary.
- **Immutable schema release asset** — every release checksum manifest covers
  the four native archives and the grouped v2 schema. The release workflow
  publishes that exact checked-in schema only after it matches the typed model.

### Changed

- **Stable migration is explicit.** Convert a predecessor configuration with
  the documented owner-by-owner mapping, then validate the grouped document.
  Stable rejects predecessor schemas and does not register the retired command
  leaves or `--harness` selector.

### Fixed

- **Linked-worktree commit hooks keep a narrow message-file boundary.** At
  `commit-msg`, Rhino asks Git for that worktree's canonical `COMMIT_EDITMSG`
  path and reads only that file. A linked worktree therefore works even though
  Git keeps its message outside the checkout; another external path is refused
  before a gate child starts.
- **Gate children receive product-scoped surface metadata.** `gate run` now
  exposes its selected surface as `RHINO_GATE_SURFACE`; it no longer overwrites
  a consumer's `OSE_GATE_SURFACE` adapter variable.
- **Pull-request file gates receive their immutable changed-file selection.** A
  `files` input may bind `explicit-range` on `pull-request`, resolving only the
  repository-relative paths changed between the supplied immutable commits.
  Mutation children no longer receive every path in a large checkout merely
  because the pull-request surface selected them.
- **Environment detection now recognizes declared TypeScript schema properties
  and injected Go lookups.** An exact TypeScript detector path can declare an
  all-uppercase schema key without a redundant `process.env` read. An exact Go
  detector path recognizes the normal `gofmt` composition-root form
  `os.LookupEnv, "KEY"`; a nonliteral injected key remains an
  `unsupported-dynamic-access` finding. Both forms stay confined to the
  repository files the consumer declares.
## [v0.3.0] — 2026-09-11

Additive. **An existing consumer changes nothing but its pin.** The twelve
commands that shipped before this release read `rhino/repo-config/v1` exactly as
they did, and the six this release adds read a second schema, `ose/repo-config/v2`,
that no existing consumer declares. A repository on v1 that runs one of the new
commands gets exit `2` naming the schema it would need, never a governance
convention RHINO chose on its behalf.

Both schemas carry the validator sections. A repository declares one schema or
the other -- v1 in a leading comment, v2 in a leading key -- so a repository that
chose v2 for gate dispatch would otherwise have given up every command that
reads a surface list. The sections keep the names and shapes v1 gave them and
are read by the same code, so a rule keeps one implementation and a policy is
written in one spelling either way. What differs is requiredness: v1 requires
five sections and says so while parsing, v2 requires none and lets each command
refuse for the section it needed.

### Added

- **`ose/repo-config/v2`** — a second schema beside v1, not a replacement. Told
  apart by where the declaration is: v1 in a leading comment, v2 in a leading
  `schema:` key, so no document reads as both. Eighteen keys in a checked order:
  `schema`, `visibility`, `governance`, `model-tiers`, `scan`, `harness-parity`,
  `metadata`, `governance-word-budget`, `governance-directory-map`,
  `md-frontmatter`, `md-heading-hierarchy`, `md-internal-link`, `md-mermaid`,
  `md-naming`, `md-readme-index`, `convention-emoji`, `gates`, `extensions`.
  `schema`, `visibility`, and `gates` are required; every other key is optional
  and is refused if declared with nothing in it. A v2 document that declares no
  `scan` excludes nothing from its walks -- a repository's own answer rather
  than a default RHINO supplied.
- **`rhino gate run --surface <name>`** — runs the gates the surface selects, in
  declaration order, stopping at the first failure. Each child is started
  directly with no shell, is told which surface selected it through
  `OSE_GATE_SURFACE`, and receives everything after `--` appended to its own
  arguments. A `mutation` gate may run only at `pre-commit`. Reads `gates` in
  `ose/repo-config/v2`.
- **`rhino governance roots validate`** — the governance tree's layers and
  categories, and that no governed directory is empty. Finding kinds:
  `unknown-governance-layer`, `undeclared-governance-category`,
  `unused-local-category`, `empty-governed-directory`.
- **`rhino governance companions validate`** — companion sets: a suffix-free
  directory named after its document, an index covering every live companion,
  and contiguous ordinals when the set is ordered. Finding kinds:
  `suffixed-companion-directory`, `missing-companion-index`,
  `missing-indexed-companion`, `unindexed-companion-module`,
  `non-contiguous-companion-ordinals`, `ordinal-in-unordered-set`,
  `unordered-module-in-ordered-set`.
- **`rhino governance instructions validate`** — the five-section `AGENTS.md`
  spine in one order, and `CLAUDE.md` as exactly `@AGENTS.md`. An absent
  `CLAUDE.md` is legal. Finding kinds: `missing-canonical-instruction`,
  `missing-spine-section`, `misordered-spine-section`,
  `interrupted-instruction-spine`, `inexact-instruction-import`.
- **`rhino plan validate`** — plan structure under `plans/`: lifecycle root and
  slug form, the six required documents, one technical shape, companion
  ordinals, acceptance identifiers, and delivery order. Twenty rule identifiers
  in five families (`PLAN-LIFECYCLE-`, `PLAN-DOCUMENT-`, `PLAN-COMPANION-`,
  `PLAN-CRITERION-`, `PLAN-DELIVERY-`), frozen because more than one
  implementation reports them and a consumer compares them by equality.
  Structure only: nothing here judges whether a plan is any good.

  The delivery grammar is stated rather than inferred, because a reader that
  guesses at it reports a plan's prose as a defect. A bullet is a checklist item
  when it carries a task marker -- `- [ ]` or `- [x]` -- or when it opens with a
  bare executor label, `- [AI] …`. The label may be code-formatted once a marker
  has already made the bullet an item, so `- [x] \`[AI]\` …` is one; a quoted
  label with no marker is a plan explaining its own notation and is not. A
  bullet opening with a markdown link is never an item. A second-level heading
  is a delivery phase only when it holds items, so `## Execution Checkout`,
  `## Delivery Boundaries` and a trailing `## Related Documents` are read as the
  structure they are rather than as unnumbered phases.
- **`rhino metadata validate`** — front matter against the schema its path
  selects: `governance`, `workflow`, `skill`, or `agent`. Twenty-three finding
  kinds, all prefixed `metadata-`. Reads the new optional `metadata` section,
  which both schemas carry.
- **`model-tiers`** — an optional section in both schemas, mapping a portable
  tier (`ultra`, `plan`, `execution`, `fast`) to a harness's model and effort,
  so an agent definition can name a tier rather than a vendor's model string.
- **Exit `3`** — `gate run` only: a gate child that could not be started. Kept
  distinct from `1` because a gate that never ran says nothing about the
  repository, and reporting the second as the first would let a broken hook read
  as a caught violation.
- **A second diagnostic shape** — `path:line:column rule field message`, used by
  the six new commands and frozen by the contract they share. The validators
  that shipped earlier keep the shape they had: a consumer's stored output may
  not change because a new command arrived.

## [v0.2.0] — 2026-09-10

Additive. **An existing consumer changes nothing but its pin.** All five new
configuration sections are optional; a `repo-config.yml` that declares none of
them validates clean, and the six commands that shipped before this release
behave exactly as they did. The five new commands exit `2` naming their missing
section rather than enforcing a convention RHINO chose.

### Added

- **`rhino md naming validate`** — filenames against the style their surface
  declares. Two styles: `kebab-case`, and `path-prefixed`, where a filename
  begins with its own directory path encoded, then a declared separator, then a
  kebab-case content name. The encoded prefix is derived from the path being
  walked, so a repository declares the separator and nothing else. Reads
  `md-naming`. Finding kind: `invalid-md-name`.
- **`rhino md frontmatter validate`** — front matter against the schema its
  surface declares: `require`, `enum`, `iso-date`, and `forbid`. `forbid` is
  what lets a repository keep a rule RHINO knows nothing about without RHINO
  having to know what the rule is for. Reads `md-frontmatter`. Finding kinds:
  `unterminated-frontmatter`, `missing-frontmatter-key`,
  `invalid-frontmatter-value`, `forbidden-frontmatter-key`.
- **`rhino md heading-hierarchy validate`** — one level-1 heading per governed
  document, and no heading dropping further below its predecessor than the
  repository allows. A `#` inside a fenced block is not a heading. Reads
  `md-heading-hierarchy`. Finding kinds: `missing-h1`, `multiple-h1`,
  `heading-level-jump`.
- **`rhino md readme-index validate`** — a `README.md` in every directory of a
  declared tree, presence only. Deliberately weaker than
  `governance directory-map validate`, so a repository with many READMEs and no
  map sections can adopt this rung today and the stronger one later. Reads
  `md-readme-index`. Finding kind: `missing-readme-index`.
- **`rhino convention emoji validate`** — no emoji code point in a file matching
  a declared glob. Only the prohibition is expressible: whether an emoji belongs
  in a sentence is a judgement about meaning. This is the one command that reads
  files no Markdown corpus contains. Reads `convention-emoji`. Finding kind:
  `emoji-in-prohibited-file`.

### Changed

- `rhino --help` lists thirteen commands; `rhino md --help` lists seven.

## [v0.1.3] — 2026-09-08

### Added

- **A harness's own settings can be a prohibited instruction source.**
  `harness-parity.prohibited-instruction-fields` names a configuration file, its
  format, and one top-level key that may not carry always-on instructions — the
  same rule as "no second canonical instruction body", written in the vendor's
  syntax rather than as a path. The file stays legitimate; only the key is
  prohibited. A key nobody wrote, and a key written as an empty list, empty
  table, empty string, or `null`, are both answers rather than violations; a
  file that cannot be read in its declared format is reported, because a source
  that cannot be ruled out has not been ruled out. Optional: a repository that
  declares none is unaffected, and every existing configuration keeps working
  unchanged.

## [v0.1.2] — 2026-09-08

### Fixed

- **`harness parity validate` no longer reads the whole repository.** It read
  every file the walk listed, then used the content of almost none of them:
  every rule it applies is about the canonical instruction body, a file under a
  declared canonical or adapter root, a harness's capability declaration, a
  path a prohibited glob names, or an import — and only Markdown can express an
  import. Everything else was opened and discarded as soon as it turned out not
  to be text, which on a working tree means compiled artifacts, dialyzer
  tables, and database files. On a 4,649-file repository the command now reads
  **210 files and 1.9 MB instead of 4,649 and 98.9 MB**, and falls from
  **182 ms to 35 ms**. Output is unchanged: every command's JSON is
  byte-identical to `v0.1.1` on that repository.

### Changed

- **An unreadable file stops the run only if the run was going to read it.**
  Previously any file `harness parity validate` could not open was exit `2`,
  including files no rule it applies is about. A file matching a prohibited
  glob still stops the run whatever its kind, because that rule is about the
  path and the run has to be able to say what is in it.

### Added

- **The canonical instruction body and its adapter need not be Markdown.** They
  were always allowed to be anything the repository declared; nothing proved
  it, and narrowing what gets read is exactly the change that could have
  broken it silently.

## [v0.1.1] — 2026-09-08

### Fixed

- **Listing one directory no longer walks the whole repository.** The
  filesystem tree used the port's default `children`, which derives the answer
  from a full recursive walk — correct for any implementation and affordable
  only for the in-memory one. `governance directory-map validate` asks that
  question once per mapped directory, so on a real repository it walked the
  tree once per question and its cost grew with the repository rather than with
  what was being inspected. On a 49-map tree the command fell from **1,065 ms
  to 87 ms**, and the six-command gate that repository runs from **1,150 ms to
  178 ms**. Output is unchanged: every command's JSON is byte-identical to
  `v0.1.0` across three real repositories.

## [v0.1.0] — 2026-09-08

The first release, so everything below is new.

### Added

- **Eight commands.** `repo-config validate`, `governance word-budget validate`,
  `governance directory-map validate`, `md internal-link validate`,
  `md mermaid validate`, `md word-count inspect`, `harness parity validate`, and
  `version`.
- **A configuration contract, `repo-config.yml`.** Declared by a
  `# schema: rhino/repo-config/v1` comment before any content, with
  `rhino-cli/repo-config/v1` accepted as a predecessor alias. RHINO holds no
  default for anything it enforces: a missing required key, an unknown key
  inside a section RHINO owns, a value of the wrong type, or a declared path
  that escapes the repository root is refused rather than filled in.
- **Word budgets.** Ordered `glob`/`fail`/`warn` surfaces, last match winning,
  so a specific file can override the tree it sits in.
- **Directory maps.** Within a declared tree, every directory carries a
  `README.md` whose `## Directory Map` section names each direct sibling exactly
  once by a resolvable relative path.
- **Internal links.** Every relative Markdown link resolves, with a configurable
  list of source globs excluded from being checked — excluded as sources only,
  never removed from the set of valid targets.
- **Mermaid legibility.** Grapheme limits for node and edge labels, and declared
  palettes for fills, edges, and text, so a diagram cannot reach a colour the
  repository never approved.
- **Harness parity.** One canonical instruction body, one canonical skill bundle
  per skill, one canonical agent prompt per agent, reconciled against a declared
  roster of harnesses. A digest over the canonical files is reported on every
  run.
- **Adapters route and translate; they never copy.** Each harness declares where
  its adapters live (as a `{name}` pattern, so a file per document and a
  directory per document are both expressible), what document format they use,
  where the route sentence lives, which fields must match the canon, which are
  fixed, which are forbidden, and how each canonical capability becomes a
  permission in that harness's own vocabulary. The check is non-weakening rather
  than equality: an adapter may grant more than the canon requires, never less,
  and never what the canon denies. Semantic drift is reported apart from a
  wrong route, because they are different problems.
- **What counts as a word is declared, not assumed.** `governance-word-budget`
  takes a `count` of `letters-and-digits` or `whitespace-separated`. The two
  repositories being reconciled here already disagree, by 156 words on the same
  file, so either choice made silently would enforce a budget nobody set.
- **A capability's executable vector is read in every spelling.** The whole
  command line is what two harnesses agree on; whether it is split across
  `command` and `args` or written as one array is that vendor's syntax.
- **Quoted link syntax is not a link.** Inside a fenced block or an inline code
  span, `[name](name)` is characters a document is talking about rather than a
  destination it points at.
- **A route is compared as a sentence.** Runs of whitespace collapse on both
  sides before an adapter's route is matched against the canonical one, so an
  adapter a Markdown formatter wrapped is not drift.
- **The canon's own field names are configuration too.** A repository says
  which field of a canonical agent holds what it may do, what it may not, and
  how it must behave, and which fields every such agent must carry outright.
  RHINO ships no name for any of them, because a list read under a name nobody
  wrote comes back empty rather than missing: a guess that missed would fire no
  translation, compare nothing, and report the repository clean.
- **Only pairs are required.** A repository with harnesses may have no canonical
  skills, no canonical agents, and no capability server. What it may not do is
  declare half of anything: a root without its route or its declaration shape, an
  adapter contract without a root, or a capability server without the
  per-harness declarations
  that satisfy it. All three are still refused alongside an *empty* roster,
  where they would reconcile nothing.
- **No harness is named in the binary.** The roster is configuration; a further
  harness is one more entry rather than a new release.
- **A three-value exit contract.** `0` clean, `1` the repository violates its
  declared policy, `2` the invocation or the configuration was wrong and nothing
  was checked. On `2` standard output is empty.
- **What was inspected, always.** Every command reports how many files,
  directories, links, diagrams, or harnesses it looked at, whether or not it
  found anything, so a clean run and a run that matched nothing are never the
  same output.
- **Narrowing.** `--file`, `--directory`, and `--harness` ask a smaller question
  without giving a quieter answer; `--file -` reads a document from standard
  input.
- **Machine-readable output.** `--output json` emits one `schemaVersion: 1`
  document per run, carrying the same exit code as the human report. `--json` is
  a shorthand on `version` alone; every other command refuses it rather than
  accept two spellings of the same thing.
- **Some things are deliberately not findings.** A file that vanished mid-run, a
  file that holds no text rather than text RHINO dislikes, a non-Markdown file
  containing the canonical import, a fenced example quoting it, and a `README.md`
  index in an adapter directory are all left alone. Each was a false positive a
  real repository produced.
- **The release identity is spelled the way the tag is.** `version` reports
  `vX.Y.Z`, and `version --json` emits exactly
  `{"schemaVersion":1,"version":"vX.Y.Z","commit":"<40 hex>"}`, so a lock file
  holding a tag compares against it without reformatting. A build made outside a
  repository reports forty zeros for the commit rather than claiming a revision.
- **Read-only by construction.** The product writes nothing to the repository it
  inspects, starts no subprocess, and opens no network connection — including
  loopback. Each of those is held by a boundary-policy test rather than by
  convention.

[v0.17.0]: https://github.com/wahidyankf/rhino/releases/tag/v0.17.0
[v0.16.7]: https://github.com/wahidyankf/rhino/releases/tag/v0.16.7
[v0.16.6]: https://github.com/wahidyankf/rhino/releases/tag/v0.16.6
[v0.16.5]: https://github.com/wahidyankf/rhino/releases/tag/v0.16.5
[v0.16.4]: https://github.com/wahidyankf/rhino/releases/tag/v0.16.4
[v0.16.3]: https://github.com/wahidyankf/rhino/releases/tag/v0.16.3
[v0.16.2]: https://github.com/wahidyankf/rhino/releases/tag/v0.16.2
[v0.16.1]: https://github.com/wahidyankf/rhino/releases/tag/v0.16.1
[v0.16.0]: https://github.com/wahidyankf/rhino/releases/tag/v0.16.0
[v0.15.0]: https://github.com/wahidyankf/rhino/releases/tag/v0.15.0
[v0.14.0]: https://github.com/wahidyankf/rhino/releases/tag/v0.14.0
[v0.13.0]: https://github.com/wahidyankf/rhino/releases/tag/v0.13.0
[v0.12.0]: https://github.com/wahidyankf/rhino/releases/tag/v0.12.0
[v0.11.0]: https://github.com/wahidyankf/rhino/releases/tag/v0.11.0
[v0.10.0]: https://github.com/wahidyankf/rhino/releases/tag/v0.10.0
[v0.9.1]: https://github.com/wahidyankf/rhino/releases/tag/v0.9.1
[v0.9.0]: https://github.com/wahidyankf/rhino/releases/tag/v0.9.0
[v0.8.0]: https://github.com/wahidyankf/rhino/releases/tag/v0.8.0
[v0.7.0]: https://github.com/wahidyankf/rhino/releases/tag/v0.7.0
[v0.6.0]: https://github.com/wahidyankf/rhino/releases/tag/v0.6.0
[v0.5.0]: https://github.com/wahidyankf/rhino/releases/tag/v0.5.0
[v0.4.2]: https://github.com/wahidyankf/rhino/releases/tag/v0.4.2
[v0.4.1]: https://github.com/wahidyankf/rhino/releases/tag/v0.4.1
[v0.4.0]: https://github.com/wahidyankf/rhino/releases/tag/v0.4.0
[v0.3.0]: https://github.com/wahidyankf/rhino/releases/tag/v0.3.0
[v0.2.0]: https://github.com/wahidyankf/rhino/releases/tag/v0.2.0
[v0.1.3]: https://github.com/wahidyankf/rhino/releases/tag/v0.1.3
[v0.1.2]: https://github.com/wahidyankf/rhino/releases/tag/v0.1.2
[v0.1.1]: https://github.com/wahidyankf/rhino/releases/tag/v0.1.1
[v0.1.0]: https://github.com/wahidyankf/rhino/releases/tag/v0.1.0
