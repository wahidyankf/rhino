# RHINO Architecture

This is the as-built C4 model of the Go implementation. It describes the code that ships today. The Rust library crate
that preceded it is gone, and nothing here reasons about crates, features, or a second implementation.

RHINO is one process. A command reads one repository's `repo-config.yml`, decides what to inspect, and exits with a code
the caller can branch on. Reads go through the `Tree` port. Writes reach the repository only through the environment
store, the vault file store (`env pull`), the adapter store, and the apply step of a mutation gate.

## Level 1: System Context

```mermaid
flowchart TD
    accTitle: System context
    classDef default fill:#CA9161,stroke:#000000,color:#000000,stroke-width:2px
    accDescr: Developers, hooks, and CI jobs run a static binary against a repository, Git, gate children, and a vault.
    Dev["Developer or hook"] --> Rhino["RHINO<br/>one static binary"]
    CI["CI job"] --> Rhino
    Rhino --> Repo["Repository<br/>working tree plus<br/>repo-config"]
    Rhino --> Git["Git plumbing<br/>index, range,<br/>hook message"]
    Rhino --> Kids["Declared children<br/>gate commands,<br/>mutators, toolchain"]
    Rhino --> Vault["Vault provider<br/>bw, declared only"]
    classDef actor fill:#DE8F05,stroke:#000000,color:#000000,stroke-width:2px
    classDef core fill:#0173B2,stroke:#000000,color:#FFFFFF,stroke-width:2px
    classDef external fill:#029E73,stroke:#000000,color:#000000,stroke-width:2px
    class Dev,CI actor
    class Rhino core
    class Repo,Git,Kids,Vault external
```

The repository is the only source of policy. RHINO holds no default for any policy key: an undeclared policy is a
refusal, not a silent pass.

## Level 2: Containers

```mermaid
flowchart TD
    accTitle: Runtime containers
    classDef default fill:#CA9161,stroke:#000000,color:#000000,stroke-width:2px
    accDescr: The rhino command wires adapters around use cases, release tooling and the corpus stay outside.
    Cmd["cmd/rhino<br/>process boundary<br/>exit status"] --> Boot["internal/bootstrap<br/>wires adapters"]
    Boot --> App["internal/application<br/>use cases, ports"]
    Boot --> CLI["internal/adapters/cli<br/>command routes"]
    Boot --> Run["internal/adapters/runtime<br/>system interaction"]
    Cmd --> Plat["internal/platform/cli<br/>parser, router,<br/>rendering, streams"]
    Boot --> Plat
    CLI --> Plat
    App --> Cfg["internal/application/config<br/>repo-config decoding"]
    Build["scripts/build-release<br/>release tool"] -.-> Rel["scripts/release-archive<br/>build-time tool"]
    Rel -.-> Cmd
    Gate["scripts/public-safety<br/>repository gate"]
    BDD["tests/bdd<br/>corpus runner"] -.-> Cmd
    classDef entry fill:#0173B2,stroke:#000000,color:#FFFFFF,stroke-width:2px
    classDef lib fill:#029E73,stroke:#000000,color:#000000,stroke-width:2px
    classDef outside fill:#DE8F05,stroke:#000000,color:#000000,stroke-width:2px
    class Cmd,Boot entry
    class App,CLI,Cfg,Run,Plat lib
    class Build,Rel,Gate,BDD outside
```

There is one product executable, `cmd/rhino`. The other packages are its libraries, or a harness that runs it. Three
repository tools are exceptions, and none is part of the binary. `scripts/build-release` is the release tool, run with
`go run ./scripts/build-release`. It compiles the archiver `scripts/release-archive` separately to write release
archives. `scripts/public-safety` is the repository's own publication gate, with its logic in `scripts/lib/publicsafety`
and its host adapters in `scripts/lib/publicsafety/host`; its shell wrappers build and run it.

## Dependency Rule

Every package directory has exactly one layer, and under `internal/` also one context. A production file may import only
what the rule of its layer names. The module is moving from packages split by layer to bounded contexts that are each
hexagonal. The tests enforce the target layout now, and hold each directory that has not moved yet to the rules of its
old layer.

