---
description: >-
  States when machine-local agent adapters are generated without being asked, and why a failure never blocks.
when_to_use: >-
  Use when changing a Git hook, an install step, or a session-start hook that generates adapters, or when adapters are
  missing or stale on a machine.
---

# Adapter Generation Hooks

[`scripts/generate-local-adapters.sh`](../../../scripts/generate-local-adapters.sh) runs
`harness adapters generate --local` under one HIPPO boundary. A hook that generates adapters must call this script.

A generation hook must never fail the Git operation or the session. On failure the script prints one warning line to
stderr and exits `0`: stale adapters are a nuisance, a blocked checkout is lost work. It does nothing when `CI` is set,
because no harness runs there. Inside a HIPPO boundary it opens no second one. Outside one it uses the `standard` tier,
so on a busy host a Git operation waits for admission before it returns. Gated: `harness-adapters` runs
[its test](../../../scripts/generate-local-adapters.test.sh).

## Where It Runs

- **Git:** `post-merge`, and `post-checkout` when the branch changes.
- **Dependency install:** the npm `prepare` script, which `npm ci` runs unless scripts are ignored.
- **Session start:** the Claude Code, Codex, Command Code, and Muse hook settings, and the Pi extension
  [`generate-adapters.js`](../../../.pi/extensions/generate-adapters.js), which Pi loads only in a trusted project.
- **OpenCode:** no session-start binding here, because its tracked plugin hooks tool calls only; the Git hooks and the
  install step cover it, or run the script.

A harness may load its agent list before its session-start hook ends, so a fresh adapter can first appear in the next
session. A new linked worktree has no Git hooks until its first `npm ci`, which also generates.

## What No Hook Covers

`git pull --rebase` runs no `post-merge` hook. A pull that only rebases can leave adapters stale until the next branch
change, install, or session. Run the script then:

```sh
bash scripts/generate-local-adapters.sh
```

A first pull past the commit that untracked the adapters deletes them from that clone. Where hooks are installed, a pull
that merges regenerates them through `post-merge`; after a rebasing pull, or without hooks, run the script.
