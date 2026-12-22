# Integration Path

This repository practises trunk-based development. `main` is the trunk, every branch off it is short-lived, and history
stays linear. It takes the scaled variant, where work reaches the trunk through a pull request rather than a direct
commit, so the shorthand "commit to trunk" never applies here.

Local `main` has no executable path to `origin/main`: the `main` ruleset refuses direct pushes, force pushes, and branch
deletion for every actor, including the repository owner. There is no bypass.

## Requirements

- Work on a branch dedicated to it, in a Git worktree under `worktrees/<name>/` at the repository root. That directory
  is ignored apart from its placeholder, so a worktree never enters history, and it is excluded from every scanner.
- Initialize a new worktree from its own root, before any Git mutation or gate run, with
  `./hippo run --class transactional --resource-tier standard --disk-path . -- pnpm install --frozen-lockfile`, after
  `mise install` has provided the pinned Node.js and pnpm, with `python3` on `PATH`. That activates its hooks and
  [generates its agent adapters](coding-harness-contract/002-adapter-generation-hooks.md); a worktree whose hooks never
  ran pushes unverified work.
- Sync before starting and before resuming: `git fetch origin`, then `git rebase origin/main`. Never auto-stash,
  discard, or blindly auto-resolve. An unclean tree stops the work. Resolve only owned, already settled conflicts under
  [authorized task sync](no-destructive-git-operations/001-authorized-task-branch-sync.md); foreign work, uncertain
  intent, or a new material choice stops the sync and goes to its owner. When the sync brings in commits the branch
  lacked, read the whole incoming diff and reconcile the current task against it before continuing. A rebase of a branch
  already pushed needs a force push, which follows [no destructive Git operations](no-destructive-git-operations.md).
- Provision at most one worktree per plan or task and reuse it for every delivery unit that work produces. A second
  `git worktree add` for the same work is a defect. Units land serially: land one, sync from `origin/main`, branch the
  next in the same directory.
- Open one pull request per [delivery boundary](pull-request-boundaries.md), as a draft, and merge only when the
  [merge preconditions](pull-request-merge.md) hold.
- Reconcile local `main` after every merge. The pull request lands from a `worktrees/` checkout, so `origin/main` moves
  and the primary checkout's `main` does not. Git reports no error; that checkout is simply behind. It is also where
  releases are cut, so leaving it stale means the next cut reads a `main` that is not `main`. Run `git fetch origin`,
  then `git merge --ff-only origin/main` there, and prove it with `git rev-list --left-right --count HEAD...origin/main`
  reading `0 0`. Where a clone has no primary checkout — verify with `git worktree list`, never with
  `git rev-parse --is-bare-repository`, which answers for the checkout it runs in — `git fetch origin main:main` does
  the same job. No hook can enforce this: it runs after the merge, in a checkout the merge never touched.
- Keep history linear; never merge `main` into a task branch.
- A task branch is short-lived in a measurable sense: merge it the day it is created where possible, one to two days
  maximum, and past two days rebase or abandon it.
- Delete all three artifacts the work created — the worktree, the local branch, and that branch on `origin` — once every
  unit that used the worktree has landed. Confirm nothing is unpushed and nothing is running first. Retain a worktree
  whose run failed, and say so, rather than deleting the evidence.
- Cut a release from the primary checkout on local `main`, never from a `worktrees/` checkout. This repository has no
  exception to the location rule; see [release cut](../workflows/maintenance/release-cut.md).

## Why the Server Enforces It

A pull request can be opened from any checkout, including one whose hooks never ran, so
[`pr-quality-gate.yml`](../../.github/workflows/pr-quality-gate.yml) mirrors the `pre-commit`, `commit-msg`, and
`pre-push` contracts as merge-blocking checks. Repairing a failure there follows
[push-hook verification](push-hook-verification.md): fix the cause.

This convention chooses a path; it authorizes nothing. See [commit authorization](commit-authorization.md).
