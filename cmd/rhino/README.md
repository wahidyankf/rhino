# cmd/rhino

The process boundary: signals become cancellation, arguments become an exit code. Every decision lives in the library so
tests can drive behaviour without a process.

## Integration safety nets

The `test:integration` target runs these tests here, against the built binary and synthetic repositories:

- `golden_integration_test.go` compares the exit status and both output streams of every leaf command (text and JSON),
  of help at every level, and of the command-line refusals with the files in `testdata/golden/`.
- `version_stamp_integration_test.go` builds with the linker flags of `scripts/build-release.sh` and reads the version
  back.
- `lint_patterns_integration_test.go` holds every `exhaustruct` pattern of `.golangci.yml` to a declared struct.

A deliberate output change rewrites the golden files. Review the difference before you commit it:

```sh
RHINO_UPDATE_GOLDEN=1 ./hippo run --class ephemeral --resource-tier light --disk-path . -- \
  go test -count=1 -tags integration ./cmd/rhino/
```
