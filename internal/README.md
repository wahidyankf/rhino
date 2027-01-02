# internal

The Go port's hexagonal layout, mirroring the hippo structural template.

- [`domain/`](domain/README.md) holds the refusal renderings every boundary shares.
- [`application/`](application/README.md) owns the invocation contract: parsing, dispatch, reports, scanning, and
  validator cores. Its `Tree` and `Launcher` interfaces are declared here, at the consumer.
- [`adapters/`](adapters/README.md) holds the boundary implementations: CLI streams and the disk runtime. The runtime's
  tree walk is read-only; the runtime also performs the declared writes and starts the declared child processes.
- [`repository/`](repository/README.md) is the shared kernel of the inspected tree, the first context of the target
  layout: its error codes, reports, tree links, and local-file reader.
- `application/config/` decodes `repo-config.yml` into the model the use cases read; it is part of the application.
- [`bootstrap/`](bootstrap/README.md) composes production adapters for the command entry point.

Imports point inward: adapters import the application and the domain, the application imports the domain, and the domain
imports nothing from this module. Only `bootstrap/` and the entry point `cmd/rhino`, which imports the inbound
`adapters/cli`, name a concrete adapter. This layout is moving to bounded contexts. The
[dependency rule](../specs/architecture.md#dependency-rule) gives the target layout, what has not moved yet, and the
tests that enforce both:

- `arch_test.go` and `arch_integration_test.go`: which package may import which;
- `layout_test.go` and `layout_integration_test.go`: which folders may exist, and the shrinking legacy list; and
- `gates_test.go` and `gates_integration_test.go`: the lint, behaviour, and coverage patterns that name paths.
