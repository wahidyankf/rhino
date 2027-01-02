# Script Libraries

The Go and JavaScript logic behind the thin entry points in [scripts/](../README.md). An entry there prepares an
environment or passes arguments on; anything with branches, loops, or text parsing lives here. Each package's and
module's tests sit beside it.

## Directory Map

- [check-js-toolchain.mjs](check-js-toolchain.mjs) — the rules of the JavaScript toolchain checker.
- [check-js-toolchain.test.mjs](check-js-toolchain.test.mjs) — tests those rules, and runs the npm retirement suites
  with their coverage floor.
- [check-tool-versions.mjs](check-tool-versions.mjs) — reads the pins and compares them with what the tools report.
- [check-tool-versions.test.mjs](check-tool-versions.test.mjs) — tests those comparisons with fake tools.
- [publicsafety/](publicsafety/) — the public-safety gate. The package holds every decision and reaches the host only
  through ports; [publicsafety/host/](publicsafety/host/) implements those ports with the file system, Git, `grep`, the
  scanner, and the tools that bootstrap it.
- [retire-ci-node-npm.mjs](retire-ci-node-npm.mjs) — removes the bundled npm from a managed Node.js image, and refuses
  an unexpected one.
- [retire-ci-node-npm.test.mjs](retire-ci-node-npm.test.mjs) — tests the retirement, its refusals, and its recovery.
- [test-integration.mjs](test-integration.mjs) — probes for network denial and runs the integration suites under it.
- [test-integration.test.mjs](test-integration.test.mjs) — tests the probe, the suites' command, and the signals.
