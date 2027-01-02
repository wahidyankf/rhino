# Gate Inventory

This is the one table of every check RHINO runs. Each row is a gate declared in `repo-config.yml` under `gates.entries`.
A gate on two surfaces has one row per surface. Hooks and workflows call a surface and copy no command.

Surfaces: `pc` is pre-commit, `cm` is commit-msg, `pp` is pre-push, `pr` is pull-request, and `sched` is the daily run.

The scope names what the check reads. The quick gate reads the whole tree, because it includes the static behaviour
check. A script or script directory named without a leading directory is in `scripts/`. "Its `.test.mjs` files" are the
two of that name, beside the script and in `lib/`. The registry holds the full argv. A `rhino` command runs as
`go run ./cmd/rhino <command> validate` in the registry. The Tests column names where the check's own tests are; for a
test suite, the command is the test. The tests of a `rhino` validator are beside its code.

| Gate                       | Surface | Scope            | Command                          | Tests                   |
| -------------------------- | ------- | ---------------- | -------------------------------- | ----------------------- |
| public-safety-tree         | pr      | tracked tree     | `public-safety/check.sh`         | `tests/`, `scripts/`    |
| public-safety-range        | pp      | pushed range     | `public-safety/check.sh`         | `tests/`, `scripts/`    |
| public-safety-range        | pr      | review range     | `public-safety/check.sh`         | `tests/`, `scripts/`    |
| public-safety-message      | pr      | range messages   | `check-commit-message.sh` (1)    | `tests/`, `scripts/`    |
| commit-message             | cm      | one message      | `check-commit-message.sh`        | none                    |
| commit-message             | pr      | range messages   | `check-commit-message.sh`        | none                    |
| commit-history             | pr      | range commits    | `check-commit-range.sh`          | none                    |
| format-staged              | pc      | staged files     | `format-staged.mjs`              | its `.test.mjs` files   |
| format-staged              | pr      | changed files    | `format-staged.mjs`              | its `.test.mjs` files   |
| staged-environment         | pc      | Git index        | `check-tracked-paths.mjs`        | its `.test.mjs` files   |
| staged-environment         | pr      | Git index        | `check-tracked-paths.mjs`        | its `.test.mjs` files   |
| shell-lint                 | pr      | shell files      | `shell-lint.mjs`                 | its `.test.mjs` files   |
| shellcheck-pin-tests       | pr      | ShellCheck pin   | `node --test`, 99% floor         | is the test suite       |
| hippo-wrapper-tests        | pr      | HIPPO wrapper    | `node --test`                    | is the test suite       |
| quick                      | pr      | Go, behaviours   | `test-quick.sh` under HIPPO      | `internal/`, `cmd/`     |
| quick                      | sched   | Go, behaviours   | `test-quick.sh` under HIPPO      | `internal/`, `cmd/`     |
| test-integration           | pr      | integration      | `pnpm run test:integration`      | is the test suite       |
| test-integration-tests     | pr      | its runner       | `node --test`, 99% floor         | is the test suite       |
| test-e2e                   | sched   | end-to-end tests | `pnpm run test:e2e`              | `tests/e2e/`            |
| public-safety-tests        | pr      | the leak scanner | `go test -tags=online` (2)       | is the test suite       |
| repo-config                | pr      | registry, policy | `rhino repo-config validate`     | `internal/application/` |
| word-budget                | pr      | entry documents  | `rhino governance word-budget`   | `internal/application/` |
| directory-map              | pr      | `docs`, `specs`  | `rhino governance directory-map` | `internal/application/` |
| check-hippo-consumer-tests | pr      | consumer check   | `node --test`, 99% floor         | is the test suite       |
| tracked-paths-tests        | pr      | path guard       | `node --test`, 99% floor         | is the test suite       |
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
| js-toolchain               | pr      | toolchain, CI    | `check-js-toolchain.mjs`         | its `.test.mjs` files   |
| js-toolchain-tests         | pr      | npm, toolchain   | `node --test`, 99% floor         | is the test suite       |
| tool-versions              | pr      | python3, jq, uv  | `check-tool-versions.mjs`        | its `.test.mjs` files   |
| tool-versions-tests        | pr      | version check    | `node --test`, 99% floor         | is the test suite       |
| format-staged-tests        | pr      | staged format    | `node --test`, 99% floor         | is the test suite       |
| js-lint                    | pr      | JavaScript       | `pnpm run lint`                  | none                    |
| js-typecheck               | pr      | JavaScript       | `pnpm run typecheck`             | none                    |
| js-audit                   | pr      | Node lockfile    | `pnpm audit --audit-level=low`   | none                    |
| format-check               | pr      | all sources      | `format-check.mjs`               | its `.test.mjs` files   |
| format-check-tests         | pr      | format check     | `node --test`, 99% floor         | is the test suite       |
| vuln-scan                  | pr      | called Go code   | `go tool govulncheck ./...`      | none                    |
| pip-audit                  | pr      | Python lock      | `pip-audit.sh`                   | none                    |
| semgrep                    | pr      | JS, shell, CI    | `uv run semgrep scan`            | `semgrep-rule-tests`    |
| semgrep-rule-tests         | pr      | Semgrep rules    | `uv run semgrep --test`          | is the test suite       |

