# RHINO Rules

RHINO validates repository hygiene. Rules live in [`repo-governance/`](repo-governance/README.md). Related repositories:
[`ose-projects`](docs/README.md#project-context).

Use clear, simple, natural English that non-native speakers understand, including replies. Follow
[Language](repo-governance/conventions/language.md) for writing.

## The Product

- Ship no repository-specific defaults, repository, harness, or organization names in product code;
  [vision](repo-governance/vision/README.md) draws the policy/behaviour line.
- Exit codes, `version --json`, commands, flags, and configuration keys are
  [a public contract](repo-governance/development/public-contract.md); moving is major-version work (minor while 0.x).
- Tree validators are read-only, network-free, path-contained, and start no process except read-only Git queries; the
  vision names boundaries, exceptions.

## Specifications

- `specs/` is canonical. Assess [behaviours and architecture](repo-governance/development/specification-maintenance.md)
  before changes; record verified no-ops.
- Gherkin first, prove the [red for the stated reason](repo-governance/development/test-driven-development.md), then
  implement. Write scenarios and bindings under [BDD](repo-governance/development/behaviour-driven-development.md); keep
  [the C4 model](repo-governance/development/architecture-specifications.md) true.
- Every scenario binds at unit, integration, and end-to-end level; only the last two may be exempt, with a reason;
  [review changed Gherkin](repo-governance/workflows/quality/gherkin-implementation-review.md).

## Testing

- Targets `test:quick`, `test:integration`, `test:e2e`, `test:behaviour:coverage`: one meaning each. `./scripts/test.sh`
  is the full gate, which CI runs.
- Coverage: 99% over every production package, from the unit run; no exclusions.
- Guard local compute with [`./hippo`](repo-governance/development/resource-aware-development.md), never bypassed: `124`
  read its reason, `125` replan or drain, `2` fix the call. Route
  [HIPPO and FERRET defects](repo-governance/development/upstream-tool-defects.md) to owners.

## Change Discipline

- [Understand, reuse, minimize, verify](repo-governance/principles/minimal-sufficiency.md). Record
  [new dependencies](repo-governance/development/dependency-selection.md).
- Keep `README.md`, `docs/`, and `CHANGELOG.md`
  [true to the binary](repo-governance/workflows/quality/docs-propagation.md) under
  [Diátaxis](repo-governance/conventions/documentation-architecture.md). Follow
  [code clarity](repo-governance/development/code-clarity.md).
- Never directly access [production data](repo-governance/conventions/production-data-access.md), even to read; hand a
  human the query.
- Dispatch every change to code or declarative configuration to the fitting `swe-*` agent, except a harness without
  subagents or a tool repin with no `swe-releaser`, per [SWE Delegation](repo-governance/conventions/swe-delegation.md).
- Cap [delegated agents](repo-governance/development/delegated-agent-concurrency.md) at three. Track
  [granular items](repo-governance/conventions/task-tracking.md) and a written progress record; preserve rules through
  [compaction](repo-governance/principles/governance-continuity.md),
  [ask last](repo-governance/conventions/last-resort-questions.md), and name files in
  [lowercase kebab-case](repo-governance/conventions/file-naming.md).
- Plans are working records under [`plans/`](plans/README.md), never architecture; follow the
  [plans convention](repo-governance/conventions/plans.md).
- [Quality gates](repo-governance/development/workflow/quality-gate-contract.md) need explicit request or a listed
  caller; the [execution check](repo-governance/workflows/plan/plan-execution-check.md) blocks archival.

## Version Control

- `main` refuses direct pushes. Work only at `{repository location}/worktrees/<name>/`, never a sibling `*-worktrees/`
  path, and integrate by [pull request](repo-governance/workflows/maintenance/worktree-to-pull-request.md) under
  [the integration path](repo-governance/conventions/integration-path.md), one
  [delivery unit](repo-governance/conventions/pull-request-boundaries.md) each, with an accurate
  [body](repo-governance/conventions/pull-request-body.md) and
  [merge preconditions](repo-governance/conventions/pull-request-merge.md).
- Make [thematic commits](repo-governance/conventions/thematic-commits.md) when
  [authorized](repo-governance/conventions/commit-authorization.md). Never commit prohibited
  [data](repo-governance/conventions/public-repository-data-safety.md); [public safety](scripts/public-safety/README.md)
  gates every surface first without bypass; before each push and merge, the delivery harness refuses unless a fresh
  [leak review](repo-governance/workflows/quality/pr-leak-review.md) of the exact head passes. Fix
  [hook failures](repo-governance/conventions/push-hook-verification.md) at the cause. Keep
  [working tree](repo-governance/conventions/working-tree.md) clean and
  [poll GitHub](repo-governance/conventions/github-polling.md) every three minutes.
- Cut releases only through [release cut](repo-governance/workflows/maintenance/release-cut.md); never replace a tag.

## Harnesses

- Before looking for another repository or machine, read this machine's
  [agent context](repo-governance/conventions/agent-context.md). Never commit a `*.local.yml` file or an agent adapter.
- Claude Code, Codex, OpenCode, Command Code, Muse, and Pi share rules under
  [the contract](repo-governance/conventions/coding-harness-contract.md);
  [change](repo-governance/workflows/quality/harness-propagation.md) and
  [verify](repo-governance/workflows/quality/harness-parity-verification.md) it through its workflows.
- [Rule](repo-governance/conventions/rules.md) changes automatically run
  [propagation](repo-governance/workflows/quality/rules-propagation.md); grooming needs explicit request.
