# Reference

Exact statements about what RHINO accepts and what it emits. These pages describe behaviour rather than teach it; if you
are looking for a walkthrough, start with the [tutorials](../tutorials/README.md).

Where a page here and [`specs/behaviours/`](../../specs/behaviours/README.md) disagree, the corpus wins.

## Directory Map

- [Command line](./cli.md) — every command, every flag, and which flags each command accepts.
- [Exit codes](./exit-codes.md) — the closed status vocabulary, and what each code promises.
- [Error codes](./error-codes.md) — the closed `error.code` vocabulary in the JSON error body.
- [Findings](./findings.md) — stable grouped-v2 validation finding kinds.
- [JSON output](./json-output.md) — validation result envelopes and command-specific status documents.
- [Configuration](./configuration.md) — the grouped v2 contract and stable predecessor handling.
- [Gate inventory](./gate-inventory.md) — every check the repository runs, with its scope, surface, and test location.
- [Shell files](./shell-files.md) — why each tracked shell file stays, or the batch that ports it.
- [Stack adoption](./stack-adoption.md) — the pinned tool versions and each deviation from the shared baseline.
- [Security waivers and overrides](./security-waivers.md) — accepted advisories, dependency overrides, and suppressions.
- [Resource-aware development](./resource-aware-development.md) — the rule for local compute under HIPPO, and its exit
  codes.
- [Grouped v2 Configuration](./v0-4-configuration.md) — the grouped contract, the keys of the groups it covers, the
  checked-in schema, modelines, and offline verification.

## Next steps

- [How-to guides](../how-to/README.md) to put these to work.
- [Explanation](../explanation/README.md) for the reasoning behind them.
