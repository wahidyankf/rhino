# internal

The Go port's hexagonal layout, mirroring the hippo structural template.

- `domain/` holds closed vocabularies every boundary shares: error codes and JSON rendering.
- `application/` owns the invocation contract: parsing, dispatch, reports, scanning, and validator cores. Its `Tree` and
  `Launcher` interfaces are declared here, at the consumer.
- `adapters/` holds the boundary implementations: CLI streams and the disk runtime. The runtime's tree walk is
  read-only; the runtime also performs the declared writes and starts the declared child processes.
- `application/config/` decodes `repo-config.yml` into the model the use cases read; it is part of the application.
- `bootstrap/` composes production adapters for the command entry point.

Imports point inward: adapters import the application and the domain, the application imports the domain, and the domain
imports nothing from this module. Only `bootstrap/` and the entry point `cmd/rhino`, which imports the inbound
`adapters/cli`, name a concrete adapter. The [dependency rule](../specs/architecture.md#dependency-rule) lists each
layer and the tests that enforce it.
