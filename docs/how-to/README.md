# How-to guides

Directions for a goal you already have. Each guide assumes you know what you want and gets you there.

If you are still learning what RHINO does, start with the [tutorials](../tutorials/README.md) instead.

## Directory Map

- [How to install a pinned release](./install-a-pinned-release.md) — download a tagged binary, verify its checksum, and
  put it on PATH.
- [How to migrate from v0.3 to v0.4](./migrate-to-v0-4.md) — replace a legacy RC input with explicit grouped policy
  before stable.
- [How to wire RHINO into your gates](./wire-rhino-into-your-gates.md) — run the validators from a hook or a CI job so a
  breach fails the build.
- [How to respond to exit codes](./respond-to-exit-codes.md) — treat `1` and `2` as the different problems they are.
- [How to narrow a run](./narrow-a-run.md) — check one file, one directory, standard input, or another repository.
- [How to consume the JSON output](./consume-the-json-output.md) — read a run programmatically without parsing the human
  report.
- [How to move declared secrets through the vault](./move-declared-secrets-through-the-vault.md) — pull, push, and diff
  the vault entries a repository declares, from your own unlocked session.
- [How to adopt machine-local context and models](./adopt-machine-local-context-and-models.md) — keep each person's
  models and agent context out of Git, and stop tracking generated agent adapters.
- [How to cut a release](./cut-a-release.md) — verify a commit, build the four archives, tag it, and write the release
  notes.
- [How to choose a resource tier](./choose-a-resource-tier.md) — pick the smallest HIPPO tier that fits a local compute
  run.
- [How to run work under the HIPPO guard](./run-work-under-the-hippo-guard.md) — run local compute under HIPPO
  admission, read exits 124 and 125, and know the HIPPO v0.13.0 opt-in keys.

## Next steps

- [Reference](../reference/README.md) for exact commands, flags, codes, and keys.
- [Explanation](../explanation/README.md) for why RHINO behaves this way.
