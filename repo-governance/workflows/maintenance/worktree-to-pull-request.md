# Worktree to Pull Request

The procedure for getting a change from nothing to `main`. `main` refuses direct pushes for every actor, so this is the
only path.

## Once Per Task

```sh
git -C <repo> worktree add worktrees/<name> -b worktree/<name> origin/main
cd worktrees/<name>
mise install
./hippo run --class transactional --resource-tier standard --disk-path . -- pnpm install --frozen-lockfile
```

`mise install` provides the pinned Node.js and pnpm, and `python3` must be on `PATH`. `pnpm install` is what installs
the hooks, and it
[generates the agent adapters](../../conventions/coding-harness-contract/002-adapter-generation-hooks.md). A worktree
that skipped it pushes unverified work, and nothing local will say so.

Provision **one** worktree per task and reuse it for every delivery unit the task produces. A second `git worktree add`
for the same work is a defect.

## Per Delivery Unit

1. **Sync.** `git fetch origin && git rebase origin/main`. Never auto-stash and never auto-resolve; an unclean tree or a
   conflict outside the
   [owned, settled sync contract](../../conventions/no-destructive-git-operations/001-authorized-task-branch-sync.md)
   stops the work. When the sync brings in commits, read the whole incoming diff and reconcile the task against it
   before continuing.
2. **Commit** in [thematic commits](../../conventions/thematic-commits.md), with authorization under
   [commit authorization](../../conventions/commit-authorization.md).
3. **Push.** First pass the [push review](../quality/pr-leak-review/002-push-review.md) of every outgoing commit; a
   finding is fixed in the unpushed history, not by a later commit. The `pre-push` hook screens the pushed range commit
   by commit and runs nothing else (C6), so the quick gate runs at the pull-request gate. Exit `124` means a limit
   stopped the work: retry that same invocation once the reason on stderr clears. `--no-verify` on the task branch needs
   no per-instance prompt under the [worktree-to-PR exception][hook-exception]: the safety screens and the push review
   must still pass, and the gate must pass on the pushed head before merging.

   [hook-exception]: ../../conventions/push-hook-verification.md#worktree-to-pr-exception

4. **Open as a draft.**

   ```sh
   gh pr create --draft --base main --title "<type>: <subject>" --body-file <path>
   ```

   The body carries what [the body convention](../../conventions/pull-request-body.md) requires, and is rewritten on
   every push that moves the head.

5. **Wait.** Poll at most once every three minutes under [GitHub polling](../../conventions/github-polling.md). Use the
   interval for independent work.

   ```sh
   gh pr checks <number>
   ```

6. **Repair at the cause.** A failing job is fixed where it broke, under
   [push-hook verification](../../conventions/push-hook-verification.md). Never weaken the gate.
7. **Ready, then merge.** Flip to ready only when the work is finished, then verify all five
   [merge preconditions](../../conventions/pull-request-merge.md) — including a harness
   [leak review](../quality/pr-leak-review.md) `pass` for the exact head — and merge.

   ```sh
   gh pr merge <number> --squash --match-head-commit <head>
   ```

   Squash is the only merge method the ruleset allows, and it keeps history linear.

8. **Next unit** starts at step 1 in the same worktree.

## When the Last Unit Has Landed

Run [dev artifact clean-up](dev-artifact-clean-up.md). It removes the worktree, both copies of the branch, and the build
output this work produced, then reconciles the primary checkout.

## Related

- [Integration path](../../conventions/integration-path.md)
- [Pull request boundaries](../../conventions/pull-request-boundaries.md)
