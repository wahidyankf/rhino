# Dependency Selection

A dependency is a permanent obligation: it enters the lock file, the supply-chain gate, the release archive, and every
consumer's trust boundary. Adding one is a decision that needs stating.

## Requirements

Before adding a dependency, record:

- **The need.** What this repository must do that it cannot reasonably do itself. "Convenient" is not a need.
- **The alternatives rejected.** Including doing it by hand, and including the standard library. Name them and say why
  each lost.
- **Evidence of maintenance.** Release cadence, defect response, and whether the module is still owned by someone. An
  archived module is a fork you have not written yet.
- **The owned consequence.** What this repository does when the dependency is abandoned, changes licence, or ships an
  advisory. If the answer is "vendor it", say so before adopting it, not afterwards.

Prefer the standard library, then a small well-maintained module, then a large one. Prefer a module this repository
already depends on over a new one with the same capability.

## Supply Chain

`go tool govulncheck ./...` runs in the full gate. It reports known vulnerabilities in the module's dependencies and the
standard library it links, and a dependency with a reported advisory is not a candidate until that advisory is fixed.
The gate checks nothing else: no licence check, and no check for duplicate module versions. A dependency's licence is a
review question, answered in the change that adds it.

A dependency that imports `unsafe` is not automatically disqualifying, because the rule binds this repository's own code
rather than the ecosystem. It is a consequence to own explicitly, and the record says so. This repository's packages
import no `unsafe`, and `TestProductSourcesImportNoNetworkUnsafeOrCgo` in
`internal/bootstrap/boundary_integration_test.go` checks that.

## Dependency Records

Each record states the four requirements above for a dependency this repository has taken on.

### `go.uber.org/nilaway`

- **Need.** The quick gate must find nil dereferences that cross function boundaries. `go vet` and the `golangci-lint`
  nil linters judge one function at a time, and NilAway found 74 cross-function flows that they did not.
- **Alternatives rejected.** Review alone missed those flows. `staticcheck` SA5011 and `go vet`'s `nilness` pass are
  single-function. The standard library has no cross-function nil analysis.
- **Maintenance.** Uber publishes it under the Apache 2.0 licence. There are no tagged releases, so `go.mod` pins the
  pseudo-version `v0.0.0-20261207123437-be94db5d41cc`, a commit from December 2026.
- **Owned consequence.** It is a `tool` directive only: it never links into the binary or a release archive. Its module
  brings `github.com/klauspost/compress` as an indirect, tool-only requirement. If NilAway is abandoned, changes
  licence, or ships an advisory, remove its quick-gate step and its `tool` line.

## Removal

Removing a dependency needs no justification beyond the change passing. Prefer it.

## Related

- [Minimal sufficiency](../principles/minimal-sufficiency.md)
- [Software quality enforcement](software-quality-enforcement.md)
