# Why the Grouped Schema Is Checked In

The grouped v2 configuration schema was derived from one typed model while the Rust implementation had a generator.
`cargo xtask schema` wrote the Draft 2020-12 artifact from that model, and `cargo xtask schema --check` proved that the
checked-in bytes still matched it. The artifact stayed checked in beside the model, so an editor's structural feedback
and Rhino's structural reader were built on one description, not two hand-maintained descriptions that can drift.

There is no schema generator in the Go tree. The generator left with the Rust implementation, so the artifact is
maintained by hand. The Go configuration reader in `internal/application/config` checks configuration with hand-written
rules. Drift tests prove only a few points against it. `tests/bdd/localcontext_drift_test.go` checks that the schema's
`context` property keeps its `null` branch, and that the tracked agent-context example passes the reader.
`tests/bdd/localoverlay_drift_test.go` checks that the tracked harness override example passes the reader. The rest of
the schema has no proving step. Regenerating the artifact from a typed model is future work.

Runtime validation reads local configuration bytes only and never reads the artifact, so a hand edit cannot change what
Rhino accepts. A modeline helps an editor find a schema but never authorizes Rhino to fetch one.

## Dependency Decision

Deriving the artifact from the model, rather than hand-writing a second JSON schema, was chosen because a hand-written
artifact creates a second description to maintain. The Rust generator's dependencies, including `schemars`, left with
the Rust implementation, and the shipped Go binary depends only on the modules `go.mod` pins. The Go rewrite therefore
returned the artifact to the state that decision rejected, and it stays hand-maintained until a generator returns.