### Target Layout

| Context       | Kind          | Owns                                                                        |
| ------------- | ------------- | --------------------------------------------------------------------------- |
| `repository`  | shared kernel | the inspected tree: tree port, glob, surfaces, findings, reports, codes     |
| `policy`      | shared kernel | `repo-config.yml`: value types, decoders, `repo-config validate`            |
| `gate`        | business      | gate list, validate, run, wiring validation, and mutation                   |
| `behaviour`   | business      | behaviour coverage                                                          |
| `markdown`    | business      | the `md` validators and metadata                                            |
| `governance`  | business      | vendor, layers, traceability, quality gates, word budget, and directory map |
| `convention`  | business      | emoji and licence conventions                                               |
| `environment` | business      | every `env` command, the vault ones included                                |
| `toolchain`   | business      | toolchain validation and provision                                          |
| `harness`     | business      | harness adapters and `context list`                                         |

Each context is `internal/<context>/{domain,application,adapters/{inbound,outbound}}`. Two folders under `internal/` are
not contexts: `internal/platform/{cli,host}` for what every command shares, and
`internal/bdd/{unit,integration,steps/<area>,world}` for the behaviour suites. `cmd/rhino` is the composition root.

The dependency rules:

1. A domain imports only its own domain and the domains of `repository` and `policy`. It imports no third-party module
   and no host package, and it reads no clock.
2. An application may add its own application and the applications of `repository` and `policy`. Its only third-party
   modules are `go.yaml.in/yaml/v3` and `github.com/rivo/uniseg`, both pure text libraries. It imports no host package
   and reads no clock.
3. An inbound or outbound adapter imports the domain and application of its own context and of the two kernels, and
   `internal/platform`. No adapter imports another adapter.
4. A business context never imports another. `repository` imports no context. `policy` may import `repository`.
5. `internal/platform` imports only itself and the domain and application of the two kernels.
6. A command under `cmd/` may import everything in the layout except `internal/bdd`. Only test files and `internal/bdd`
   import `internal/bdd`.

The layout rules: every folder under `internal/` is `platform`, `bdd`, or a context, and an unknown folder fails. A
context holds product source in `domain`, `application`, and `adapters`, and holds Go files only in `domain`,
`application`, `adapters/inbound`, and `adapters/outbound`. `internal/` itself holds test files only.

The step packages under `internal/bdd` are ordinary packages, not `_test.go` files, because two suites share them and Go
cannot import a test file. The Go standard's rule that step code lives only in test files is read by its purpose: only
tests import these packages, and they are outside the coverage set. The architecture test enforces both.

### Current State

These directories have not moved yet. They are the legacy list in `internal/layout_test.go`. The list only shrinks: a
listed directory that is gone, or that holds no product source, fails the layout test, and any other directory outside
the target layout fails too. A directory in the target layout never imports a legacy one.

| Package                         | Layer            | May import from this module                  |
| ------------------------------- | ---------------- | -------------------------------------------- |
| `internal/application`          | application      | domain, application                          |
| `internal/application/config`   | application      | domain, application                          |
| `internal/adapters/cli`         | inbound adapter  | domain, application, platform                |
| `internal/adapters/runtime`     | outbound adapter | domain, application, platform                |
| `internal/bootstrap`            | composition root | domain, application, adapters, platform      |
| `cmd/rhino`                     | entry            | composition root, inbound adapter, new paths |
| `scripts/build-release`         | tool entry       | nothing                                      |
| `scripts/release-archive`       | tool entry       | nothing                                      |
| `scripts/public-safety`         | gate entry       | gate core, gate adapter                      |
| `scripts/lib/publicsafety`      | gate core        | gate core                                    |
| `scripts/lib/publicsafety/host` | gate adapter     | gate core                                    |
| `tests/**`                      | test-only        | anything but `internal/bdd`                  |

"New paths" are the contexts and `internal/platform`. Once the legacy composition root leaves the list, `cmd/rhino` may
import every legacy directory too, because it is then the composition root.

