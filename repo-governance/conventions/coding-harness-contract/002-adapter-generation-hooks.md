---
description: >-
  States when machine-local agent adapters are generated without being asked, how long that may take, and why a failure
  never blocks.
when_to_use: >-
  Use when changing a Git hook, an install step, or a session-start hook that generates adapters, or when adapters are
  missing or stale on a machine.
---

# Adapter Generation Hooks

[`scripts/generate-local-adapters.sh`](../../../scripts/generate-local-adapters.sh) runs
`harness adapters generate --local` under one HIPPO boundary. A hook that generates adapters must call this script.

A generation hook must never fail or stall the Git operation or the session. The script does nothing when `CI` is set,
because no harness runs there. Inside a HIPPO boundary it opens no second one; outside one it runs under the `standard`
tier. Gated: `harness-adapters` runs [its test](../../../scripts/generate-local-adapters.test.sh).

## The Bound

The script waits at most 60 seconds for HIPPO admission and generation together. Then it sends the run `TERM`: a queued
run leaves HIPPO's queue, and a started one stops its child and frees its lease. It waits at most 15 more seconds and
kills nothing outright, which would strand a lease or a process. HIPPO's own tier deadline stays as it is; the schema 3
configuration offers no shorter per-run one.

On expiry, or any other failure, it prints one warning line to stderr with the command to run by hand, and exits `0`:
stale adapters are a nuisance, a blocked checkout is lost work.

## Where It Runs

- **Git:** `post-merge`, and `post-checkout` when the branch changes.
- **Dependency install:** the package `prepare` script, which `pnpm install` runs unless scripts are ignored.
- **Session start:** the Claude Code, Codex, Command Code, and Muse hook settings; the Pi extension
  [`generate-adapters.js`](../../../.pi/extensions/generate-adapters.js), which Pi loads only in a trusted project; and
  the OpenCode plugin below.
- **OpenCode:** [`generate-adapters.ts`](../../../.opencode/plugins/generate-adapters.ts) generates when OpenCode loads
  the project and on each `session.created` event. Loading counts because OpenCode can create a project's first session
  before it loads the plugin.

A harness may load its agent list before its session-start hook ends, so a fresh adapter can first appear in the next
session. `git worktree add` runs the `post-checkout` hook of the checkout that issues it. The new worktree has Git hooks
of its own only after its first `pnpm install`, which also generates.

## Revisions Without the Script

A Git hook can run on a revision made before the script existed, as when a worktree is added for an older revision, by a
person or by a tool. Each Git hook runs the script only when the file exists, and otherwise succeeds with no output.
Gated: the script's test adds a real worktree of such a revision.

## Rebasing Pulls

- With no local commits, `git pull --rebase` fast-forwards and runs `post-merge`.
- With diverged commits, it checks out the upstream commit, which runs `post-checkout`, before it replays the local
  commits, and runs no `post-merge`. The adapters then reflect upstream only.

Run the script after such a pull when a replayed commit changes an agent or its profile, and after any pull in a clone
without hooks:

```sh
bash scripts/generate-local-adapters.sh
```

The first pull past the commit that untracked the adapters deletes them from that clone. Installed hooks regenerate
them.
