# RHINO Contributor and Agent Guide

RHINO checks that a repository matches the policy it declares. The `rhino` binary is the product. This guide tells
people and agents how to change RHINO safely. Start with the [README](README.md) to learn what the product does.

Write clear, simple, natural English that non-native speakers can follow, including in replies.

This repository is public. Write no private names, host names, addresses, or home paths in any file, and never commit
credentials.

## Product Rules

- Ship no repository-specific defaults. Do not put repository, organization, tree, or threshold names in product code.
  Every policy value comes from `repo-config.yml`.
- Exit codes, `version --json`, commands, flags, and configuration keys are a public contract. Changing one is a
  major-version change, or a minor change while the version is `0.x`.
- Validators are read-only, network-free, and path-contained. They start no process except read-only Git queries.
- Keep the [command reference](docs/reference/cli.md), the [exit codes](docs/reference/exit-codes.md), and the JSON
  output true to the binary. Documentation follows [Diátaxis](docs/README.md).

## Specifications and Tests

- `specs/` is canonical. Before a change, read the affected files in `specs/behaviours/` and `specs/architecture.md`.
  Record a verified no-op when nothing changes.
- Work test-first. Write the Gherkin scenario, see the test fail for the stated reason, then implement. Keep the C4
  model in `specs/architecture.md` true.
- Bind every scenario at unit, integration, and end-to-end level. Only the integration and end-to-end levels may be
  exempt, and each exemption needs a reason.
- Each test target has one meaning. `test:quick` runs the unit tests and static checks. `test:integration` runs the
  integration suites. `test:e2e` runs the end-to-end suites. `test:behaviour:coverage` checks behaviour coverage.
  `./scripts/test.sh` is the full gate that CI runs.
- Keep unit coverage at 99% or more over every production package. Add no exclusions.

## Build Commands

- Install the locked tooling and hooks with `pnpm install --frozen-lockfile`, and the scan tools with
  `uv sync --locked`.
- Build the binary with
  `./hippo run --class ephemeral --resource-tier standard --disk-path . -- go build -o dist/rhino ./cmd/rhino`.

## Compute Under HIPPO

- Run heavy commands through `./hippo` with an explicit `--resource-tier`, for example
  `./hippo run --class ephemeral --resource-tier standard --disk-path . -- <command>`. Pick the smallest tier that fits.
  Never bypass the guard.
- Exit `124`: read the reason on stderr. Exit `125`: replan the work or drain the queue. Exit `2`: fix the call. The
  [resource rule](docs/reference/resource-aware-development.md) has the details.
- A target that already runs under the guard, such as `pnpm run check:complete`, is not wrapped again.
- Report HIPPO and FERRET defects to their owners. Do not work around them in RHINO.

## Change Discipline

- Apply minimal sufficiency: understand the code, reuse what exists, change the least, and verify. Record each new
  dependency and why you need it.
- Keep `README.md`, `docs/`, and `CHANGELOG.md` true to the binary, in the same change that alters them.
- Never access production data directly, even to read. Give a person the query to run instead.
- Secrets are never committed or printed.
- Never commit prohibited data, `*.local.yml` files, or generated agent adapters.

## Version Control

- Commit or push only when the owner asked for it or an approved plan step says so. Permission for one change or one
  repository does not cover another.
- `main` refuses direct pushes. Work in a task worktree at `{repository location}/worktrees/<name>/`, and integrate it
  through a pull request.
- Never discard uncommitted work, delete a branch or stash you did not create, force push, or rewrite pushed history
  without the owner's approval for that one command.
- Each pull request holds one delivery unit and is opened as a draft. Its body says what changed, why, and how it was
  proved.
- Before each push and each merge, an independent leak review of the exact head must pass. Run it from a maintainer
  command center, never from the checkout under review. A review of an older head does not count.
- Merge only when all of these hold: the `quality-gate` check is green on the current head, the branch is current with
  `main`, every review conversation is resolved, and the leak review passed for that head.
- An agent-authored pull request merges only after it has been ready for review for at least 30 minutes. Only the owner
  waives this, for one named pull request.
- Pipeline outage: a run that is missing, cancelled, or failing because the CI service itself is down is not a pass.
  Check the service status, record what you saw, wait, and rerun; never bypass `quality-gate`. A failure that persists
  across unrelated changes is a defect to fix, not an outage.
- A suspected exposure stops the merge: contain it, rotate the credential, and never treat an earlier clean review as
  enough.
- Public-safety scans run on every surface and have no bypass. Screen pull request and release text with
  `scripts/public-safety/public-safety.sh` before you post it.
- Fix a failing hook at its cause. Never skip a hook with `--no-verify`.

## Releases

- Cut a release only by following [How to cut a release](docs/how-to/cut-a-release.md).
- Never replace a published tag. Fix a bad release with a new patch version.
