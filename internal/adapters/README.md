# adapters

Boundary implementations behind application-declared interfaces.

- [`cli/`](cli/README.md) is the inbound adapter of the command line: the route of every command over the use cases, and
  the output each command writes.
- [`runtime/`](runtime/README.md) walks the repository read-only: no symlink following, no network, UTF-8 text only. The
  rest of the runtime holds the declared operations: writes to declared targets and child processes for declared gates,
  toolchains, and models, and the `bw` child of an explicit vault command.
