# Security Waivers and Overrides

Every accepted advisory, dependency override, and security suppression in RHINO, with its reason and date. The scans
that read them are in the [gate inventory](./gate-inventory.md#dependency-scans).

## Active Advisory Waivers

A waiver records the finding, the reason, where it applies, its date, and a revisit date.

The five findings below are in the CPython 3.14.11 interpreter that runs Semgrep and pip-audit. `pip-audit` audits the
locked packages, not the interpreter, so it does not report them. None of them is in the shipped binary, and Python runs
only in the scan gates. On 2027-01-02, 3.14.11 was the newest 3.14 release. The newest release, 3.15.3, has the fixes
for the first two but not for the other three, so no released CPython was free of all five.

The repository owner accepted all five on 2027-01-02, until 2027-02-01. The CVE records rate four of them medium and one
none, and the interpreter is only a tool of the two scan gates: it is never shipped. The acceptance ends on 2027-02-01,
when the pin moves or the owner decides again. Move the pin before then as soon as a release that has the fixes is seven
days old.

| Finding         | Severity   | What it affects                                            | Dated      |
| --------------- | ---------- | ---------------------------------------------------------- | ---------- |
| CVE-2025-12781  | medium 6.3 | `base64` decoding with `altchars` still accepts `+` or `/` | 2027-01-02 |
| CVE-2025-15367  | medium 5.9 | `poplib` passes newlines in commands to the server         | 2027-01-02 |
| CVE-2026-19552  | none 0.0   | `ssl.get_server_certificate` does not check identity       | 2027-01-02 |
| CVE-2026-147483 | medium 6.9 | `http.client` accepts multiple `Content-Length` headers    | 2027-01-02 |
| CVE-2026-159501 | medium 6.3 | `asyncio` `start_tls` keeps data read before the upgrade   | 2027-01-02 |

Severities are the CVSS 4.0 ratings in the CVE records, as read on 2027-01-02.

## Dependency Overrides

An override moves a transitive dependency to a patched release. It removes a finding and waives nothing. Revisit each
one on 2027-04-02, or earlier when the parent dependency moves past the affected range.

### pnpm Overrides

[`pnpm-workspace.yaml`](../../pnpm-workspace.yaml) holds these.

| Override               | Advisory it answers | Added      |
| ---------------------- | ------------------- | ---------- |
| `katex` 0.18.10        | GHSA-238p-pmpm-9mq7 | 2026-12-20 |
| `re2js` 2.9.1          | GHSA-gg6h-894w-4m9c | 2026-12-19 |
| `js-yaml@<4.3.3` 4.3.3 | GHSA-2xrw-5p2q-h55j | 2027-01-01 |

### uv Overrides

[`pyproject.toml`](../../pyproject.toml) holds these. Semgrep 1.189.0 pins `mcp` to 1.29.0 and requires `wcmatch` below
9, so uv needs an override for each.

| Override         | Advisories it answers                                                              | Added      |
| ---------------- | ---------------------------------------------------------------------------------- | ---------- |
| `mcp` 1.30.0     | CVE-2026-59951, CVE-2026-115563, CVE-2026-116684, CVE-2026-116685, CVE-2026-116686 | 2027-01-02 |
| `wcmatch` 13.0.0 | CVE-2026-132276, CVE-2026-141598                                                   | 2027-01-02 |

## Security Suppressions

### gosec in Production and Tool Code

Each `//nolint:gosec` comment keeps its reason beside the line it covers. Paths without a directory are in
`internal/adapters/runtime/`, and paths under `outbound/` are in `internal/repository/adapters/outbound/`.

| Location                               | Reason                                         | Dated      |
| -------------------------------------- | ---------------------------------------------- | ---------- |
| `adapters.go`                          | The caller passes a 30-second bound            | 2026-12-12 |
| `outbound/localfile.go`, path read     | Reading the declared local file is the command | 2026-12-12 |
| `outbound/localfile.go`, user ID       | A user ID is 32 bits on every platform         | 2026-12-12 |
| `outbound/localfile_seam_*_test.go`    | A user ID is 32 bits on every platform         | 2026-12-12 |
| `toolchain.go`                         | Only a timeout beyond 292 years could wrap     | 2026-12-12 |
| `scripts/release-archive/main.go`, in  | The build passes the name on the command line  | 2026-12-12 |
| `scripts/release-archive/main.go`, out | A published archive is readable by all         | 2026-12-12 |

### gosec in Test Code

[`.golangci.yml`](../../.golangci.yml) turns off `G101`, `G122`, `G204`, `G301`, `G302`, `G304`, `G306`, and `G703` for
test code only, dated 2026-12-12. Tests run the binaries they build, read the files they write, and create fixtures.

### Semgrep Scope

Dated 2027-01-02:

- [`.semgrepignore`](../../.semgrepignore) skips the rule test inputs, which must hold the bad patterns. `tsconfig.json`
  and `.oxlintrc.json` skip the same directory.
- `js-hardcoded-secret-assignment` skips `*.test.*` files, which hold synthetic credential literals on purpose. The
  public-safety scan still reads them.

## Other Lint Suppressions

These are code-quality suppressions, not security ones. Each keeps its reason where it is written: a `//nolint` comment
names one linter and a reason, which `nolintlint` enforces, and a `shellcheck disable` comment sits beside its code.
