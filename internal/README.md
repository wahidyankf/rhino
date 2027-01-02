# internal

The Go port's hexagonal layout, mirroring the hippo structural template.

- [`application/`](application/README.md) owns the use cases: scanning, validator cores, and the ports they need. Its
  `Launcher` and other write and process interfaces are declared here, at the consumer.
- [`adapters/`](adapters/README.md) holds the boundary implementations: the command routes and the disk runtime. The
  runtime's tree walk is read-only; the runtime also performs the declared writes and starts the declared child
  processes.
- [`repository/`](repository/README.md) is the shared kernel of the inspected tree, the first context of the target
  layout: its error codes, reports, tree links, and local-file reader.
- `application/config/` decodes `repo-config.yml` into the model the use cases read; it is part of the application.
- [`platform/`](platform/README.md) holds what every command shares: the command line's parser, router, rendering,
  streams, and signals.
- [`bdd/`](bdd/README.md) is the test support the suites share.

Imports point inward: adapters import the application, the domain, and the platform, the application imports the domain,
and the domain imports nothing outside the kernel's domain. Only the composition root, `cmd/rhino`, names a concrete
adapter. This layout is moving to bounded contexts. The [dependency rule](../specs/architecture.md#dependency-rule)
gives the target layout, what has not moved yet, and the tests that enforce both:

- `arch_test.go` and `arch_integration_test.go`: which package may import which;
- `layout_test.go` and `layout_integration_test.go`: which folders may exist, and the shrinking legacy list; and
- `gates_test.go` and `gates_integration_test.go`: the lint, behaviour, and coverage patterns that name paths.

`commandline_integration_test.go` keeps the command line's parser, router, and renderers off the host and the clock,
which only `platform/cli/app.go` reaches, for the process streams and signals.

`boundary_test.go` and `boundary_integration_test.go` check the reach of the validator cores: every directory under
`internal/` with a `domain` or `application` segment.
