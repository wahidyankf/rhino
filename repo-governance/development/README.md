# Development

Engineering standards, within every higher level. These govern how the product is specified, built, tested, and gated.

## Directory Map

- [Architecture specifications](architecture-specifications.md) — the C4 model, kept true to the as-built boundaries.
- [Behaviour-driven development](behaviour-driven-development.md) — how a scenario and its bindings are written.
- [Code clarity](code-clarity.md) — phase separation, comments that say why, and naming.
- [Delegated-agent concurrency](delegated-agent-concurrency.md) — at most three delegated agents at once, at any depth,
  in every harness.
- [Dependency selection](dependency-selection.md) — the record a new dependency has to carry.
- [End-to-end testing](end-to-end-testing.md) — the process contract, and nothing inside it.
- [GitHub Actions storage](github-actions-storage.md) — staying inside the free allowance on a `$0` budget.
- [The public contract](public-contract.md) — exit codes, `version --json`, and what a consumer may pin.
- [Planning capabilities](planning-capabilities.md) — what a repository must be able to do with a plan, and in what
  form.
- [Planning capability modules](planning-capabilities/README.md) — the seven modules that standard indexes.
- [Quality](quality/README.md) — the software-development standards adopted from the shared catalog.
- [Quality gates](quality-gates.md) — the local hooks, the quick and full gates, and where each one runs.
- [Resource-aware development](resource-aware-development.md) — the HIPPO guard and its exit codes.
- [Software quality enforcement](software-quality-enforcement.md) — coverage, product invariants, no superficial passes.
- [Specification maintenance](specification-maintenance.md) — Gherkin first, bind everywhere, exempt only at a real
  boundary.
- [Test-driven development](test-driven-development.md) — red, green, refactor with named evidence.
- [Test-driven development modules](test-driven-development/README.md) — the ordered modules of that standard.
- [Upstream tool defects](upstream-tool-defects.md) — a pinned HIPPO or FERRET defect: an idea brief at its owner, or a
  bug-fix plan when it blocks with no workaround.
- [Workflow standards](workflow/README.md) — the quality-gate contract, its writer contract, and the adapter.
- [Resource modules](resource-aware-development/README.md) — external Nx cache awareness, choosing a resource tier, and
  remote dispatch.
