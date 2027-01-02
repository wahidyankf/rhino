# bootstrap

Composes production adapters for the command entry point: the standard streams, and nine runtime parts wired into the
command boundary:

- `Launcher`: the operating-system gate launcher.
- `Environment`: the disk environment store.
- `Toolchains`: the disk toolchain runner.
- `Adapters`: the disk adapter store.
- `Models`: the disk model resolver.
- `Mutations`: the disk mutation runner.
- `Vault`: the Bitwarden secret vault.
- `VaultFiles`: the disk vault file store.
- `Repository`: the working-directory tree every command reads.

`boundary_test.go` and `boundary_integration_test.go` check the reach of the validator cores: every directory under
`internal/` with a `domain` or `application` segment. The [dependency rule](../../specs/architecture.md#dependency-rule)
is checked by the tests in `internal/`.