No production file imports `tests/**`. Only an application imports a third-party module, one of the two named in rule 2;
step and test packages choose their own. The domain, application, and gate core layers stay off the host: they import no
`os`, `net`, `syscall`, `runtime`, `plugin`, `unsafe`, `database/sql`, `io/ioutil`, `path/filepath`, or randomness
package, and read no clock. Each of those reaches them through a port.

### Enforcement

`internal/arch_test.go` and `internal/layout_test.go` hold the two checkers and prove each rule on synthetic input. The
`TestRealTree` tests in the integration files beside them run the checkers over the real tree, every build tag included.
`test:quick` runs them by name, and `test:integration` runs them with its other suites. The architecture test also holds
the coverage set of `scripts/test-quick.sh` to every production package and no step package.

Two more patterns name directories, so a move could leave one with nothing to judge. `internal/gates_test.go` and
`internal/gates_integration_test.go` hold each to the layout:

- the `core-clock` lint rule in `.golangci.yml` judges the domain and application of every context; and
- the behaviour level globs in `repo-config.yml` count `internal/bdd/integration` as integration, never as unit.

## Level 3: Components

### cmd/rhino and internal/bootstrap

`cmd/rhino` owns the process boundary. It turns SIGINT and SIGTERM into a cancelled context and turns the returned
integer into the exit status. `internal/bootstrap` wires the production adapters into the routes of the commands and
hands them to the command-line application. No other production package names a concrete adapter.

### internal/platform/cli

What every command shares. `parser.go` holds the closed command table: 34 leaves, each with its path, category, accepted
flags, and summary, and `Parse` checks an invocation against that table. `router.go` runs the route of the parsed
command and holds the `version` route. It renders reports and refusals in text and JSON, and the `Application` value
owns standard streams, signals, and the exit status. Each refusal and JSON error document carries one `ErrorCode` of the
repository kernel, which has a stable `rhino.*` identifier.

A nil `Repository` on the `Application` refuses every command with `rhino.repository.unusable`. The composition root
wires it to the process working directory; the command line never opens a directory itself.

### internal/application

The use cases and the ports they need. They return reports, refusals, and typed results, and render none. Validator
cores (`naming.go`, `heading.go`, `frontmatter.go`, `metadata.go`, `link.go`, and the others, and `wiring.go` with
`behaviourcoverage.go` and `gherkin.go` for the wiring and behaviour rules) are pure over a `Tree` and the parsed
configuration. The behaviour rules read feature and test files as text and start no process.

`surfaces.go` is the one place a declared surface glob follows a filesystem link. It follows a link only when the link's
target lies inside the root. It refuses a link that leads outside with `rhino.path.escapes-root`, and a link that loops
or resolves nowhere with `rhino.file.unreadable`. A link no surface reaches is neither followed nor refused.

### internal/repository

The shared kernel of the inspected tree. `domain` holds the closed error vocabulary, the validator report with its
findings and their order, the command words and lifecycle surfaces, filesystem links, and the linked-worktree rules.
`application` declares the `Tree` port and the machine-local file ports, and `adapters/outbound` reads the machine-local
files. The rest of the kernel has not moved yet.

### internal/adapters/cli

The inbound adapter of the command line. `Routes` gives the route of every command over the optional ports in `Ports`:
each route reads the configuration, runs one use case, and writes what it returns. A nil port is never silently replaced
by a no-op. Each port documents its own failure:

- A nil `Environment` fails `environment init`, `backup`, and `restore` closed. Reads still work.
- A nil `Adapters` fails adapter generation closed. Validation still works.
- A nil `Models` resolves through the declared fallbacks and reports a warning.
- A nil `Toolchains` and a nil `Mutations` produce the same refusal an unwired entry point reports.
- A nil `Launcher` refuses gate dispatch honestly.

### internal/application/config

Parses `repo-config.yml` into a `Document`, in three layers applied in order. First, shape checks on gate argv and
environment entries: a plain scalar or sequence where a struct belongs, an unknown field inside one, and an environment
mapping without its `input` are each refused, with a message that names the field, line, and column. Second,
closed-vocabulary and reference checks for gate inputs and commands (`gate_validation.go`). Third, surface-membership
checks that decide which lifecycle surfaces each gate runs.

