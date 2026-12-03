# Agent Context

`agent-context.local.yml` at the repository root holds one person's machine facts: where their other projects and notes
are, and which other machines may take work. It lets an agent find them without the repository naming anyone's host,
user, or path.

## Requirements

- When a task needs another repository, a notes folder, or another machine, read the context with `context list` before
  guessing a path or a host name:

  ```sh
  ./hippo run --class ephemeral --resource-tier light --disk-path . -- go run ./cmd/rhino context list
  ```

  `context: none` means this machine declares nothing; ask, or do without.

- Obey each entry: `when_to_use` bounds its use, `access: read_only` forbids writing, and the machine listed as `self`
  is this one.
- Do not open the file directly; the listing is validated and filtered for this machine.
- [Remote dispatch](../development/resource-aware-development/003-remote-dispatch.md) takes its targets only from this
  listing.
- Never commit the file, and never copy a value from it or from the listing into a commit, pull request, issue, log, or
  other published text, under [public repository data safety](public-repository-data-safety.md).
- [The example](../../agent-context.local.example.yml) shows the shape with made-up values. Copy it, edit the copy, and
  keep it writable by its owner only. A linked worktree without its own file reads the primary checkout's.

## Enforcement

Gated: `staged-environment` and `harness-adapters` refuse a staged or tracked local file. Reading the context before
guessing, and keeping its values unpublished, are unenforced by decision: they depend on what a task needs and what a
text means, which review judges.
