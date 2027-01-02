# cmd/rhino

The process boundary: signals become cancellation, arguments become an exit code. Every decision lives in the library so
tests can drive behaviour without a process.

It is also the composition root. `wiring.go` wires the standard streams and the production adapters into the routes of
the commands:

- `Launcher`: the operating-system gate launcher.
- `Environment`: the disk environment store.
- `Toolchains`: the disk toolchain runner.
- `Adapters`: the disk adapter store.
- `Models`: the disk model resolver.
- `Mutations`: the disk mutation runner.
- `Vault`: the Bitwarden secret vault.
- `VaultFiles`: the disk vault file store.
- `Repository`: the working-directory tree every command reads.

It also holds the release identity, which a release build stamps with `-ldflags -X`. `wiring_test.go` holds the routes
to the command table, so that every leaf command has a production route.

## Integration safety nets

The `test:integration` target runs these tests here, against the built binary and synthetic repositories:

- `golden_integration_test.go` compares the exit status and both output streams of every leaf command (text and JSON),
  of help at every level, and of the command-line refusals with the files in `testdata/golden/`.
- `version_stamp_integration_test.go` builds with the linker flags of `scripts/build-release` and reads the version
  back.
- `lint_patterns_integration_test.go` holds every `exhaustruct` pattern of `.golangci.yml` to a declared struct.

A deliberate output change rewrites the golden files. Review the difference before you commit it:

```sh
RHINO_UPDATE_GOLDEN=1 ./hippo run --class ephemeral --resource-tier light --disk-path . -- \
  go test -count=1 -tags integration ./cmd/rhino/
```
