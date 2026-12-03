# Repository Configuration Schemas

These JSON Schema artifacts describe the grouped repository configuration for editors. They are maintained by hand:
there is no schema generator in this tree. Only the `context` property and the two local examples are compared with the
Go configuration reader, by the `tests/bdd/*_drift_test.go` files; the rest is maintained by hand.
`internal/adapters/config` decides what Rhino accepts. Regenerating them is future work.

## Directory Map

- [Machine-local harness override schema](repo-config.local.schema.json) — the shape of the file
  `harness.machine-local.file` names and of its tracked example.
- [Machine-local harness override example](repo-config.local.example.yml) — a tracked example, checked against the Go
  reader by `tests/bdd/localoverlay_drift_test.go`.
- [v2 Schema](v2.schema.json) — checked-in Draft 2020-12 schema for `rhino/repo-config/v2`.
- [v2 Producer Example](v2.example.yml) — a source-tree example using the relative schema modeline.
- [Agent-context local example](agent-context.local.example.yml) — the tracked example that `context list --example`
  validates. It shows the shape of a machine-local `agent-context.local.yml`, which is never committed.
