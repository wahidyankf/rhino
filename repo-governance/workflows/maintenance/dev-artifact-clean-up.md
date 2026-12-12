# Dev Artifact Clean-Up

Removing exactly the development artifacts one piece of work created, and bringing the primary checkout's `main` back
level with `origin/main`. The obligations are in [integration path](../../conventions/integration-path.md); this is the
order, and the checks that make deleting safe.

## Scope

Seven things, and nothing else: the worktree this work provisioned, its local branch, that branch on `origin`, the
regenerable build output this work produced, the `local-tmp/` scratch it wrote, the containers, volumes, and networks
its runs leaked, and the primary checkout's `main` ref.

Build output means `target/` and the build caches a documented command rebuilds, in the worktree and the primary
checkout alike. It never means a `.env*` file or any other local secret, in any location.

Leaked containers are removed per [leaked test containers](dev-artifact-clean-up/002-leaked-test-containers.md).

Scratch means what this work itself wrote under `local-tmp/`, never another actor's files; see
[other actors and bare clones](dev-artifact-clean-up/001-other-actors-and-bare-clones.md).

Everything else on the machine belongs to someone else — a worktree this work did not create, a branch it did not open,
another repository's state — even when they look abandoned.

## When

Once every delivery unit using the worktree has landed, or the work is deliberately abandoned. Not between units,
because the worktree is reused, except on a remote host
([Remote Dispatch](../../development/resource-aware-development/003-remote-dispatch.md)). Never as a periodic sweep.

Retain the worktree of a failed run, and say so, rather than deleting the evidence.

A delivery landing on the default branch also starts this workflow, immediately and in the same session: whoever merged
the pull request into `origin/main`, pushed to `origin/main`, or committed to local `main` runs it for exactly the
artifacts that delivery created — the task worktree and branch, the regenerable build output and build cache it
produced, and its `local-tmp/` scratch — before starting other work. Leaving the delivery's worktree in place while the
next unit starts, or waiting until a session ends, violates this rule. This trigger is enforced by instruction alone,
with no deterministic check: only the delivering actor can prove which artifacts the delivery created.

## Before Deleting Anything

1. Nothing is unpushed: `git status --porcelain` is empty and `git log <branch> --not --remotes` prints nothing.
2. Nothing is running in the worktree.
3. The worktree is one this work provisioned — check it against `git worktree list`.
4. The pull request reports merged, or the abandonment is deliberate.

## Procedure

Run from the primary checkout, never from inside the directory being removed: a shell holding a deleted directory
resolves the next relative path somewhere unintended.

```sh
git fetch origin --prune
git merge --ff-only origin/main
git rev-list --left-right --count HEAD...origin/main
git worktree remove worktrees/<name>
git branch -d worktree/<name>
git push origin --delete worktree/<name>
```

Purge the build output this work produced, and its scratch, once delivery has landed and nothing uses it. Retain logs,
traces, and any other non-regenerable evidence a failure would need.

The count must read `0 0`. `--prune` drops the remote-tracking ref for a branch the forge deleted on merge; without it
the deleted branch lingers in `git branch -a`. Delete on `origin` only if merging did not. A clone with no primary
checkout: [other actors and bare clones](dev-artifact-clean-up/001-other-actors-and-bare-clones.md).

## When `-d` Refuses

`git branch -d` refuses a branch whose commits `main` does not literally contain, so after a squash merge — the only
method the ruleset allows — it always refuses: the landed commit is a new one.

Read the refusal first. After the procedure's fetch and worktree removal, `git branch -D` is correct only for a branch
that **landed** — its pull request `MERGED` with `headRefOid` equal to the tip, or `git cherry origin/main <branch>`
printing only `-` lines, which a squashed branch of several commits does not give — or is **stale** — its tip over 72
hours old, with no open pull request.

When that cherry prints a `+` line, preserve a stale tip first: keep `origin/<branch>` if it holds the tip, else
`git bundle create <path> origin/main..<branch>` under the primary checkout's ignored `local-tmp/`, recording the path;
its `origin` copy goes only after that. Otherwise `-D` discards work: retain the branch and say why.

## Verification

`git worktree list` no longer names the path, `git branch --list` no longer prints the branch, the branch is gone from
`origin`, the purged output and scratch are gone, and the count above reads `0 0`.

## Never

Never delete a `.env*` file or any other local secret-bearing file or directory. They are gitignored and unregenerable;
deleting one permanently loses the operator's configuration. That holds inside a worktree being removed too, which is
why removal is never forced: `git worktree remove` refuses while untracked files remain, and that refusal is a signal to
stop.

In the primary checkout, only regenerable build output and this work's own scratch are removable. Every other removal
targets the worktree this work provisioned or the branch it opened. The primary checkout holds the only copies of
gitignored secrets and local state, so a deletion there is unrecoverable. Never delete `main` itself, locally or on
`origin`.

## Related

- [Worktree to pull request](worktree-to-pull-request.md) — the path this workflow terminates.
