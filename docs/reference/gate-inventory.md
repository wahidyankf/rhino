# Gate Inventory

This is the one table of every check RHINO runs. Each row is a gate declared in `repo-config.yml` under `gates.entries`.
A gate on two surfaces has one row per surface. Hooks and workflows call a surface and copy no command.

A commit or a changed file is checked as a changed unit. The quick gate is global, because it includes the static
behaviour check.

| Gate                       | Surface      | Scope         | Command                                  | Tests         |
| -------------------------- | ------------ | ------------- | ---------------------------------------- | ------------- |
| public-safety-tree         | pull-request | global        | `check.sh` over the tree                 | none          |
| public-safety-range        | pre-push     | global        | `check.sh` over the pushed range         | none          |
| public-safety-range        | pull-request | global        | `check.sh` over the review range         | none          |
| public-safety-message      | pull-request | global        | `check-commit-message.sh` over messages  | none          |
| commit-message             | commit-msg   | changed files | `check-commit-message.sh`                | none          |
| commit-message             | pull-request | changed files | `check-commit-message.sh` over range     | none          |
| commit-history             | pull-request | changed files | `check-commit-range.sh` per commit       | none          |
| format-staged              | pre-commit   | changed files | `format-staged.sh`, applies the index    | none          |
| format-staged              | pull-request | changed files | `format-staged.sh`, verify-clean replay  | none          |
| staged-environment         | pre-commit   | global        | `check-tracked-paths.sh` over the index  | integration   |
| staged-environment         | pull-request | global        | `check-tracked-paths.sh`, replayed       | integration   |
| shell-lint                 | pull-request | global        | `shell-lint.sh`, every ShellCheck check  | none          |
| shellcheck-pin-tests       | pull-request | global        | `sh scripts/shellcheck.test.sh`          | unit          |
| hippo-wrapper-tests        | pull-request | global        | `sh scripts/hippo-wrapper.test.sh`       | integration   |
| quick                      | pull-request | global        | `./scripts/test-quick.sh` under HIPPO    | unit + static |
| quick                      | scheduled    | global        | `./scripts/test-quick.sh`, unfiltered    | unit + static |
| test-integration           | pull-request | project       | `pnpm run test:integration`              | integration   |
| test-e2e                   | scheduled    | project       | `pnpm run test:e2e`                      | e2e           |
| public-safety-tests        | pull-request | global        | `public-safety/tests/run.sh`             | unit          |
| repo-config                | pull-request | global        | `repo-config validate`                   | none          |
| word-budget                | pull-request | global        | `governance word-budget validate`        | none          |
| directory-map              | pull-request | global        | `governance directory-map validate`      | none          |
| check-hippo-consumer-tests | pull-request | global        | `scripts/check-hippo-consumer.test.sh`   | integration   |
| tracked-paths-tests        | pull-request | global        | `scripts/check-tracked-paths.test.sh`    | integration   |
| internal-link              | pull-request | global        | `md internal-link validate`              | none          |
| mermaid                    | pull-request | global        | `md mermaid validate`                    | none          |
| markdown-line-length       | pull-request | global        | `check-markdown-line-length.sh`          | none          |
| md-naming                  | pull-request | global        | `md naming validate`                     | none          |
| heading-hierarchy          | pull-request | global        | `md heading-hierarchy validate`          | none          |
| convention-emoji           | pull-request | global        | `convention emoji validate`              | none          |
| js-toolchain               | pull-request | global        | `node scripts/check-js-toolchain.mjs`    | none          |
| js-toolchain-tests         | pull-request | global        | `check-js-toolchain.test.mjs` via node   | unit          |
| tool-versions              | pull-request | global        | `node scripts/check-tool-versions.mjs`   | none          |
| tool-versions-tests        | pull-request | global        | its `.test.mjs` file, 99% coverage floor | unit          |
| format-staged-tests        | pull-request | global        | `bash scripts/format-staged.test.sh`     | integration   |
| js-lint                    | pull-request | global        | `pnpm run lint`, strict oxlint           | none          |
| js-typecheck               | pull-request | global        | `pnpm run typecheck`, `tsc` with checkJs | none          |
| js-audit                   | pull-request | global        | `pnpm audit --audit-level=low`           | none          |
| format-check               | pull-request | global        | `format-check.sh`, shfmt and oxfmt       | none          |

Script names in this table omit the `scripts/` prefix when their paths start there. The registry holds the full argv.
The js-toolchain test uses `node --test`. Each `go run ./cmd/rhino <command>` in the registry is shown here without its
prefix. The commands are `repo-config`, `governance`, `md`, and `convention`, and the registry holds the full argv.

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
