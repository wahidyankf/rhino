# Native Repository Binding

The profile in [`repo-config.yml`](../repo-config.yml) selects native leaf agents. Their adapters under `agents/` here
are machine-local and ignored. They route to the authoritative definitions in the repository-root `agents/` folder;
change those sources or the profile and regenerate with `go run ./cmd/rhino -- harness adapters generate`. Validate with
`go run ./cmd/rhino -- harness adapters validate`.

## Contents

- [Settings](settings.json) — One repository policy endpoint and any existing repository event hooks.
- [Hooks](hooks/README.md) — Native policy transport and synthetic selector regression.

Repository policy remains local; personal approval defaults and FERRET capture belong to global configuration. Source
settings alone do not prove installed CLI discovery or live execution.
