---
name: worktree-to-pr
description: Take a change from a task worktree to merged on main through a pull request, the only path this repository's ruleset allows.
when_to_use: >-
  Use when a change is ready to leave its task worktree, or when starting a task that must reach main.
---

# Worktree to Pull Request

`main` refuses direct pushes for every actor, with no bypass. This is the procedure that gets a change there. The rules
behind each step live in [the workflow](../../../repo-governance/workflows/maintenance/worktree-to-pull-request.md);
this file is the sequence.

## Once per task

```sh
git -C <repo> worktree add worktrees/<name> -b worktree/<name> origin/main
cd worktrees/<name>
mise install
./hippo run --class transactional --resource-tier standard --disk-path . -- pnpm install --frozen-lockfile
```

`mise install` provides the pinned Node.js and pnpm, and `pnpm install` installs the hooks and generates the agent
adapters. Skip it and the worktree pushes unverified work with nothing local saying so.

One worktree per task, reused for every delivery unit. A second `git worktree add` for the same task is a defect.

## Per delivery unit

1. `git fetch origin && git rebase origin/main`. Never auto-stash, never auto-resolve. Read the whole incoming diff when
   the sync brings commits in.
2. Commit thematically, with authorization.
3. Pass the push leak review of every outgoing commit, then `git push`. The `pre-push` hook screens the pushed range
   commit by commit and runs the declared `quick` gate, `./scripts/test-quick.sh` under the HIPPO guard. Exit `124`
   means a limit stopped the work: retry the same invocation once it clears; `--no-verify` only under the
   [worktree-to-PR exception][hook-exception].
4. `gh pr create --draft --base main --title "<type>: <subject>" --body-file <path>`.
5. `gh pr checks <number>` — at most once every three minutes. Use the interval for independent work.
6. Repair a failing job at its cause. Never weaken the gate.
7. `gh pr ready <number>` **re-triggers the whole gate** — the workflow listens for `ready_for_review`. Wait for that
   run, not the previous one.
8. Verify the five merge preconditions, including a harness leak review `pass` for the exact head, then
   `gh pr merge <number> --squash --match-head-commit <head>`. Squash is the only method the ruleset allows.
9. Next unit starts at step 1, in the same worktree.

## When the last unit has landed

Confirm nothing is unpushed and nothing is running, then remove the worktree, delete the local branch, and delete it on
`origin`. Keep a worktree whose run failed, and say so.

## Refusals

- Never `git push` to `main`, and `--no-verify` only under the [worktree-to-PR exception][hook-exception]: safety
  screens and the push review must pass, `commit-msg` stays on, and the PR gate must pass on the pushed head.
- Never merge on a stale gate run, an earlier head, or a different base.
- Never open a second pull request from one branch.

[hook-exception]: ../../../repo-governance/conventions/push-hook-verification.md#worktree-to-pr-exception
