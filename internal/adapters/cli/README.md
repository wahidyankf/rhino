# adapters/cli

The inbound adapter of the command line. `Routes` gives the route of every command over the ports it is handed: each
route reads the configuration, runs one use case, and writes what it returns through
[`platform/cli`](../../platform/cli/README.md). A context's `<context>_inbound.go` file holds its output.

A nil port is never silently replaced by a no-op: the commands that reach it fail closed.
