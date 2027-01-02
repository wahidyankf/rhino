# Stack Adoption

The stacks RHINO uses, the exact pins, and each place where it departs from the shared `ose-projects` baseline.

## Pins

### Go

[`go.mod`](../../go.mod) holds these.

- Go 1.27.5.
- Libraries: `godog` 0.16.0 (tests), `uniseg` 0.4.7, and `go.yaml.in/yaml/v3` 3.0.6.
- Tools: golangci-lint 2.16.0, NilAway `v0.0.0-20261223161700-00f5cfdb2c05`, `golang.org/x/tools` 0.54.0 (`goimports`),
  govulncheck (`golang.org/x/vuln` 1.11.0), and shfmt (`mvdan.cc/sh` 3.14.0). gofumpt 0.12.0 runs inside golangci-lint.

### JavaScript

[`.mise.toml`](../../.mise.toml) and [`package.json`](../../package.json) hold these. JavaScript is contributor tooling
only; the product ships none of it.

- Node.js 24.24.0 and pnpm 12.29.0.
- TypeScript 7.0.2, which checks the JavaScript, `@types/node` 24.19.2, oxlint 1.97.0, oxlint-tsgolint 7.0.2009, oxfmt
  0.82.0, markdownlint-cli2 0.24.0, commitlint 19.8.1, husky 9.1.7, and `js-yaml` 5.4.1.

### Shell

- ShellCheck 0.11.0, by digest, in [`shellcheck.lock`](../../shellcheck.lock).
- shfmt 3.14.0, a Go tool.

### Python

Python runs the scan tools only. No Python source is tracked.

- Python 3.14.11 and uv 0.13.15, in `.mise.toml`.
- Semgrep 1.189.0 and pip-audit 2.10.1, in [`pyproject.toml`](../../pyproject.toml) and `uv.lock`.

### Shared Tools

- mise 2026.12.6 or later, and jq 1.8.2, in `.mise.toml`.
- HIPPO 0.15.0, by digest, in [`hippo.lock`](../../hippo.lock).

## Deviations

- uv 0.13.15 instead of 0.13.1. An advisory, GHSA-hq85-5cpj-mr62 (CVE-2026-119327), affects 0.13.1, so a newer pin is
  the exception.
- Python 3.14.11 has five open advisories: CVE-2025-12781, CVE-2025-15367, CVE-2026-19552, CVE-2026-147483, and
  CVE-2026-159501. On 2027-01-02 no released CPython had all the fixes: 3.14.11 was the newest 3.14 release, and 3.15.3,
  the newest release, still had the last three. The [waivers](./security-waivers.md#active-advisory-waivers) record each
  one and the repository owner's acceptance, which ends on 2027-02-01.
- No Ruff, Pyright, or pytest. There is no Python source for them to read.
- JavaScript lint and type checks are separate gates, `js-lint` and `js-typecheck`. `test:quick` covers Go.
- Semgrep rule test inputs are not linted or type-checked as JavaScript. Their lines must hold the bad patterns.
- Some oxlint rules are off. [`.oxlintrc.json`](../../.oxlintrc.json) records the class and reason of each one.
- Six golangci-lint style linters stay off, for the reason that [`.golangci.yml`](../../.golangci.yml) records:
  - `wsl_v5`: blank-line cuddling is style churn; gofumpt owns whitespace and layout.
  - `funcorder`: methods are ordered by the flow a reader follows, not by visibility.
  - `lll`: gofmt deliberately does not wrap long declarations or literals.
  - `nlreturn`: a mandatory blank line before a return adds no signal.
  - `noinlineerr`: an inline error check keeps the error in its smallest scope.
  - `tagliatelle`: JSON names are wire contracts, such as `schemaVersion`.

`exhaustruct`, `gomodguard`, and `wsl` are also off because they are deprecated and have replacements.

## Indirect YAML Libraries

RHINO reads YAML with `go.yaml.in/yaml/v3`. `gopkg.in/yaml.v2` and `gopkg.in/yaml.v3` remain only as indirect
dependencies of a tool, so the binary links neither. `go mod why -m` shows that `github.com/spf13/viper` needs both,
which golangci-lint reaches through its command package.