(1) This script is `scripts/public-safety/check-commit-message.sh`, not the `commit-message` script of the same name in
`scripts/`.

(2) It runs the public-safety gate's packages. The `online` tag adds the test that downloads the pinned scanner and
proves it, so this gate needs the network.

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

- **Main Test** (every push to `main`): `./scripts/test.sh` runs `go tool govulncheck ./...` again, against the advisory
  database of that day.

## Dependency Scans

The repository owner owns every scan. A finding blocks the merge. Fix it by upgrading the dependency or by pinning a
patched release with an override. A waiver is allowed only when it records the finding, the reason, and a revisit date
in [security-waivers.md](./security-waivers.md).

| Gate      | Scope                         | Owner            | Failure handling                          |
| --------- | ----------------------------- | ---------------- | ----------------------------------------- |
| js-audit  | Node lockfile, every severity | repository owner | Blocks merge. Upgrade, override, or waive |
| vuln-scan | Called Go code (govulncheck)  | repository owner | Blocks merge. On `main`, fix pre-release  |
| pip-audit | Locked Python tools           | repository owner | Blocks merge. Upgrade, override, or waive |

`vuln-scan` is the `govulncheck` live check. The owner also handles its run in Main Test on `main`: a failure there
needs a fix before the next release.

## Security Rules

| Rule or check                            | Mark           | How or why                                 |
| ---------------------------------------- | -------------- | ------------------------------------------ |
| Exact dependency pins and lockfiles      | adopted        | Go, pnpm, and uv are exact and locked.     |
| Seven-day release age                    | adopted        | pnpm refuses newer ones; uv has a cutoff.  |
| Go vulnerability scan                    | adopted        | `vuln-scan` runs `govulncheck`.            |
| Node advisory audit, all severities      | adopted        | `js-audit`.                                |
| Python advisory audit                    | adopted        | `pip-audit` over the locked tools.         |
| Go static security scan                  | adopted        | `gosec`, in `quick` through golangci-lint. |
| JavaScript static security scan          | adapted        | Local Semgrep rules; no registry.          |
| Shell static security scan               | adapted        | Local Semgrep rules; no registry.          |
| Workflow static security scan            | adapted        | Local Semgrep rules; no registry.          |
| Shell static analysis                    | adopted        | `shell-lint` runs every ShellCheck check.  |
| Secret and leak scan at push and PR      | adopted        | The public-safety gates.                   |
| Protected `main` with one required check | adopted        | `quality-gate`.                            |
| Access-control code scan                 | not applicable | A local CLI with no accounts or server.    |

The Semgrep rules cover injection through `eval`, `Function`, `vm`, child processes, and workflow expressions, unsafe
deserialisation, hard-coded secrets, unsafe downloads, and world-writable file modes. They do not cover access control.

Load testing: not applicable yet, planned with k6.

## Exempt Layers and Infeasible Checks

- **Scenario exemptions**: a scenario may skip the integration or end-to-end level, but only with a reason in a
  `# Exemption(<level>): <reason>; alternative-proof: <target>` comment. `behaviour coverage validate` checks each one.
  The unit level is never exempt.
- **Network denial**: `test:quick` runs its unit suite under `unshare -rn`, which denies the network, where the host
  allows user namespaces. Where the host refuses them, the suite runs without denial, and the static lint ban on network
  packages still applies.
