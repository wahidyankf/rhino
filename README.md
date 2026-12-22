# 🦏 RHINO

**Repository Hygiene & INtegration Orchestrator** checks that a repository matches the policy it explicitly declares. It
ships no repository, organization, harness, tree, or threshold defaults.

[![Quality gate][ci-badge]][ci] [![Go](https://img.shields.io/badge/go-1.26-00ADD8)](https://go.dev/)
[![Platforms](https://img.shields.io/badge/platforms-macOS%20%7C%20Linux-lightgrey)](#install)
[![License](https://img.shields.io/badge/license-MIT-blue)](./LICENSE)

<p align="center">
  <img src="./.github/rhino-project-illustration.png" alt="RHINO mascot illustration" width="320">
</p>

RHINO validates declared Markdown, governance, lifecycle, harness, environment, and toolchain policy. Tree validators
read local files only: they do not write, start any process except read-only Git queries, or connect to a network.
`env validate` asks Git for the staged paths when a staging guard is declared, and for the tracked and ignored names
when `environment.vault` is declared. `toolchain validate` runs each declared probe. `env pull`, `env push`, and
`env diff` move declared secrets between local files and the Bitwarden CLI, only when invoked. Declared gates and
explicit operations use separate, narrow boundaries.

## Highlights

- **No policy of its own.** Every repository-specific value it enforces comes from `repo-config.yml`.
- **Grouped configuration with checked keys.** `rhino/repo-config/v2` rejects an unknown top-level key. Each policy
  validator refuses an unknown key inside the group it reads, except the emoji group, which accepts extra keys, and the
  umbrella policy keys, which no validator checks. The [grouped reference](./docs/reference/v0-4-configuration.md) lists
  each case.
- **Explicit operations.** Adapter generation, environment setup, toolchain provision, and gate execution need their own
  declared authority.
- **Stable exit meanings.** `1` means a declared policy found a violation, a vault command reported a finding, or a gate
  child failed; `2` means the invocation, configuration, or boundary was unusable; `126` and `127` mean a required child
  (a gate child, the Bitwarden CLI, or a provision child) could not be executed or was not found, the same two things a
  shell reports with those numbers. A signal ends the process as `128+N`, never as a value in the result range.
- **Machine-readable results.** `--output json` keeps programmatic callers out of human prose.

## Install

The download and extraction sequence below was not exercised during this documentation pass.

Source validation evidence does not verify a downloaded release artifact.

Download a published, immutable release tag and verify its checksum before extracting it. Each release carries one
checksum manifest for all four supported archives.

```sh
VERSION=REPLACE_WITH_RELEASE_TAG
TARGET=aarch64-apple-darwin
BASE="https://github.com/wahidyankf/rhino/releases/download/$VERSION"

curl -fsSLO "$BASE/rhino-$TARGET.tar.gz"
curl -fsSLO "$BASE/checksums.txt"
shasum -a 256 --ignore-missing -c checksums.txt
tar -xzf "rhino-$TARGET.tar.gz"
```

Replace the placeholder with a tag from the [releases page](https://github.com/wahidyankf/rhino/releases) that is not
marked `Pre-release`; the one marked `Latest` is the newest. The grouped configuration below needs `v0.4.0` or later; a
key added later needs the release that added it, such as `v0.9.0` for `policies.governance.quality-gates`. The full
procedure, including the Linux checksum alternative and PATH installation, is in
[How to install a pinned release](./docs/how-to/install-a-pinned-release.md).

## Quick start

Create `repo-config.yml` at the repository root and declare only the policy your repository owns. This minimal example
adopts internal-link validation:

```yaml
schema: rhino/repo-config/v2
policies:
  markdown:
    internal-link:
      exclude-sources: []
```

Validate the configuration, then run its declared validator:

```console
$ rhino repo-config validate
$ rhino md internal-link validate
```

An omitted policy group makes the leaf that needs it exit `2`; it is not a clean result. Add Markdown, governance, gate,
harness, environment, and toolchain groups only when the repository can name their scope and owner.

## Lifecycle and operations

`gate list` shows declared membership across the seven closed lifecycle surfaces. `gate validate` checks membership and
pull-request composition before `gate run --surface <name>` dispatches a declared typed argv projection. A gate cannot
replace its command with arguments after `--`.

Formatter gates can opt into `regular-files` to select changed regular-file destinations from the staged index or an
immutable range; see
[how to wire RHINO into your gates](./docs/how-to/wire-rhino-into-your-gates.md#3-select-regular-git-destinations).

Environment initialization and toolchain provision plan first and require `--apply` for a declared mutation. Environment
backup and restore require a repository-relative `--dir`; restore additionally requires `--force` before it replaces an
existing target. Harness adapter generation validates the complete declared profile projection before it replaces
declared adapter families and exact adapter files. A repository may declare those agent adapters
[machine-local](./docs/how-to/adopt-machine-local-context-and-models.md), so that each person binds models in a file Git
ignores.

## v0.3 to v0.4 migration

The stable binary's v0.4 configuration contract accepts only the grouped schema. It rejects predecessor schemas and does
not provide aliases, compatibility wrappers, or a migration command. Create an explicit grouped configuration and
validate it locally before using the stable binary.

[How to migrate from v0.3 to v0.4](./docs/how-to/migrate-to-v0-4.md) gives the owner-by-owner mapping and verification
sequence.

## Documentation

The documentation follows [Diátaxis](https://diataxis.fr/).

| Section                                     | Use it when                                                  |
| ------------------------------------------- | ------------------------------------------------------------ |
| [Tutorials](./docs/tutorials/README.md)     | You are learning the product surface.                        |
| [How-to guides](./docs/how-to/README.md)    | You have a concrete maintenance goal.                        |
| [Reference](./docs/reference/README.md)     | You need an exact command, flag, code, or configuration key. |
| [Explanation](./docs/explanation/README.md) | You need the design reasoning.                               |

The [specifications tree](./specs/README.md) is canonical. If documentation and the executable Gherkin corpus disagree,
the corpus wins.

## Testing and releases

Working on RHINO itself, `mise install` provides the pinned Node.js and pnpm, and `pnpm install --frozen-lockfile`
installs the Git hooks and generates your machine-local agent adapters; a pull or branch change refreshes them. A
`git pull --rebase` over your own commits refreshes before it replays them, so run
`bash scripts/generate-local-adapters.sh` afterwards if they change an agent. Python 3 must also be on `PATH`: the
toolchain tests and the CI Node retirement helper run `python3`, with the standard library only.

Every change must pass the pull-request gate. It replays the local hooks and runs the quick gate,
`./scripts/test-quick.sh`, which holds the unit tests and the static behaviour check. It also runs the integration
target, `./scripts/test-integration.sh`, which runs the tagged integration suites, including the behaviour corpus in
`tests/bdd`, where every scenario in the specifications runs against the built binary. The daily Scheduled workflow runs
the quick gate and the end-to-end target, `go test ./tests/e2e/...`. Each push to `main` runs the full gate,
`./scripts/test.sh`, on Linux and macOS in the Main Test workflow. A release tag builds only from a commit whose Main
Test run passed. The steps are in the [release cut](./repo-governance/workflows/maintenance/release-cut.md), and every
release's notes follow the [release notes standard](./repo-governance/workflows/maintenance/release-notes.md).

## Project status

RHINO is a pre-1.0 product released in the `0.x` line, where a breaking change moves the minor version; the
[changelog](./CHANGELOG.md) records each release. Since `v0.4.0`, stable accepts the grouped contract only, rather than
carrying an unbounded compatibility layer. Published tags and assets are immutable.

Contributor rules for maintainers and automated agents start at [AGENTS.md](./AGENTS.md). External contributions are
currently closed while the engineering patterns stabilize.

## Project context

RHINO is one of eight **`ose-projects`** repositories, with `hippo`, `ose-public`, `beaver-nest`, `ose-rules`,
`py-typekit`, `ex-bdd`, and [`ose-private`](https://github.com/wahidyankf/ose-private) (Private), and remains usable on
its own. The label is navigation only, not product coupling: repositories choose their own policy, version, release
cadence, and configuration. See [project context](./docs/README.md#project-context) for each one's link and
relationship.

[ci-badge]: https://github.com/wahidyankf/rhino/actions/workflows/pr-quality-gate.yml/badge.svg
[ci]: https://github.com/wahidyankf/rhino/actions/workflows/pr-quality-gate.yml
