# Software Quality Enforcement

Before reporting work complete, every gate the change requires has a passing terminal result. Not started, not expected
to pass — passed, with the output.

## Coverage

The policy floor is 99% line coverage over every production package: `./cmd/...`, `./internal/...`, and
`./scripts/release-archive`, the exact `-coverpkg` list in `scripts/test-quick.sh`.

The gate pins 99%, so a regression below 99% fails the quick gate. New production code needs its own tests to keep the
floor.

The Go gate declares no exclusions.

The floor is a floor. Lowering it, widening an exclusion, or excluding a module that became hard to test is a change to
what this repository is willing to ship, not a test-infrastructure adjustment.

## Product Invariants Enforced by Tests

Tree validators read files and write nothing. The validator cores (the domain, application, and config packages) import
no `os`, `os/exec`, `net`, `syscall`, `unsafe`, `plugin`, or cgo package, so they cannot open, write, or start anything
directly. The binary's dependency graph has no `net` package, and no product source imports `net`, `unsafe`, or cgo.
`internal/bootstrap/boundary_integration_test.go` enforces these; `boundary_test.go` holds the positive controls.
`internal/bootstrap/layers_integration_test.go` checks that every package has one layer and imports only the layers it
may; `layers_test.go` proves each rule on synthetic files.

The remaining reach is confined, and each confinement is a test unless noted:

- The tree adapter (`disk.go`) starts only read-only Git queries (`diff`, `log`, `ls-files`, `rev-parse`), and only its
  environment transaction writes (`internal/adapters/runtime/read_boundary_test.go`).
- `os/exec` is imported only by the runtime adapter; `syscall` only by the CLI adapter, for signals and EPIPE.
- `toolchain` and `harness adapters generate` start only their declared argv, through their own boundaries;
  `TestDiskToolchainRunnerRunsDeclaredVectorsDirectly` and `TestDiskModelResolverRunsTheDeclaredVector` pin the declared
  argv.
- `gate run` starts its declared argv, unpinned by any boundary test. With Git-backed inputs, the tree adapter's
  read-only queries also run, pinned by `TestTreeAdapterStartsOnlyReadOnlyGitQueries`. A mutation gate runs its declared
  argv in a copy, and its boundary runs fixed Git plumbing: pre-commit may write the index and selected files, and
  pull-request adds and removes a disposable worktree. Not covered by a boundary test;
  `TestDiskMutationApplyIndexRefusesAnUnselectedChange` and
  `TestDiskMutationVerifyCleanReportsTheReplayAgainstItsRevision` check outcomes.
- `env pull`, `env push`, `env diff` start only `bw`. The corpus records bare-name `PATH` starts; an absolute-path start
  is unrecorded. A unit double proves only the call.
- `harness adapters validate` never starts the model resolver, even when one is supplied
  (`internal/application/harness_validate_resolver_test.go`).
- Explicit boundaries fail closed when missing, never falling back to the read port: environment and harness refuse
  (`environment_test.go`, `harness_test.go`); toolchain reports findings (`toolchain_faults_test.go`).
- A path that leaves the root, or passes through a link, is refused (`disk_links_integration_test.go`,
  `mutation_integration_test.go`, `environment_faults_test.go`).

Named tests enforce these rather than documentation, because a documented invariant is an intention. The no-loopback
rule is stricter than the integration layer, which permits an owned socket, deliberately, for the reason the
[vision](../vision/README.md) gives.

A vulnerability `govulncheck` reports in the [full gate](quality-gates.md#the-full-gate) is a defect to fix, not a rule
to relax.

## Prohibited Data Enforced by a Gate

[Public repository data safety](../conventions/public-repository-data-safety.md) used to rest entirely on review. It now
has a gate: `scripts/public-safety/` screens the pushed range at `pre-push` and the tree and messages in the
pull-request gate, for credential patterns (pinned scanner) and private-metadata shapes (tracked set).

Say what it proves and no more. It proves that no pattern it holds appeared in what it was handed, and that the scanner
it used detected a credential generated moments earlier without reproducing it. It does not prove that a value is safe
to publish: which values are _deliberately_ public is judgement, and the review that convention requires is not
replaced.

## No Superficial Satisfaction

Never make a check pass by weakening it. Deleting an assertion, widening an exclusion, marking a test ignored, catching
an error to reach a return, or asserting something the code cannot fail are all the same move, and all of them leave the
repository reporting a guarantee it no longer has.

When a gate fails, trace it to the earliest responsible cause and fix that. When the cause is that the gate was wrong,
change the gate deliberately, in its own commit, with the reason stated — not inside the change that was inconvenienced
by it.

## Manual Evidence

The gate cannot prove that a published command works. Before changing `docs/`, run the command against the current build
and paste what it printed. See [documentation architecture](../conventions/documentation-architecture.md).

## Related

- [Quality gates](quality-gates.md)
- [The public contract](public-contract.md)