### internal/adapters/runtime

Every operating-system interaction lives in this package:

| File                   | Port implemented                | Responsibility                                      |
| ---------------------- | ------------------------------- | --------------------------------------------------- |
| `disk.go`              | `Tree`                          | Read-only walk; never follows a link to read a file |
| `environment_store.go` | `EnvironmentStore`              | Declared environment targets, staged before install |
| `disk_local.go`        | `LocalFileReader`               | Disk tree local reads, through the kernel's reader  |
| `launcher.go`          | `Launcher`                      | Gate children: argv, environment, working directory |
| `mutation.go`          | `MutationRunner`                | Index snapshot and pull-request replay checkouts    |
| `toolchain.go`         | `ToolchainRunner`               | Bounded output, timeouts, and no shell              |
| `adapters.go`          | `AdapterStore`, `ModelResolver` | Generation writes; model commands run declared argv |
| `gitpaths.go`          | Git plumbing helpers            | Mode-aware index and range path listing             |
| `bitwarden.go`         | `SecretVault`                   | Bitwarden CLI child: allowlisted environment only   |
| `vault_files.go`       | `VaultFileStore`                | Staged write, sync, and rename; links refused       |
| `process.go`           | Child-process helpers           | Bounded capture, timeout kills, and start statuses  |
| `finishing.go`         | Transaction helpers             | Staging cleanup and rollback reporting              |

## Ports

Each boundary is an interface its consumer declares: the application package, and for the tree and the machine-local
files the repository kernel. A validator never reaches past its port. Each production adapter is a type of the `runtime`
package, except the kernel's local-file reader, `LocalFiles`, which `DiskTree` holds and asks.

| Port               | Declared in            | Production adapter     | Used by                                 |
| ------------------ | ---------------------- | ---------------------- | --------------------------------------- |
| `Tree`             | `tree.go` (kernel)     | `DiskTree`             | every read-only validator               |
| `LocalFileReader`  | `localfile.go` (kern.) | `DiskTree`             | `context list`, harness adapters        |
| `LocalFileSource`  | `localfile.go` (kern.) | `LocalFiles`           | `DiskTree`                              |
| `MachineIdentity`  | `localcontext.go`      | `DiskTree`             | `context list`                          |
| `Launcher`         | `ports.go`             | `OSLauncher`           | `gate run`                              |
| `MutationRunner`   | `mutation.go`          | `DiskMutationRunner`   | `gate run` on mutation gates            |
| `ToolchainRunner`  | `toolchain.go`         | `DiskToolchainRunner`  | `toolchain validate`, applied provision |
| `EnvironmentStore` | `environment_ports.go` | `DiskEnvironmentStore` | `environment init`, `backup`, `restore` |
| `AdapterStore`     | `harness_ports.go`     | `DiskAdapterStore`     | `harness adapters generate`             |
| `ModelResolver`    | `harness_ports.go`     | `DiskModelResolver`    | adapter generation with model commands  |
| `SecretVault`      | `vault_ports.go`       | `BitwardenVault`       | `env pull`, `env push`, `env diff`      |
| `VaultFileStore`   | `vault_ports.go`       | `DiskVaultFileStore`   | `env pull`                              |

`Tree` is link-aware. `Files` lists regular files and never a link. `Links` lists every link with where its target lies:
inside the root, outside it, or nowhere. `PassesThroughLink` reports whether any component of a path is a link, and
`Read` refuses such a path before it opens anything.

The disk tree also answers two read-only Git name queries: `TrackedFiles` (`git ls-files`) and `IgnoredFiles`
(`git ls-files --others --ignored --exclude-standard`). The environment vault rules call them only when
`environment.vault` is declared. They return names, never file contents, and a tree without a Git name boundary refuses
the check.

