# Gate Inventory

This is the one table of every check RHINO runs. Each row is a gate declared in `repo-config.yml` under `gates.entries`.
A gate on two surfaces has one row per surface. Hooks and workflows call a surface and copy no command.

Surfaces: `pc` is pre-commit, `cm` is commit-msg, `pp` is pre-push, `pr` is pull-request, and `sched` is the daily run.

The scope names what the check reads. The quick gate reads the whole tree, because it includes the static behaviour
check. A script or script directory named without a leading directory is in `scripts/`, and "its `.test.sh` file" is the
file of the same name with that suffix. The registry holds the full argv. A `rhino` command runs as
`go run ./cmd/rhino <command> validate` in the registry. The Tests column names where the check's own tests are; for a
test suite, the command is the test. The tests of a `rhino` validator are beside its code.

| Gate                       | Surface | Scope            | Command                          | Tests                   |
| -------------------------- | ------- | ---------------- | -------------------------------- | ----------------------- |
| public-safety-tree         | pr      | tracked tree     | `public-safety/check.sh`         | `public-safety/tests/`  |
| public-safety-range        | pp      | pushed range     | `public-safety/check.sh`         | `public-safety/tests/`  |
| public-safety-range        | pr      | review range     | `public-safety/check.sh`         | `public-safety/tests/`  |
| public-safety-message      | pr      | range messages   | `public-safety/check.sh`         | `public-safety/tests/`  |
| commit-message             | cm      | one message      | `check-commit-message.sh`        | none                    |
| commit-message             | pr      | range messages   | `check-commit-message.sh`        | none                    |
| commit-history             | pr      | range commits    | `check-commit-range.sh`          | none                    |
| format-staged              | pc      | staged files     | `format-staged.sh`               | its `.test.sh` file     |
| format-staged              | pr      | changed files    | `format-staged.sh`               | its `.test.sh` file     |
| staged-environment         | pc      | Git index        | `check-tracked-paths.sh`         | its `.test.sh` file     |
| staged-environment         | pr      | Git index        | `check-tracked-paths.sh`         | its `.test.sh` file     |
| shell-lint                 | pr      | shell files      | `shell-lint.sh`                  | `shellcheck.test.sh`    |
| shellcheck-pin-tests       | pr      | ShellCheck pin   | `shellcheck.test.sh`             | is the test suite       |
| hippo-wrapper-tests        | pr      | HIPPO wrapper    | `hippo-wrapper.test.sh`          | is the test suite       |
| quick                      | pr      | Go, behaviours   | `test-quick.sh` under HIPPO      | `internal/`, `cmd/`     |
| quick                      | sched   | Go, behaviours   | `test-quick.sh` under HIPPO      | `internal/`, `cmd/`     |
| test-integration           | pr      | integration      | `pnpm run test:integration`      | is the test suite       |
| test-e2e                   | sched   | end-to-end tests | `pnpm run test:e2e`              | `tests/e2e/`            |
| public-safety-tests        | pr      | the leak scanner | `public-safety/tests/run.sh`     | is the test suite       |
| repo-config                | pr      | registry, policy | `rhino repo-config validate`     | `internal/application/` |
| word-budget                | pr      | entry documents  | `rhino governance word-budget`   | `internal/application/` |
| directory-map              | pr      | `docs`, `specs`  | `rhino governance directory-map` | `internal/application/` |
| check-hippo-consumer-tests | pr      | consumer check   | `check-hippo-consumer.test.sh`   | is the test suite       |
| tracked-paths-tests        | pr      | path guard       | `check-tracked-paths.test.sh`    | is the test suite       |
| internal-link              | pr      | all Markdown     | `rhino md internal-link`         | `internal/application/` |
| mermaid                    | pr      | all Markdown     | `rhino md mermaid`               | `internal/application/` |
| markdown-line-length       | pr      | all Markdown     | `check-markdown-line-length.sh`  | none                    |
| md-naming                  | pr      | all Markdown     | `rhino md naming`                | `internal/application/` |
| heading-hierarchy          | pr      | all Markdown     | `rhino md heading-hierarchy`     | `internal/application/` |
| frontmatter                | pr      | all Markdown     | `rhino md frontmatter`           | `internal/application/` |
| readme-index               | pr      | Markdown trees   | `rhino md readme-index`          | `internal/application/` |
| gate-wiring                | pr      | hooks, workflows | `rhino gate wiring validate`     | `internal/application/` |
| behaviour-coverage         | pr      | bindings         | `rhino behaviour coverage`       | `internal/application/` |
| convention-emoji           | pr      | JSON, TOML, YAML | `rhino convention emoji`         | `internal/application/` |
| js-toolchain               | pr      | toolchain, CI    | `check-js-toolchain.mjs`         | its `.test.mjs` file    |
| js-toolchain-tests         | pr      | npm, toolchain   | `node --test`                    | is the test suite       |
| tool-versions              | pr      | python3, jq, uv  | `check-tool-versions.mjs`        | its `.test.mjs` file    |
| tool-versions-tests        | pr      | version check    | `node --test`, 99% floor         | is the test suite       |
| format-staged-tests        | pr      | staged format    | `format-staged.test.sh`          | is the test suite       |
| js-lint                    | pr      | JavaScript       | `pnpm run lint`                  | none                    |
| js-typecheck               | pr      | JavaScript       | `pnpm run typecheck`             | none                    |
| js-audit                   | pr      | Node lockfile    | `pnpm audit --audit-level=low`   | none                    |
| format-check               | pr      | all sources      | `format-check.sh`                | none                    |

## Pull-Request Jobs

The `PR Quality Gate` workflow runs every `pr` row above in exactly one job, through `--entry`.

- `Test quick`: `quick`.
- `Test integration`: `test-integration`.
- `Behaviour coverage`: `behaviour-coverage`.
- `Pull-request checks`: every other `pr` row.
- `quality-gate`: the aggregate, and the one check that protected `main` requires. It passes only when every other job
  of the workflow succeeded, so a failed, cancelled, or skipped job fails it.

## Workflow-Only Checks

These run in the pull-request workflow, outside the registry, because their input is not a repository gate input.

- **Public safety job** (global): the branch name, and the pull-request title and body. Event text has no registry
  input.
- **Pinned HIPPO bootstrap job** (every pull request, with path routing inside): Node.js provisioning, the retirement
  step, and the frozen install run on every pull request, because rule 4 fixes the retirement's position. Only the
  wrapper and policy steps run when the consumer boundary or the workflow changes.
- **Leak review** (not in CI): an independent judgement review of the exact head. It must pass before each push and
  merge, and it runs from a maintainer command center.

## Exempt Layers and Infeasible Checks

- **Scenario exemptions**: a scenario may skip the integration or end-to-end level, but only with a reason in a
  `# Exemption(<level>): <reason>; alternative-proof: <target>` comment. `behaviour coverage validate` checks each one.
  The unit level is never exempt.
- **Network denial**: `test:quick` runs its unit suite under `unshare -rn`, which denies the network, where the host
  allows user namespaces. Where the host refuses them, the suite runs without denial, and the static lint ban on network
  packages still applies.
