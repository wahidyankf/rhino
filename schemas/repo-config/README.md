# Repository Configuration Schemas

These JSON Schema artifacts describe the grouped repository configuration for editors. They are maintained by hand:
there is no schema generator in this tree. Only the `context` property and the example below are compared with the Go
configuration reader, by `tests/bdd/localcontext_drift_test.go`; the rest is maintained by hand.
`internal/adapters/config` decides what Rhino accepts. Regenerating them is future work.

## Directory Map

- [v2 Schema](v2.schema.json) — checked-in Draft 2020-12 schema for `rhino/repo-config/v2`.
- [v2 Producer Example](v2.example.yml) — a source-tree example using the relative schema modeline.
- [Agent-context local example](agent-context.local.example.yml) — the tracked example that `context list --example`
  validates. It shows the shape of a machine-local `agent-context.local.yml`, which is never committed.