`context list` and `harness adapters generate` are the commands that read a file the tracked tree does not hold.
`LocalFileReader` reads a declared machine-local file at the repository root through a link-refusing open, a
regular-file check, and a 64 KiB limit. `MachineIdentity` reports the operating-system hostname, which no environment
variable overrides. A tree without these ports refuses the command. One helper in `localfile.go` of the application
package calls them. With `harness.machine-local`, `harness adapters validate` uses it for the tracked examples only,
without the fallback. In a linked worktree, `ReadPrimaryLocalFile` reads the primary checkout's file only when
`application.LinkedPrimaryRoot` recognises the layout, which requires the base name `.git`, a `worktrees` parent, the
`commondir`, and the back-link.

The vault commands hold two ports of their own. `SecretVault` is implemented by `internal/adapters/runtime/bitwarden.go`
over the Bitwarden CLI, and `VaultFileStore` by `internal/adapters/runtime/vault_files.go` with atomic writes. Only the
routes of `env pull`, `env push`, and `env diff` hold them; no validator receives them.

## Data

- **Configuration:** one YAML document, decoded once into a `config.Document`. `repo-config validate` refuses an unknown
  top-level key and an unknown field in a gate argument, environment projection, or `run-on` entry. Each policy
  validator refuses an unknown key inside the group it reads, except the emoji group, which accepts extra keys, and the
  umbrella policy keys, which no validator reads. Leaves also refuse unknown keys under the core groups they read: the
  scan-based leaves (for example `md mermaid validate`) under `scan`, `env validate` under `environment`,
  `toolchain validate` under `toolchains`, and `harness adapters validate` under `harness`. `repo-config validate`
  passes those keys, and it passes a key directly on a gate entry or its command. There is no second configuration
  source.
- **Reports:** each command builds a report of the repository kernel, which the command line renders as text, or as one
  JSON document when `--output json` is given. `version` alone also accepts `--json`, a shorthand for the same. JSON
  documents carry `schemaVersion`.
- **Gate dispatch:** a declared argv, environment projection, and working directory. The child inherits the process
  environment plus `RHINO_GATE_SURFACE` and the projected entries. Its output is discarded; its exit status decides.

## Exit Codes

| Exit    | Meaning                                                                                                |
| ------- | ------------------------------------------------------------------------------------------------------ |
| `0`     | Ran and found nothing                                                                                  |
| `1`     | Ran and found a violation, a vault finding, or a `gate run` child exited non-zero or ended by a signal |
| `2`     | Could not run: invocation, configuration, or an unreadable input                                       |
| `126`   | A required child exists but cannot be executed: a gate child, `bw`, or a provision child               |
| `127`   | A required child cannot be found: a gate child, `bw`, or a provision child                             |
| `128+N` | RHINO was ended by signal `N`: `130` interrupt, `143` termination, `141` closed pipe                   |

A check child that ends by a signal is a failing gate, reported as `1`. A mutation child that ends by a signal is
reported as `2`, a gate that could not run. RHINO's own status describes RHINO only, so a child's signal never becomes
`128+N`.

## Test Layout

| Location                | What it proves                                                  | Run by                |
| ----------------------- | --------------------------------------------------------------- | --------------------- |
| `internal/**/*_test.go` | Parsers, validator cores, and adapters in temporary directories | `go test ./...`       |
| `internal/*_test.go`    | Dependency rules, layout, and the gate patterns that name paths | `test:quick`          |
| `tests/bdd/`            | Every `rhino` scenario, against the built binary                | `go test ./tests/bdd` |
| `tests/bdd` compliance  | Every step is bound once, every binding is used, count matches  | `go test ./tests/bdd` |
| `tests/bdd/vault/`      | Vault step registry for both corpora, bound at three layers     | `go test ./tests/bdd` |

The public-safety feature describes the repository gate, not the binary, so the rows above leave it out. Its one step
registry, `tests/bdd/publicsafety`, is bound at unit level beside the gate core, at integration level in that package,
and at end-to-end level in `tests/e2e/publicsafety`.

The behaviour suite builds the binary once per run. Each scenario gets its own temporary repository, its own Git
repository built with plumbing commands, and its own `PATH` directory. It runs `rhino` as a child process and asserts on
the exit code, the streams, the JSON, and the repository state that remains afterwards. A scenario that cannot run
hermetically is reported with a proposed reviewed exemption, never dropped.
