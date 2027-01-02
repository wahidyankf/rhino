# application

The invocation contract: the closed command table and parser (`cli.go`), execution and dispatch (`execute.go`), the
rendering of the kernel's report (`report.go`), path selection (`scan.go`), and validator cores (`validators.go` for
emoji, `naming.go` for filenames, `frontmatter.go` for front matter, `heading.go` for heading hierarchy, `link.go` for
internal links, `mermaid.go` for diagrams, `metadata.go` for path-selected metadata schemas, `readmeindex.go` for README
index completeness, `license.go` for configured license paths, identifiers, and digests, `vendor.go` for declared
portable roots, forbidden terms, and exact exceptions, `layers.go` for declared governance layers and their categories,
`traceability.go` for declared artifacts and their declared local links, `qualitygates.go` for the declared quality-gate
layout, headings, verdicts, and cycle ceiling, `wordbudget.go` for declared surfaces against their declared word
budgets, `directorymap.go` for the declared directory-map trees and their sibling-covering README maps, `environment.go`
for the declared local environment setup: redacted validation plus the plan-then-write init, backup, and restore leaves,
`toolchain.go` for the declared toolchain probes and the plan-then-apply provision vectors, `gate.go` for the gate list,
validate, and run use cases, `repo_config.go` for the configuration validator). A large validator or command is split by
what each part does, under a shared prefix: `harness_`, `environment_`, `mermaid_`, `qualitygates_`, and `wordbudget_`.
Words and static errors live by owner, in `<owner>_vocabulary.go` and `<owner>_errors.go`. Helpers that more than one
context uses live in `repository_helpers.go`, `repository_reads.go`, `policy_scalar.go`, and `cli_rule_report.go`.

A use case returns a report, a refusal, or a typed result. A context's `<context>_inbound.go` file renders it in the
requested format, and `execute.go` routes to that file: `convention_inbound.go`, `behaviour_inbound.go`,
`toolchain_inbound.go`, `markdown_inbound.go`, `governance_inbound.go`, `environment_inbound.go`, `harness_inbound.go`,
`gate_inbound.go`, and `policy_inbound.go`.

[`config/`](config/README.md) reads `repo-config.yml` into the model the use cases read, without defaults: schema shape,
unknown keys, extension owners, and lifecycle composition checks. It is pure decoding: it reads no file and starts no
process.

The validator cores stay read-only, network-free, and free of process packages. Declared gate dispatch launches
processes through the consumer-declared `Launcher`, except a `type: mutation` gate, which never reaches the ordinary
launcher. A mutation gate runs through the consumer-declared `MutationRunner`, which owns the snapshot and every Git
write it makes. Declared toolchain validate and applied provision start only declared no-shell vectors through the
consumer-declared `ToolchainRunner`. The other writers each have a port of their own: declared environment init, backup,
and restore through the consumer-declared `EnvironmentStore`, and `harness adapters generate` through `AdapterStore`.
`env pull`, `env push`, and `env diff` reach the vault provider only through `SecretVault`, and write local files only
through `VaultFileStore`. Every leaf in the closed command table has a routed core, and a leaf without one panics rather
than reporting a tree it never checked.
